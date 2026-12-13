package server

import (
	"context"
	"encoding/xml"
	"html/template"
	"net/url"
	"strings"

	"github.com/twentyideas/changesaga/internal/prototypes"
	"github.com/twentyideas/changesaga/internal/requirements"
)

type whiteboardPrototypeView struct {
	Path, Title, Summary, Href, Digest, FrameURL, Notice, Status string
	ViewportWidth                                                float64
}

func (a *app) whiteboardPrototypes(sagaID string, resolved *requirements.ResolvedWhiteboard) []whiteboardPrototypeView {
	description, err := resolved.Composition.Describe("")
	if err != nil {
		return nil
	}
	var views []whiteboardPrototypeView
	document, note := prototypes.Document{}, ""
	loaded := false
	// Do not load the registry at all for ordinary boards.
	for _, item := range description.Elements {
		if item.Element.Kind != "prototype" || item.Bounds == nil {
			continue
		}
		e := item.Element
		view := whiteboardPrototypeView{Path: item.Path, Title: e.Label, Summary: e.Summary, Digest: e.Source.Revision, Status: "Unavailable", ViewportWidth: e.ViewportWidth}
		id := strings.TrimPrefix(e.Source.Target, "urn:change-saga:"+sagaID+":prototype:")
		view.Href = prototypeHref(id) + "?" + url.Values{"content_digest": {e.Source.Revision}}.Encode()
		if !loaded {
			document, note = a.prototypeDocument(sagaID)
			loaded = true
		}
		if note != "" {
			view.Notice = "The registered prototypes are unavailable. Nothing was substituted."
		} else {
			p, revision, err := document.ResolvePin(e.Source.Target, e.Source.Revision)
			if err != nil {
				view.Notice = "Missing saved prototype source. Nothing was substituted."
			} else {
				source := a.prototypeSourceView(context.Background(), document, *p, *revision)
				view.FrameURL = source.FrameURL
				view.Notice = strings.TrimSpace(source.Stale + " " + source.Unavailable)
				switch {
				case source.Unavailable != "":
					view.Status = "Unavailable"
				case source.ExternalURL != "":
					view.Status = "Link only"
					view.Notice = strings.TrimSpace(view.Notice + " This provider opens on the full prototype page; in-canvas play is unavailable.")
				case revision.State == prototypes.StateRetired || p.CurrentRevision != nil && p.CurrentRevision.State == prototypes.StateRetired:
					view.Status = "Retired"
				case source.Stale != "":
					view.Status = "Stale"
				default:
					view.Status = "Saved prototype"
				}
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
