package server

import (
	"bytes"
	"fmt"
	"html/template"

	"github.com/twentyideas/changesaga/internal/saga"
)

// renderNarrativeFragment renders already captured ordinary prose with the
// native fragment template and local-live links. Eligibility belongs to capture;
// this producer has no document, filesystem, comparison, or HTTP dependencies.
// The returned bytes belong to the caller. A template failure discards all output.
func renderNarrativeFragment(tmpl *template.Template, inputs saga.NarrativeFragmentInputs) ([]byte, string, error) {
	return renderNarrativeFragmentWith(inputs, makeNarrativeFragmentView, func(body *bytes.Buffer, view *fragmentView) error {
		return tmpl.ExecuteTemplate(body, "fragment", view)
	})
}

// Separate projection/template seams measure actual stages in the demand path,
// including the absence of Markdown projection and template execution on hits.
func renderNarrativeFragmentWith(inputs saga.NarrativeFragmentInputs, project func(saga.NarrativeFragmentInputs) *fragmentView, execute func(*bytes.Buffer, *fragmentView) error) ([]byte, string, error) {
	if inputs.MediaType != "text/markdown" && inputs.MediaType != "text/plain" {
		return nil, "", fmt.Errorf("render narrative fragment: %w: media type %q", saga.ErrNarrativeCaptureUnsupported, inputs.MediaType)
	}
	var body bytes.Buffer
	if err := execute(&body, project(inputs)); err != nil {
		return nil, "", fmt.Errorf("render narrative fragment: %w", err)
	}
	return body.Bytes(), "text/html; charset=utf-8", nil
}

// makeNarrativeFragmentView adapts only captured metadata to the shared view.
// In particular it never calls the disk-backed makeFragmentView with an empty
// Directory, and supplies no evidence or snapshot that could resolve source code.
func makeNarrativeFragmentView(inputs saga.NarrativeFragmentInputs) *fragmentView {
	fragment := &saga.Fragment{
		ID: inputs.ID, Target: inputs.Target, Title: inputs.Title,
		MediaType: inputs.MediaType, Entrypoint: inputs.Entrypoint,
		HasCode: inputs.HasCode, Landmarks: make([]saga.Landmark, len(inputs.Landmarks)),
	}
	for i, landmark := range inputs.Landmarks {
		fragment.Landmarks[i] = saga.Landmark{
			ID: landmark.ID, Target: landmark.Target, Label: landmark.Label,
			Selector: landmark.Selector, Hotspot: landmark.Hotspot, HasCode: landmark.HasCode,
		}
	}
	view := makeFragmentViewBase(fragment, viewScope{})
	setNarrativeFragmentBody(view, inputs.Body)
	return view
}

// setNarrativeFragmentBody is shared with the ordinary live path so Markdown
// anchors, record links, plain-text escaping, and empty-body fallbacks agree.
func setNarrativeFragmentBody(view *fragmentView, body []byte) {
	switch view.MediaType {
	case "text/markdown":
		view.Markdown = markdownWithAnchors(string(body), view.DOMID)
	case "text/plain":
		view.Plain = string(body)
	}
}
