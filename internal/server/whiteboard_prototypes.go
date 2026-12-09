package server

import (
	"context"
	"encoding/xml"
	"html/template"
	"net/url"
	"strings"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/prototypes"
	"github.com/twentyideas/changesaga/internal/requirements"
)

type whiteboardPrototypeView struct {
	Path, Title, Summary, Href, Digest, FrameURL, Notice, Status string
}

// technicalPrototypeInputs records native source/package availability without
// constructing canvas HTML or projecting labels before the page key is known.
type technicalPrototypeAssetSelection struct {
	Path string
	Args AssetArgs
}
type technicalPrototypeInputs struct {
	Assets                                                     []technicalPrototypeAssetSelection
	Path                                                       string
	Element                                                    diagram.Element
	RegistryUnavailable, Missing, SavedRetired, CurrentRetired bool
	FrameURL, Stale, Unavailable, ExternalURL                  string
}

func (a *app) whiteboardPrototypes(sagaID string, resolved *requirements.ResolvedWhiteboard) []whiteboardPrototypeView {
	inputs, _ := captureWhiteboardPrototypes(context.Background(), sagaID, resolved.Composition,
		func() (prototypes.Document, string) { return a.prototypeDocument(sagaID) },
		func(document *prototypes.Document, target, revision string) (*prototypes.Prototype, *prototypes.Revision, error) {
			return document.ResolvePin(target, revision)
		}, a.prototypeSourceView)
	return projectTechnicalPrototypes(inputs)
}
func captureWhiteboardPrototypes(ctx context.Context, sagaID string, composition *diagram.Composition,
	load func() (prototypes.Document, string), resolve func(*prototypes.Document, string, string) (*prototypes.Prototype, *prototypes.Revision, error),
	source func(context.Context, prototypes.Document, prototypes.Prototype, prototypes.Revision) prototypePageView) ([]technicalPrototypeInputs, error) {
	description, err := composition.Describe("")
	if err != nil {
		return nil, err
	}
	var inputs []technicalPrototypeInputs
	var document prototypes.Document
	note, loaded := "", false
	for _, item := range description.Elements {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if item.Element.Kind != "prototype" || item.Bounds == nil {
			continue
		}
		input := technicalPrototypeInputs{Path: item.Path, Element: item.Element}
		if !loaded {
			document, note = load()
			loaded = true
		}
		input.RegistryUnavailable = note != ""
		if note == "" {
			p, revision, err := resolve(&document, item.Element.Source.Target, item.Element.Source.Revision)
			input.Missing = err != nil
			if err == nil {
				value := source(ctx, document, *p, *revision)
				input.FrameURL, input.Stale, input.Unavailable, input.ExternalURL = value.FrameURL, value.Stale, value.Unavailable, value.ExternalURL
				input.SavedRetired = revision.State == prototypes.StateRetired
				input.CurrentRetired = p.CurrentRevision != nil && p.CurrentRevision.State == prototypes.StateRetired
			}
		}
		inputs = append(inputs, input)
	}
	return inputs, nil
}
func projectTechnicalPrototypes(inputs []technicalPrototypeInputs) []whiteboardPrototypeView {
	var views []whiteboardPrototypeView
	for _, input := range inputs {
		e := input.Element
		view := whiteboardPrototypeView{Path: input.Path, Title: e.Label, Summary: e.Summary, Digest: e.Source.Revision, Status: "Unavailable"}
		id := lastSegment(e.Source.Target)
		view.Href = prototypeHref(id) + "?" + url.Values{"content_digest": {e.Source.Revision}}.Encode()
		switch {
		case input.RegistryUnavailable:
			view.Notice = "The registered prototypes are unavailable. Nothing was substituted."
		case input.Missing:
			view.Notice = "Missing saved prototype source. Nothing was substituted."
		default:
			view.FrameURL = input.FrameURL
			view.Notice = strings.TrimSpace(input.Stale + " " + input.Unavailable)
			switch {
			case input.Unavailable != "":
				view.Status = "Unavailable"
			case input.ExternalURL != "":
				view.Status = "Link only"
				view.Notice = strings.TrimSpace(view.Notice + " This provider opens on the full prototype page; in-canvas play is unavailable.")
			case input.SavedRetired || input.CurrentRetired:
				view.Status = "Retired"
			case input.Stale != "":
				view.Status = "Stale"
			default:
				view.Status = "Saved prototype"
			}
		}
		views = append(views, view)
	}
	return views
}

// Disclosures remain visible in the lightweight overview, without mounting HTML.
func enhancePrototypePreviews(visual template.HTML, views []whiteboardPrototypeView) template.HTML {
	if len(views) == 0 {
		return visual
	}
	tree, err := readPresentationSVG(string(visual))
	if err != nil {
		return visual
	}
	byPath := map[string]whiteboardPrototypeView{}
	for _, view := range views {
		byPath[view.Path] = view
	}
	tree.walk(func(node *presentationSVG) {
		view, ok := byPath[node.attr("data-instance-path")]
		if !ok {
			return
		}
		node.set("data-prototype-state", view.Status)
		node.set("aria-label", view.Title+"; "+view.Status)
		node.children = append(node.children, &presentationSVG{name: "text", attrs: []xml.Attr{{Name: xml.Name{Local: "x"}, Value: "20"}, {Name: xml.Name{Local: "y"}, Value: "-12"}, {Name: xml.Name{Local: "data-prototype-badge"}, Value: view.Status}}, children: []*presentationSVG{{text: view.Status}}})
	})
	return template.HTML(tree.markup())
}
