package server

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/saga"
)

type directorySummaryInputs struct {
	saga.NarrativeFragmentInputs
	Diagram     *diagram.Document
	Paper       bool
	AspectRatio string
}

// Capture owns raw summary content and notes before Markdown/visual/template
// execution. Native visual metadata is the only eager projection; its bytes
// remain an asset producer's responsibility. No package locator survives.
func captureDirectorySummary(root, sagaID string, f *saga.Fragment) (*directorySummaryInputs, error) {
	if saga.IsOrdinaryNarrativeFragment(f) {
		body, validation, err := saga.CaptureNarrativeFragment(root, sagaID, f)
		if err != nil {
			return nil, err
		}
		if !validation.Valid {
			return nil, fmt.Errorf("invalid directory summary")
		}
		return &directorySummaryInputs{NarrativeFragmentInputs: body}, nil
	}
	relative, err := filepath.Rel(root, f.Directory)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("directory summary must remain inside its Saga")
	}
	if filepath.IsAbs(f.Entrypoint) || filepath.Clean(filepath.FromSlash(f.Entrypoint)) != filepath.FromSlash(f.Entrypoint) || strings.HasPrefix(f.Entrypoint, "../") {
		return nil, fmt.Errorf("invalid summary entrypoint")
	}
	body, err := os.ReadFile(filepath.Join(f.Directory, filepath.FromSlash(f.Entrypoint)))
	if err != nil {
		return nil, err
	}
	out := &directorySummaryInputs{NarrativeFragmentInputs: saga.NarrativeFragmentInputs{ID: f.ID, Target: f.Target, Title: f.Title, MediaType: f.MediaType, Entrypoint: f.Entrypoint, HasCode: f.HasCode, Body: body}}
	if f.Diagram != nil {
		if filepath.IsAbs(f.Diagram.Source) || filepath.Clean(filepath.FromSlash(f.Diagram.Source)) != filepath.FromSlash(f.Diagram.Source) || f.Diagram.Source == ".." || strings.HasPrefix(f.Diagram.Source, "../") {
			return nil, fmt.Errorf("invalid summary diagram source")
		}
		source, err := os.ReadFile(filepath.Join(f.Directory, filepath.FromSlash(f.Diagram.Source)))
		if err != nil {
			return nil, err
		}
		doc, err := diagram.Decode(source)
		if err != nil {
			return nil, err
		}
		for i := range doc.Elements {
			doc.Elements[i].Evidence = nil
			doc.Elements[i].Selections = nil
			doc.Elements[i].DocumentationView = ""
		}
		out.Diagram = &doc
	}
	if f.MediaType == "text/html" || f.MediaType == "image/svg+xml" {
		out.Paper = fragmentPaper(f)
	}
	if f.MediaType == "image/svg+xml" {
		out.AspectRatio = svgAspectRatio(string(body))
	}
	return out, nil
}
func (inputs *directorySummaryInputs) view(f *saga.Fragment) *fragmentView {
	view := makeFragmentViewBase(f, viewScope{})
	notes := slideNotesFromSource(inputs.Diagram, view.DOMID)
	bound := map[string]bool{}
	for _, landmark := range view.LandmarkViews {
		if landmark.Selector.Type == "element" {
			landmark.Note, bound[landmark.Selector.ElementID] = notes.html[landmark.Selector.ElementID], true
		}
	}
	view.ElementNotes = notes.unbound(bound)
	switch f.MediaType {
	case "text/markdown", "text/plain":
		setNarrativeFragmentBody(view, inputs.Body)
	case "text/html", "image/svg+xml":
		view.Interactive, view.Paper = true, inputs.Paper
		if f.MediaType == "image/svg+xml" {
			view.AspectRatio = inputs.AspectRatio
			if view.AspectRatio != "" {
				view.URL += "?saga_aspect=" + url.QueryEscape(view.AspectRatio)
			}
		}
	default:
		view.Image = strings.HasPrefix(f.MediaType, "image/")
		view.Paper = view.Image
	}
	return view
}
