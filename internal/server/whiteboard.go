package server

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html/template"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// whiteboardView is a read-only named document on the shared canvas. Its
// references lead to the existing, independently readable pinned definitions.
type whiteboardView struct {
	ID, Href, CurrentHref string
	Role                  string
	DeprecationTarget     string
	Metadata              string
	Abstraction           string
	Levels                []diagram.AbstractionLevel
	Viewport              string
	Visual                template.HTML
	Name, Revision        string
	Historical            bool
	Note                  string
	Description           string
	Frames                []whiteboardFrameView
	Sections              []whiteboardSectionView
	StaleElements         []whiteboardStaleElement
	Prototypes            []whiteboardPrototypeView
	Features              []whiteboardFeatureView
	Stories               []whiteboardStoryView
	Notes                 []whiteboardNoteView
}

type whiteboardStoryView struct{ URN, Title string }
type whiteboardFeatureView struct {
	URN, Title, Stories string
	StoryOptions        []whiteboardStoryView
}

// MaxLevelIndex uses the same zero-based domain as the runtime depth gauge.
func (v whiteboardView) MaxLevelIndex() int { return max(0, len(v.Levels)-1) }

type whiteboardLevelTick struct {
	ID, Name string
	Position template.CSS
}

// LevelTicks marks every named level on the gauge track at the same position
// the runtime marker reaches when the depth equals that level's index.
func (v whiteboardView) LevelTicks() []whiteboardLevelTick {
	if len(v.Levels) < 2 {
		return nil
	}
	ticks := make([]whiteboardLevelTick, len(v.Levels))
	for i, level := range v.Levels {
		position := strconv.FormatFloat(float64(i)/float64(len(v.Levels)-1)*100, 'f', -1, 64)
		ticks[i] = whiteboardLevelTick{ID: level.ID, Name: level.Name, Position: template.CSS("--abstraction-tick:" + position + "%")}
	}
	return ticks
}

type whiteboardNoteView struct {
	Path    string
	Popover notePopoverView
}

// Sections are authored regions of this document, not inventory definitions.
type whiteboardSectionView struct {
	Path, Title string
}

type whiteboardFrameView struct {
	Path, Title, Summary, Href, Revision, Status string
	Target                                       string
	X, Y, Width, Height                          float64
	Opaque                                       bool
	SourceNote                                   string
}

type whiteboardGeometry struct {
	Path      string            `json:"path"`
	Bounds    *diagram.Box      `json:"bounds,omitempty"`
	LabelBox  *diagram.Box      `json:"label_box,omitempty"`
	Transform diagram.Transform `json:"transform"`
	Bends     []diagram.Point   `json:"bends,omitempty"`
	Curve     string            `json:"curve,omitempty"`
}

// A missing board is optional; a broken board is explicit without removing
// the ERD documents and entity directory that remain usable below it.
func (a *app) makeWhiteboardView(ctx context.Context, inventory requirements.Inventory) *whiteboardView {
	metadata, err := a.sagaFiles(ctx).boardMetadata(inventory.SagaID)
	if err != nil {
		return &whiteboardView{Note: "Whiteboard roles could not be opened: " + err.Error()}
	}
	id := metadata.Roles["erd"]
	if id == "" {
		return nil
	}
	return a.makeNamedWhiteboardView(ctx, inventory, id, "")
}

// makeNamedWhiteboardView is a board's page view from the current Saga
// snapshot. It is built once per snapshot, source head and revision, from the
// snapshot's own inventory and boards, and reused until a Saga file or the
// source head changes.
func (a *app) makeNamedWhiteboardView(ctx context.Context, inventory requirements.Inventory, id, revision string) *whiteboardView {
	state := a.sagaState(ctx, false)
	files := a.sagaFilesAt(state)
	key := state.sourceHead + "\x00" + inventory.SagaID + "\x00" + id + "\x00" + revision
	return files.boardView(key, func() *whiteboardView {
		if current, err := files.inventory(inventory.SagaID); err == nil {
			inventory = current
		}
		return a.buildNamedWhiteboardView(files, inventory, id, revision)
	})
}

func (a *app) buildNamedWhiteboardView(files *sagaFiles, inventory requirements.Inventory, id, revision string) *whiteboardView {
	metadata, err := files.boardMetadata(inventory.SagaID)
	if err != nil {
		return &whiteboardView{ID: id, Note: "Whiteboard metadata could not be opened: " + err.Error()}
	}
	resolved, err := files.resolvedBoard(inventory.SagaID, id, revision)
	if err != nil {
		return &whiteboardView{ID: id, Href: whiteboardMetadataHref(metadata, id, revision), CurrentHref: whiteboardMetadataHref(metadata, id, ""), Note: "The whiteboard could not be opened: " + err.Error()}
	}
	if resolved == nil {
		return nil
	}
	description, err := resolved.Composition.Describe("")
	if err != nil {
		return &whiteboardView{ID: id, Href: whiteboardMetadataHref(metadata, id, revision), CurrentHref: whiteboardMetadataHref(metadata, id, ""), Note: "The whiteboard could not be opened: " + err.Error()}
	}
	visual, err := inlineWhiteboardSVG(resolved.SVG)
	if err != nil {
		return &whiteboardView{ID: id, Href: whiteboardMetadataHref(metadata, id, revision), CurrentHref: whiteboardMetadataHref(metadata, id, ""), Note: "The whiteboard could not be opened: " + err.Error()}
	}
	enhanced, capabilities := a.enhanceWhiteboardSources(inventory, resolved, template.HTML(visual))
	enhanced, staleElements := a.enhanceWhiteboardElements(inventory, id, resolved, enhanced)
	boardTarget, _ := requirements.WhiteboardURN(inventory.SagaID, id)
	view := &whiteboardView{DeprecationTarget: boardTarget, ID: id, Href: whiteboardMetadataHref(metadata, id, revision), CurrentHref: whiteboardMetadataHref(metadata, id, ""), Visual: enhanced, Name: resolved.Revision.Name, Revision: whiteboardContentDigest(resolved.Revision)}
	if revision != "" {
		current, err := files.board(inventory.SagaID, id, "")
		view.Historical = err != nil || current == nil || whiteboardContentDigest(*current) != view.Revision
	}
	filterMetadata := resolved.Composition.SemanticMetadata()
	records, _ := files.records(inventory.SagaID)
	populateWhiteboardStoryFilters(view, inventory.SagaID, records, filterMetadata)
	view.Visual = enhanceWhiteboardFilters(view.Visual, filterMetadata)
	view.Prototypes = a.whiteboardPrototypes(inventory.SagaID, resolved)
	view.Visual = enhancePrototypePreviews(view.Visual, view.Prototypes)
	view.StaleElements = staleElements
	view.Role = metadata.Role(id)
	if revision == "" && metadata.Boards[id].Name != "" {
		view.Name = metadata.Boards[id].Name
	}
	if resolved.Revision.Document.Viewport != nil {
		camera, _ := json.Marshal(resolved.Revision.Document.Viewport)
		view.Viewport = string(camera)
	}

	geometry := []whiteboardGeometry{}
	for _, item := range append(description.Elements, description.Connections...) {
		if item.Element.Note != "" && !item.Element.Decorative {
			view.Notes = append(view.Notes, whiteboardNoteView{Path: item.Path, Popover: notePopoverView{Label: diagram.AccessibleName(item.Element), Note: markdownWithAnchors(item.Element.Note, "whiteboard-note-"+domID(item.Path))}})
		}
		geometry = append(geometry, whiteboardGeometry{Path: item.Path, Bounds: item.Bounds, LabelBox: item.Element.LabelBox, Transform: item.Transform, Bends: item.Element.Bends, Curve: item.Element.Curve})
	}
	geometryJSON, _ := json.Marshal(geometry)
	view.Metadata = string(geometryJSON)
	view.Abstraction = whiteboardAbstractionMetadata(resolved.Revision.Document, resolved.Composition)
	if resolved.Revision.Document.Abstraction != nil {
		view.Levels = resolved.Revision.Document.Abstraction.Levels
	}
	for _, item := range description.Elements {
		if item.Element.Kind == "group" && item.Element.Shape == "section" && item.Bounds != nil {
			title := item.Element.Label
			if title == "" {
				title = item.Element.ID
			}
			view.Sections = append(view.Sections, whiteboardSectionView{Path: item.Path, Title: title})
		}
		if item.Element.Kind != "frame" || item.Bounds == nil || item.Source == nil {
			continue
		}
		pin := saga.DocumentationLink{Target: item.Source.Target, Revision: item.Source.Revision}
		frame := whiteboardFrameView{Path: item.Path, Title: item.Element.Label, Summary: item.Element.Summary,
			Target: pin.Target, Href: technicalPinHref(pin, inventory), Revision: pin.Revision, Status: inventory.LinkStatus(pin), Opaque: item.Opaque,
			X: item.Bounds.X, Y: item.Bounds.Y, Width: item.Bounds.Width, Height: item.Bounds.Height}
		if capability, ok := capabilities[item.Path]; ok {
			switch capability.Mode {
			case "authored":
				frame.SourceNote = "Select bound entities and relationships to inspect their evidence. Details restores the original drawing."
			case "image":
				frame.SourceNote = "Embedded SVG; internal entities are not individually selectable. Use Evidence to inspect its saved directory."
			}
		}
		if frame.Title == "" {
			frame.Title = entityName(inventory, pin)
		}
		view.Frames = append(view.Frames, frame)
	}
	return view
}

// Features are shortcuts for their referenced stories, using current membership.
// No feature links or inventory concepts are introduced into the diagram format.
func populateWhiteboardStoryFilters(view *whiteboardView, sagaID string, records requirements.Document, metadata map[string]diagram.SemanticMetadata) {
	storyTitles, storyFeatures, featureTitles := map[string]string{}, map[string]string{}, map[string]string{}
	for _, feature := range records.Features {
		featureTitles[feature.ID] = feature.Title
	}
	for _, story := range records.Stories {
		urn := "urn:change-saga:" + sagaID + ":story:" + story.Identity.ID
		if story.CurrentRevision != nil {
			storyTitles[urn] = story.CurrentRevision.Title
		}
		storyFeatures[urn] = story.Feature
	}
	linked := map[string]bool{}
	for _, m := range metadata {
		for _, urn := range m.Stories {
			linked[urn] = true
		}
	}
	byFeature := map[string][]string{}
	for urn := range linked {
		title := storyTitles[urn]
		if title == "" {
			title = urn
		}
		view.Stories = append(view.Stories, whiteboardStoryView{URN: urn, Title: title})
		if feature := storyFeatures[urn]; feature != "" {
			byFeature[feature] = append(byFeature[feature], urn)
		}
	}
	sort.Slice(view.Stories, func(i, j int) bool {
		if view.Stories[i].Title == view.Stories[j].Title {
			return view.Stories[i].URN < view.Stories[j].URN
		}
		return view.Stories[i].Title < view.Stories[j].Title
	})
	optionsByFeature := map[string][]whiteboardStoryView{}
	for _, story := range view.Stories {
		feature := storyFeatures[story.URN]
		optionsByFeature[feature] = append(optionsByFeature[feature], story)
	}
	for id, stories := range byFeature {
		sort.Strings(stories)
		title := featureTitles[id]
		if title == "" {
			title = id
		}
		feature := whiteboardFeatureView{URN: "urn:change-saga:" + sagaID + ":feature:" + id, Title: title, Stories: strings.Join(stories, " "), StoryOptions: optionsByFeature[id]}
		view.Features = append(view.Features, feature)
	}
	sort.Slice(view.Features, func(i, j int) bool {
		if view.Features[i].Title == view.Features[j].Title {
			return view.Features[i].URN < view.Features[j].URN
		}
		return view.Features[i].Title < view.Features[j].Title
	})
}

// Attach reading metadata even for legacy boards. Saved SVG and source pins stay
// unchanged; the browser receives everything needed without an extra request.
func enhanceWhiteboardFilters(visual template.HTML, metadata map[string]diagram.SemanticMetadata) template.HTML {
	tree, err := readPresentationSVG(string(visual))
	if err != nil {
		return visual
	}
	tree.walk(func(node *presentationSVG) {
		if m, ok := metadata[node.attr("data-instance-path")]; ok {
			node.set("data-intent", m.Intent)
			node.set("data-stories", strings.Join(m.Stories, " "))
		}
	})
	return template.HTML(tree.markup())
}

// Composition.Render is the trusted renderer: opaque source SVGs are isolated
// by that renderer. Namespace its IDs before inlining, and drop its standalone
// stylesheet so diagram defaults cannot override the application's theme.
func inlineWhiteboardSVG(data []byte) (string, error) {
	return inlineDiagramSVG(data, "whiteboard-")
}

var diagramPaintStyle = regexp.MustCompile(`^(?:(?:fill|stroke|flood-color|stop-color|color):var\(--[a-z][a-z0-9-]*,#[0-9a-fA-F]{6}\)|display:none)(?:;(?:fill|stroke|flood-color|stop-color|color):var\(--[a-z][a-z0-9-]*,#[0-9a-fA-F]{6}\))*$`)

var diagramMetadata = func() map[string]bool {
	result := map[string]bool{}
	for _, name := range strings.Fields("data-intent-badge data-intent data-stories pointer-events data-abstraction-transform data-abstraction-frame data-abstraction-representation data-abstraction-fixed-detail data-abstraction-interactive data-abstraction-membership data-abstraction-scope data-abstraction-source data-about data-annotation data-code-highlight data-code-line data-language data-connection-detail data-connection-overview data-diagram-summary data-diagram-detail data-detail-scale data-documentation-revision data-documentation-target data-frame-detail data-frame-height data-frame-overview data-frame-path data-frame-width data-from data-from-frame data-instance-path data-opaque data-source-element data-source-relationship data-to data-to-frame data-visibility data-whiteboard data-field data-key data-diagram-kind data-from-field data-renderer data-to-field data-reveal-step data-binding aria-labelledby aria-describedby filter color color-interpolation-filters stdDeviation flood-color flood-opacity text-decoration overflow") {
		result[name] = true
	}
	return result
}()

func inlineDiagramSVG(data []byte, prefix string) (string, error) {
	decoder := xml.NewDecoder(bytes.NewReader(data))
	var out strings.Builder
	skip := 0
	inMetadata := false
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("invalid composed drawing: %w", err)
		}
		switch t := token.(type) {
		case xml.StartElement:
			// Shared renderer metadata carries license text, never markup. Check
			// before stylesheet skipping so no child element escapes this rule.
			if inMetadata {
				return "", fmt.Errorf("drawing metadata must contain only text, not child elements")
			}
			if skip > 0 {
				skip++
				continue
			}
			if t.Name.Local == "style" {
				skip = 1
				continue
			}
			if t.Name.Space != "" && t.Name.Space != "http://www.w3.org/2000/svg" {
				return "", fmt.Errorf("drawing uses a foreign namespace")
			}
			if !svgElements[t.Name.Local] && !diagram.FragmentElementAllowed(t.Name.Local) && t.Name.Local != "image" && t.Name.Local != "metadata" {
				return "", fmt.Errorf("unsupported drawing element %s", t.Name.Local)
			}
			inMetadata = t.Name.Local == "metadata"
			out.WriteString("<" + t.Name.Local)
			for _, attr := range t.Attr {
				name, value := attr.Name.Local, attr.Value
				if attr.Name.Space == "xmlns" || name == "xmlns" {
					continue
				}
				if attr.Name.Space == "http://www.w3.org/XML/1998/namespace" && name == "space" && value == "preserve" {
					out.WriteString(` xml:space="preserve"`)
					continue
				}
				if attr.Name.Space != "" && !(attr.Name.Space == "http://www.w3.org/1999/xlink" && name == "href") {
					return "", fmt.Errorf("drawing uses a foreign attribute")
				}
				switch name {
				case "style":
					if !diagramPaintStyle.MatchString(value) {
						return "", fmt.Errorf("unsupported drawing style")
					}
				case "class":
					if value != "diagram-code" {
						return "", fmt.Errorf("unsupported drawing class")
					}
				default:
					if !svgAttributes[name] && !diagramMetadata[name] && !diagram.FragmentAttributeAllowed(name) {
						return "", fmt.Errorf("unsupported drawing attribute %s", name)
					}
				}
				if name == "href" && !strings.HasPrefix(value, "#") && !(t.Name.Local == "image" && strings.HasPrefix(value, "data:image/svg+xml;base64,")) {
					return "", fmt.Errorf("drawing link must be local")
				}
				for _, match := range svgURL.FindAllStringSubmatch(value, -1) {
					if !strings.HasPrefix(match[1], "#") {
						return "", fmt.Errorf("drawing paint reference must be local")
					}
				}
				switch name {
				case "id":
					value = prefix + value
				case "href":
					if strings.HasPrefix(value, "#") {
						value = "#" + prefix + value[1:]
					}
				case "aria-labelledby", "aria-describedby":
					ids := strings.Fields(value)
					for i := range ids {
						ids[i] = prefix + ids[i]
					}
					value = strings.Join(ids, " ")
				}
				value = svgURL.ReplaceAllStringFunc(value, func(match string) string {
					target := svgURL.FindStringSubmatch(match)[1]
					if strings.HasPrefix(target, "#") {
						return "url(#" + prefix + target[1:] + ")"
					}
					return match
				})
				out.WriteString(" " + name + `="`)
				xml.EscapeText(&escapeWriter{&out}, []byte(value))
				out.WriteString(`"`)
			}
			out.WriteString(">")
		case xml.EndElement:
			if skip > 0 {
				skip--
				continue
			}
			inMetadata = false
			out.WriteString("</" + t.Name.Local + ">")
		case xml.Directive:
			return "", fmt.Errorf("drawing directives are unsupported")
		case xml.ProcInst:
			if t.Target != "xml" {
				return "", fmt.Errorf("drawing processing instructions are unsupported")
			}
		case xml.CharData:
			if skip == 0 {
				xml.EscapeText(&escapeWriter{&out}, t)
			}
		}
	}
	return out.String(), nil
}

const whiteboardTemplates = `
{{define "erd-whiteboard"}}{{$model := .}}{{with .Whiteboard}}{{template "whiteboard-start" .}}
{{with $model.Overview}}{{template "fragment" .}}{{else}}<p>Focus a section to explore this document. Linked entities open their saved definitions.</p>{{end}}
{{template "whiteboard-end" .}}{{end}}{{end}}
{{define "plan-whiteboard"}}{{with .Whiteboard}}{{template "whiteboard-start" .}}<p>{{.Description}}</p>{{template "whiteboard-end" .}}{{end}}{{end}}
{{define "whiteboard-start"}}
<section class="whiteboard whiteboard-canvas" data-whiteboard-view data-whiteboard-id="{{.ID}}" data-whiteboard-url="{{.Href}}" data-whiteboard-content-digest="{{.Revision}}"{{if .Historical}} data-whiteboard-historical="true"{{end}} data-technical-page="{{if eq .Role "erd"}}erd{{else}}whiteboard{{end}}"{{if eq .Role "erd"}} data-technical-data-model{{end}} aria-label="{{.Name}} whiteboard">
<div hidden data-whiteboard-metadata="{{.Metadata}}" data-whiteboard-opening="{{.Viewport}}"{{if .Abstraction}} data-whiteboard-abstraction="{{.Abstraction}}"{{end}}>{{range .Sections}}<span data-whiteboard-section="{{.Path}}"></span>{{end}}{{range .Notes}}<template data-diagram-note-template="{{.Path}}">{{template "element-note-popover" .Popover}}</template>{{end}}</div>
<div class="whiteboard-viewport" data-whiteboard-viewport tabindex="0" role="region" aria-label="Whiteboard. Scroll or drag to pan, Control or Command plus scroll to zoom. Plus and minus zoom, zero fits the board, arrow keys pan.">{{.Visual}}<div class="whiteboard-prototype-layer">{{range .Prototypes}}<section class="whiteboard-prototype" data-whiteboard-prototype="{{.Path}}" data-prototype-frame-url="{{.FrameURL}}" data-prototype-content-digest="{{.Digest}}"{{if .ViewportWidth}} data-prototype-viewport-width="{{.ViewportWidth}}"{{end}} aria-label="{{.Title}} prototype" hidden>
<header><strong>{{.Title}}</strong><div class="whiteboard-prototype-actions"><button type="button" data-prototype-focus>Focus</button><a href="{{.Href}}" target="_blank" rel="noopener" data-open-prototype>Open prototype ↗</a></div></header>
{{if .Notice}}<p class="whiteboard-prototype-notice" role="status">{{.Notice}}</p>{{end}}
<div class="whiteboard-prototype-body" data-prototype-body><p>{{.Summary}}</p><p class="whiteboard-prototype-hint">{{if .FrameURL}}Loading the saved prototype automatically…{{else}}Use Open prototype to inspect this saved reference.{{end}}</p></div>
{{if .FrameURL}}<footer><span>Live while visible. Tab leaves the app; use Navigate canvas to pan over it.</span><button type="button" data-prototype-navigate>Navigate canvas</button></footer>{{end}}
</section>{{end}}</div></div>
<header class="whiteboard-heading whiteboard-overlay">
<h1>{{if .Name}}{{.Name}}{{else}}Whiteboard{{end}}</h1>
{{if .DeprecationTarget}}<div class="whiteboard-deprecations whiteboard-overlay" data-deprecation-load hx-get="/api/deprecations?compact=1&amp;target={{urlquery .DeprecationTarget}}&amp;children=1&amp;content_digest={{urlquery .Revision}}" hx-trigger="load, saga:deprecations" hx-target="this" hx-swap="innerHTML" aria-live="polite"></div>{{end}}
{{if .StaleElements}}<details class="whiteboard-stale-elements"><summary>{{len .StaleElements}} stale {{if eq (len .StaleElements) 1}}element{{else}}elements{{end}} · reassessment required</summary><p>Referenced code changed. Reassess each element and update the whiteboard.</p><ul>{{range .StaleElements}}<li><button type="button" data-whiteboard-focus-frame="{{.Path}}">{{.Label}}</button></li>{{end}}</ul></details>{{end}}
<details class="whiteboard-description"><summary>Description</summary><div class="whiteboard-description-body">
{{end}}
{{define "whiteboard-end"}}
{{if .Prototypes}}<p class="whiteboard-help">Visible supported prototypes run automatically. Navigate canvas lets you pan over them without resetting their state. Leaving the viewport unloads a prototype. Open prototype shows its full page and annotations.</p>{{end}}
<p class="whiteboard-help">Scroll or drag to pan · Shift + scroll pans sideways · Ctrl/Cmd + scroll or + / − to zoom · 0 to fit{{if gt (len .Levels) 1}} · Option/Alt + scroll or [ ] change the level of abstraction by hand · L toggles following zoom{{end}}</p>
<p class="whiteboard-help">{{if .Historical}}Saved whiteboard content from Git · <a href="{{.CurrentHref}}">Read the current whiteboard</a>{{else}}Current whiteboard · history is recorded in Git{{end}}</p>

</div></details></header>
{{if .Levels}}<aside class="whiteboard-abstraction-gauge whiteboard-overlay" data-abstraction-gauge aria-label="Levels of abstraction">
<strong>Levels of abstraction</strong>
{{if gt (len .Levels) 1}}<button type="button" class="abstraction-lock" data-abstraction-lock aria-pressed="true" aria-keyshortcuts="L" title="The level of abstraction follows zoom (L toggles). Option/Alt + scroll or [ ] change the level by hand and stop following until you turn this back on.">Following zoom</button>
<div class="abstraction-axis" aria-hidden="true"><span>abstract</span><div class="abstraction-track">{{range .LevelTicks}}<span class="abstraction-tick" style="{{.Position}}" data-abstraction-tick="{{.ID}}" data-level-name="{{.Name}}" title="{{.Name}}"></span>{{end}}<i data-abstraction-marker></i></div><span>concrete</span></div>
<div role="meter" aria-label="Levels of abstraction" aria-valuemin="0" aria-valuemax="{{.MaxLevelIndex}}" aria-valuenow="0" data-abstraction-meter><span data-abstraction-level-name></span></div>
{{else}}<p data-abstraction-level-name>{{(index .Levels 0).Name}}</p><span>One named level</span>{{end}}
</aside><p class="sr-only" role="status" aria-live="polite" data-abstraction-announcement></p>{{end}}
<div class="whiteboard-toolbar whiteboard-overlay" role="toolbar" aria-label="Whiteboard navigation" hidden data-whiteboard-toolbar>
<button type="button" data-whiteboard-zoom="-1" aria-label="Zoom out whiteboard" title="Zoom out (-)">−</button>
<output data-whiteboard-level aria-live="polite"></output>
<button type="button" data-whiteboard-zoom="1" aria-label="Zoom in whiteboard" title="Zoom in (+)">+</button>
{{if or .Viewport .Levels}}<button type="button" data-whiteboard-home>Start here</button>{{end}}
<button type="button" data-whiteboard-replay hidden>Replay</button>
<button type="button" data-whiteboard-fields aria-pressed="false" title="Fields and original authored detail appear automatically on focus or zoom. Click to show or hide them explicitly.">Details</button>
<button type="button" data-whiteboard-auto-details hidden title="Let focus and zoom control field visibility again">Automatic details</button>
<button type="button" data-whiteboard-fit title="Fit board (0)">Fit board</button>
<button type="button" class="icon-button theme-toggle whiteboard-theme-toggle" data-theme-switch aria-pressed="false" aria-label="Switch colour theme" title="Switch to dark mode"><span class="theme-icon-moon"><svg class="i" aria-hidden="true" focusable="false"><use href="#i-moon"></use></svg></span><span class="theme-icon-sun"><svg class="i" aria-hidden="true" focusable="false"><use href="#i-sun"></use></svg></span></button>
{{if .Levels}}<label>Go to level <select data-abstraction-level-request>{{range .Levels}}<option value="{{.ID}}">{{.Name}}</option>{{end}}</select></label><button type="button" data-abstraction-level-go title="Go to the shown level at the current camera center">Go</button>{{end}}
<label>Focus section <select data-whiteboard-focus><option value="">{{if .Viewport}}Start here{{else}}Whole board{{end}}</option>{{range .Sections}}<option value="{{.Path}}">{{.Title}}</option>{{end}}{{if .Prototypes}}<optgroup label="Prototypes">{{range .Prototypes}}<option value="{{.Path}}">{{.Title}}</option>{{end}}</optgroup>{{end}}{{if .Frames}}<optgroup label="Imported sources"{{if .Sections}} hidden{{end}}>{{range .Frames}}<option value="{{.Path}}">{{.Title}}</option>{{end}}</optgroup>{{end}}</select></label>
<button type="button" data-whiteboard-evidence hidden>Evidence</button>
{{if .Prototypes}}<button type="button" data-prototype-navigation aria-pressed="false" title="Pan over prototypes while keeping them running; toggle off to interact again">Navigate canvas</button>{{end}}
<div class="whiteboard-filter-control"><details class="whiteboard-filters"><summary aria-label="Filter features, stories and intent">Filters</summary>
<div class="whiteboard-filter-options">
<div class="whiteboard-scope-picker" data-whiteboard-scope-picker>
<label>Group by <select data-whiteboard-scope-mode><option value="feature">Features</option><option value="story">Stories</option></select></label>
<label class="whiteboard-scope-label" for="whiteboard-scope-search-{{.ID}}">Search features or stories</label>
<input class="whiteboard-scope-search" type="search" id="whiteboard-scope-search-{{.ID}}" role="combobox" aria-autocomplete="list" aria-haspopup="listbox" aria-expanded="false" aria-controls="whiteboard-scope-options-{{.ID}}" autocomplete="off" spellcheck="false" placeholder="Search features" data-whiteboard-scope-search>
<div class="whiteboard-scope-options" id="whiteboard-scope-options-{{.ID}}" role="listbox" aria-label="Features and stories" aria-multiselectable="true" data-whiteboard-scope-options hidden>
{{range $i, $feature := .Features}}<div role="option" aria-selected="false" id="whiteboard-feature-{{$.ID}}-{{$i}}" data-whiteboard-scope-option="{{.URN}}" data-scope-kind="feature" data-scope-feature="{{.URN}}" data-scope-title="{{.Title}}" data-scope-stories="{{.Stories}}"><span class="whiteboard-scope-check" aria-hidden="true"></span>{{.Title}}</div>
{{range $j, $story := .StoryOptions}}<div role="option" aria-selected="false" id="whiteboard-story-{{$.ID}}-{{$i}}-{{$j}}" data-whiteboard-scope-option="{{.URN}}" data-scope-kind="story" data-scope-feature="{{$feature.URN}}" data-scope-title="{{.Title}}" data-scope-stories="{{.URN}}" hidden><span class="whiteboard-scope-check" aria-hidden="true"></span><span>{{.Title}}<small>{{ $feature.Title }}</small></span></div>{{end}}{{end}}
</div>
<p data-whiteboard-scope-empty role="status" hidden>No matches.</p>
<p class="whiteboard-scope-summary" data-whiteboard-scope-summary role="status" aria-live="polite" hidden></p>
</div>
<fieldset><legend>Intent (any selected)</legend><label><input type="checkbox" data-whiteboard-intent value="proposed">Proposed</label><label><input type="checkbox" data-whiteboard-intent value="implemented">Implemented</label><label><input type="checkbox" data-whiteboard-intent value="unspecified">Unspecified</label></fieldset>
<p>Choose features or stories. Selected stories narrow their feature. Empty selections include everything. Connections must also match both endpoints. Counts reflect the current level.</p>
<button type="button" data-whiteboard-filter-clear>Clear filters</button>
</div></details><output data-whiteboard-filter-count role="status" aria-live="polite" aria-atomic="true"></output></div>
<span data-whiteboard-mode aria-live="polite">Full board</span>
</div>
{{if .Frames}}<details class="whiteboard-sources whiteboard-overlay"><summary>Source provenance</summary><div class="whiteboard-sources-body"><ul>
{{range .Frames}}<li data-whiteboard-frame="{{.Path}}" data-whiteboard-source-href="{{.Href}}" data-source-target="{{.Target}}" data-source-revision="{{.Revision}}" data-x="{{.X}}" data-y="{{.Y}}" data-width="{{.Width}}" data-height="{{.Height}}">
<button type="button" data-whiteboard-focus-frame="{{.Path}}">Focus {{.Title}}</button>
<button type="button" data-whiteboard-evidence data-documentation-target="{{.Target}}" data-documentation-revision="{{.Revision}}" aria-label="Evidence for {{.Title}}">Evidence</button>
<span class="whiteboard-source-revision">{{.Revision}}</span>{{if ne .Status "current"}} <span class="gap">{{.Status}}</span>{{end}}
<p>{{.Summary}}{{with .SourceNote}} <span class="term-empty">{{.}}</span>{{end}}</p>
</li>{{end}}</ul>

</div></details>{{end}}
</section>{{end}}
`

const whiteboardStyles = `
.whiteboard-viewport [data-abstraction-interactive="false"],.whiteboard-viewport [data-abstraction-interactive="false"] *{pointer-events:none!important}
.whiteboard-abstraction-gauge{top:80px;right:20px;width:124px;padding:10px;font-size:11px;line-height:1.4;transition:background-color .2s,border-color .2s,box-shadow .2s}
.whiteboard-abstraction-gauge>*{transition:opacity .2s}
.whiteboard-abstraction-gauge:not(:hover):not(:focus-within):not(.is-active){background:transparent;border-color:transparent;box-shadow:none}
.whiteboard-abstraction-gauge:not(:hover):not(:focus-within):not(.is-active) .abstraction-track,.whiteboard-abstraction-gauge:not(:hover):not(:focus-within):not(.is-active) .abstraction-lock{opacity:.45}
.whiteboard-abstraction-gauge:not(:hover):not(:focus-within):not(.is-active) .abstraction-lock{background:transparent}
.whiteboard-abstraction-gauge strong{display:block;font-size:12px}
.whiteboard-abstraction-gauge [data-abstraction-level-name]{display:block;margin:7px 0 0;overflow-wrap:anywhere;font-weight:600}
.whiteboard-abstraction-gauge>span,.abstraction-axis>span{color:var(--muted)}
.abstraction-axis{display:flex;flex-direction:column;align-items:center;gap:4px;margin-top:8px}
.abstraction-track{position:relative;height:72px;width:2px;margin:4px;background:var(--line)}
.abstraction-track i{position:absolute;left:-5px;top:var(--abstraction-position,0%);width:12px;height:3px;transform:translateY(-50%);background:var(--accent)}
.abstraction-track i{pointer-events:none}
.abstraction-tick{position:absolute;left:-7px;top:var(--abstraction-tick);width:16px;height:9px;transform:translateY(-50%);pointer-events:auto;cursor:pointer}
.abstraction-tick::before{content:"";position:absolute;left:3px;top:4px;width:10px;height:1px;background:var(--muted)}
.abstraction-tick::after{content:attr(data-level-name);position:absolute;right:calc(100% + 6px);top:50%;transform:translateY(-50%);padding:2px 6px;border-radius:4px;background:var(--ink);color:var(--bg);white-space:nowrap;font-size:11px;opacity:0;pointer-events:none;transition:opacity .12s}
.abstraction-tick:hover::after{opacity:1}
.abstraction-tick:hover::before{background:var(--ink)}
.abstraction-lock{pointer-events:auto;margin-top:6px;width:100%;font-size:11px}
.abstraction-lock[aria-pressed="true"]{background:var(--accent);color:var(--bg);border-color:var(--accent)}
.whiteboard[data-abstraction-locked="true"] .abstraction-track i{background:var(--ink)}
@media(max-width:760px){.whiteboard-abstraction-gauge{top:96px;right:12px;width:116px;padding:8px}.whiteboard:has([data-abstraction-gauge]) .whiteboard-sources{top:96px;bottom:auto;left:12px;right:auto;max-width:calc(100% - 152px)}}
.whiteboard-viewport [data-prototype-badge]{fill:var(--ink);font:600 18px var(--ui);paint-order:stroke;stroke:var(--bg);stroke-width:3px}
.whiteboard-prototype-layer{position:absolute;inset:0;pointer-events:none;overflow:hidden}
.whiteboard-prototype{position:absolute;left:0;top:0;transform-origin:0 0;display:flex;flex-direction:column;box-sizing:border-box;border:2px solid var(--accent);border-radius:6px;background:var(--bg);color:var(--ink);font:16px var(--ui);pointer-events:none;cursor:default;overflow:hidden}
.whiteboard-prototype[hidden]{display:none}
.whiteboard-prototype header{display:flex;flex-wrap:wrap;align-items:center;justify-content:space-between;gap:10px;padding:12px 16px;border-bottom:1px solid var(--line)}
.whiteboard-prototype header strong{font-size:20px}
.whiteboard-prototype header strong[role="button"]{pointer-events:auto;cursor:help}
.whiteboard-prototype header strong[role="button"]:focus-visible{outline:3px solid var(--accent);outline-offset:2px}
.whiteboard-prototype-actions{display:flex;align-items:center;flex-wrap:wrap;gap:8px}
.whiteboard-prototype button,.whiteboard-prototype a{pointer-events:auto;font:inherit;color:var(--ink);background:var(--bg);border:1px solid var(--line);padding:6px 10px;border-radius:3px;text-decoration:none;cursor:pointer}
.whiteboard-prototype button:hover,.whiteboard-prototype a:hover{border-color:var(--accent)}
.whiteboard-prototype button:focus-visible,.whiteboard-prototype a:focus-visible{outline:3px solid var(--accent);outline-offset:2px}
.whiteboard-prototype [hidden]{display:none}
.whiteboard-prototype-body{flex:1;min-height:0;padding:20px;overflow:auto}
.whiteboard-prototype-hint{color:var(--muted)}
.whiteboard-prototype-notice{margin:0;padding:10px 16px;background:var(--warning-bg,var(--bg));color:var(--ink);font-weight:600}
.whiteboard-prototype[data-prototype-active=true] .whiteboard-prototype-body{padding:0}
.whiteboard-prototype iframe{display:block;width:100%;height:100%;border:0;background:#fff;pointer-events:auto}
.whiteboard[data-prototype-navigation=true] .whiteboard-prototype iframe{pointer-events:none}
.whiteboard-prototype footer{display:flex;align-items:center;justify-content:space-between;gap:8px;padding:8px 16px;border-top:1px solid var(--line);font-size:13px}

@font-face{font-family:"Change Saga Diagram";src:url("/_diagram/fonts/go-regular.ttf") format("truetype")}
.whiteboard-viewport text,.erd-viewport svg[data-renderer] text{font-family:"Change Saga Diagram",system-ui,-apple-system,"Segoe UI",sans-serif}
/* Scope the canvas shell to the active page, including boosted navigation. */
body:has(#view-saga.active .whiteboard-canvas){--top:0px}
body:has(#view-saga.active .whiteboard-canvas)>.topbar{display:none}
.shell:has(#view-saga.active .whiteboard-canvas){height:100dvh;min-height:0;overflow:hidden;display:grid}
.shell:has(#view-saga.active .whiteboard-canvas)>.sidebar{position:relative;top:auto;height:100%;max-height:none}
.shell:has(#view-saga.active .whiteboard-canvas)>.content{width:100%;height:100%;min-height:0;padding:0;overflow:hidden}
.shell:has(.whiteboard-canvas) #view-saga{height:100%}
.whiteboard-canvas{position:relative;height:100%;isolation:isolate;overflow:hidden}
.whiteboard-viewport{position:absolute;inset:0;overflow:hidden;background:var(--bg);cursor:grab;touch-action:none}
.whiteboard-toolbar button[aria-pressed="true"]{background:var(--accent-soft);border-color:var(--accent)}
.whiteboard-stale-elements{color:var(--warning-ink,var(--ink));max-width:340px}
.whiteboard-viewport [data-evidence-badge]{fill:var(--warning-ink,var(--ink));font-size:16px;font-weight:700;paint-order:stroke;stroke:var(--bg);stroke-width:3px;pointer-events:none}
.whiteboard-viewport>svg{display:block;width:100%;height:100%;max-width:none}
.whiteboard-viewport [data-diagram-summary] rect{fill:var(--bg);stroke:var(--accent);stroke-width:1.5}
.whiteboard-viewport [data-diagram-summary] text:not([font-weight]){fill:var(--ink);font-weight:600}
.whiteboard-viewport [data-frame-detail]>svg{overflow:visible}
.whiteboard-viewport:focus-visible{outline:2px solid var(--accent);outline-offset:-2px}
.whiteboard-viewport.whiteboard-dragging{cursor:grabbing;user-select:none}
.whiteboard-viewport [data-whiteboard-selectable]{cursor:pointer}
.whiteboard-viewport [data-frame-path]>rect:first-of-type{fill:transparent;stroke:transparent}
.whiteboard-viewport [data-frame-path]:hover>rect:first-of-type{stroke:var(--accent)}
.whiteboard-source-revision{display:block;margin-top:4px;color:var(--muted);font:11px/1.4 var(--mono);overflow-wrap:anywhere}
.whiteboard-viewport [data-whiteboard-selectable]:focus-visible{outline:3px solid var(--accent)}
.whiteboard-overlay{position:absolute;z-index:1;background:var(--bg);border:1px solid var(--line-soft);border-radius:10px;box-shadow:0 3px 14px #1f232812;font:13px/1.5 var(--ui)}
.whiteboard-heading{top:20px;left:20px;width:max-content;max-width:min(460px,calc(100% - 40px));padding:12px 16px}
.whiteboard-heading h1{margin:0;font:600 18px/1.35 var(--ui);overflow-wrap:anywhere}
.whiteboard-description{margin-top:4px;color:var(--muted)}
.whiteboard-description summary,.whiteboard-sources summary{cursor:pointer}
.whiteboard-description-body{max-height:calc(100dvh - 220px);overflow:auto;color:var(--ink)}
.whiteboard-description-body .fragment{margin:12px 0;padding:0}
/* Dim only an element's own paint; a matching descendant stays full strength. */
.whiteboard-viewport [data-filter-match="false"]>:not([data-intent]):not(:has([data-intent])){opacity:.18!important}
.whiteboard-viewport [data-intent-badge]{paint-order:stroke;stroke:var(--bg);stroke-width:3px;font-weight:600}
.whiteboard-prototype[data-filter-match="false"]{filter:opacity(.18)}
.whiteboard-filter-control{position:absolute;bottom:calc(100% + 8px);right:0;max-width:100%;display:flex;align-items:center;gap:8px;padding:4px;background:var(--bg);border:1px solid var(--line);border-radius:6px}
.whiteboard-filters{position:relative}
.whiteboard-filters summary{cursor:pointer;padding:6px 9px;border:1px solid var(--line);border-radius:5px}
.whiteboard-filter-options{position:absolute;bottom:100%;right:0;width:320px;max-width:80vw;max-height:55vh;overflow:auto;padding:12px;background:var(--bg);border:1px solid var(--line);border-radius:6px}
.whiteboard-filter-options fieldset{margin:0 0 8px;padding:8px;border:1px solid var(--line)}
.whiteboard-filter-options label{display:flex;gap:8px;margin:6px 0}
.whiteboard-filter-options p{font-size:12px;color:var(--muted)}
.whiteboard-scope-picker{position:relative;margin-bottom:12px}
.whiteboard-filter-options .whiteboard-scope-label{display:block;margin:8px 0 6px}
.whiteboard-scope-search{box-sizing:border-box;width:100%;min-width:0;background:var(--bg);color:var(--ink);border:1px solid var(--line);border-radius:5px;padding:8px;font:inherit}
.whiteboard-scope-options{position:absolute;top:100%;left:0;right:0;z-index:2;max-height:220px;overflow:auto;background:var(--bg);border:1px solid var(--line);border-radius:5px;box-shadow:0 6px 18px #0002}
.whiteboard-scope-options[hidden],.whiteboard-scope-options [hidden]{display:none!important}
.whiteboard-scope-options [role="option"]{display:flex;align-items:center;gap:8px;padding:8px;cursor:pointer}
.whiteboard-scope-options [data-active="true"]{background:var(--accent-soft);outline:1px solid var(--accent);outline-offset:-1px}
.whiteboard-scope-options small{display:block;font-size:11px;color:var(--muted)}
.whiteboard-scope-check{display:inline-grid;place-items:center;width:14px;height:14px;flex-shrink:0;border:1px solid var(--line);border-radius:3px}
.whiteboard-scope-options [aria-selected="true"] .whiteboard-scope-check:after{content:"✓"}
.whiteboard-scope-summary{max-height:60px;overflow:auto;overflow-wrap:anywhere}
.whiteboard-toolbar [data-whiteboard-filter-count]{min-width:0;font-size:12px}
.whiteboard-toolbar{bottom:20px;left:20px;right:20px;width:fit-content;max-width:calc(100% - 40px);margin:0 auto;display:flex;flex-wrap:wrap;align-items:center;gap:6px;padding:8px}
.whiteboard-toolbar[hidden]{display:none}
.whiteboard-toolbar button,.whiteboard-toolbar select,.whiteboard-sources button{background:var(--bg);color:var(--ink);border:1px solid var(--line);border-radius:5px;padding:6px 9px;font:inherit;cursor:pointer}
.whiteboard-toolbar label{max-width:100%;display:flex;align-items:center;gap:6px;margin-left:10px}
.whiteboard-toolbar select{min-width:0;max-width:220px;flex:1}
.whiteboard-toolbar output{min-width:44px;text-align:center;font-variant-numeric:tabular-nums}
.whiteboard-toolbar [data-whiteboard-mode]{color:var(--muted);font-size:11px}
.whiteboard-help{font:12px/1.5 var(--ui);color:var(--muted);margin:8px 0}
.whiteboard-sources{top:20px;right:20px;max-width:min(420px,calc(100% - 40px));padding:10px 14px}
.whiteboard-sources[open]{width:420px;z-index:2}
.whiteboard-sources-body{max-height:calc(100dvh - 180px);overflow:auto;margin-top:8px}
.whiteboard-sources ul{list-style:none;padding:0}
.whiteboard-sources li{overflow-wrap:anywhere;border-bottom:1px solid var(--line);padding:8px 0}
.whiteboard-sources li p{margin:5px 0;color:var(--muted)}
.whiteboard-sources .app-page-section{margin-top:18px}
.whiteboard-selected-relationship{outline:2px solid var(--accent);outline-offset:3px}
@media(max-width:1200px){.whiteboard-sources{top:auto;bottom:88px}.whiteboard-sources-body{max-height:calc(100dvh - 240px)}.whiteboard-toolbar [data-whiteboard-mode]{display:none}}
@media(max-width:760px){
.shell:has(#view-saga.active .whiteboard-canvas){grid-template-columns:min(190px,30vw) minmax(0,1fr)}
.whiteboard-heading{top:12px;left:12px;max-width:calc(100% - 24px);padding:10px 12px}
.whiteboard-heading h1{font-size:16px}
.whiteboard-toolbar{bottom:12px;left:12px;right:12px;max-width:calc(100% - 24px)}
.whiteboard-toolbar label{margin-left:0;flex:1 1 100%}
.whiteboard-toolbar select{max-width:100%;width:0}
.whiteboard-toolbar button{min-height:44px}
.whiteboard-sources{bottom:136px;right:12px;max-width:calc(100% - 24px)}
}
`

// The canvas receives the same compiled scene on both rendering paths. These
// values are runtime metadata, never a replacement for the authored document.
func whiteboardAbstractionMetadata(doc diagram.Document, c *diagram.Composition) string {
	scene := c.Abstraction()
	if scene == nil {
		return ""
	}
	value := struct {
		Width       float64                   `json:"width"`
		Height      float64                   `json:"height"`
		Viewport    *diagram.Box              `json:"viewport,omitempty"`
		Abstraction *diagram.Abstraction      `json:"abstraction,omitempty"`
		Scene       *diagram.AbstractionScene `json:"scene"`
	}{doc.Width, doc.Height, doc.Viewport, doc.Abstraction, scene}
	data, _ := json.Marshal(value)
	return string(data)
}
