package server

import (
	"net/url"
	"strings"
)

// applyFragmentContent is the native body/notes projection, shared by the live
// endpoint and detached wrapper inputs. Call only after the input-key lookup.
func applyFragmentContent(view *fragmentView, notes slideNotes, data []byte, available bool) {
	bound := map[string]bool{}
	for _, landmark := range view.LandmarkViews {
		if landmark.Selector.Type == "element" {
			landmark.Note, bound[landmark.Selector.ElementID] = notes.html[landmark.Selector.ElementID], true
		}
	}
	view.ElementNotes = notes.unbound(bound)
	switch view.MediaType {
	case "text/markdown", "text/plain":
		if available {
			setNarrativeFragmentBody(view, data)
		}
	case "text/html", "image/svg+xml":
		view.Interactive, view.Paper = true, !available || visualPaperBytes(view.MediaType, data)
		if view.MediaType == "image/svg+xml" && available {
			view.AspectRatio = svgAspectRatio(string(data))
			if view.AspectRatio != "" {
				view.URL += "?saga_aspect=" + url.QueryEscape(view.AspectRatio)
			}
		}
	default:
		view.Image = strings.HasPrefix(view.MediaType, "image/")
		view.Paper = view.Image
	}
}
