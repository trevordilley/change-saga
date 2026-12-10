package server

import (
	"errors"
	"net/http"
)

// Demand captures the same raw native inputs as selected export, paired with
// its actual current roots and resolver. It borrows no extracted snapshot.
// Admission/capture failures retain the handler's existing error contract.
func (a *app) writeLiveTechnicalInspector(w http.ResponseWriter, r *http.Request) bool {
	document := a.narrativeDocument(r.Context())
	if document == nil {
		return false
	}
	code := PinnedCodeSurfaceProducer{Document: document, Template: a.template, SourceRoot: a.sourceDir, Range: a.rng, AllowUnavailable: true, live: a}
	sources, err := newInspectorCaptureSources(r.Context(), a.root, document, CapturedViewContext{}, code)
	if err != nil {
		return false
	}
	q := r.URL.Query()
	args := TechnicalInspectorArgs{Target: q.Get("target"), ContentDigest: q.Get("content_digest"), Board: q.Get("board"), Element: q.Get("element"), Relationship: q.Get("relationship"), Interaction: q.Get("interaction"), Item: q.Get("item"), Panel: q.Get("panel"), Saved: q.Get("saved") == "1"}
	// Native endpoints consume only their own selectors. Unrelated query values
	// have never changed their response or their resource identity.
	switch r.URL.Path {
	case "/api/technical-usages":
		args = TechnicalInspectorArgs{Target: args.Target}
	case "/api/whiteboard-element":
		args = TechnicalInspectorArgs{Board: args.Board, ContentDigest: args.ContentDigest, Element: args.Element, Panel: args.Panel, Saved: args.Saved}
	case "/api/diagram-annotation":
		args = TechnicalInspectorArgs{Target: args.Target, ContentDigest: args.ContentDigest, Relationship: args.Relationship, Panel: args.Panel}
	case "/api/documentation":
		args = TechnicalInspectorArgs{Target: args.Target, ContentDigest: args.ContentDigest, Relationship: args.Relationship, Interaction: args.Interaction, Item: args.Item}
	default:
		return false
	}
	// Preserve native precedence: interaction drawers ignore relationship/item,
	// and only the explicit code panel changes annotation representation.
	if args.Interaction != "" {
		args.Relationship, args.Item = "", ""
	}
	if args.Panel != "code" {
		args.Panel = ""
	}
	producer := TechnicalInspectorSurfaceProducer{Template: a.template, live: sources}
	preparer := a.liveSurfacePreparer(producer)
	spec, err := preparer.DescribeSurface(r.Context(), CapturedViewContext{}, TechnicalInspectorRequest(r.URL.Path, args))
	if err != nil {
		return false
	}
	provisional := false
	switch input := spec.OwnedInputs.(type) {
	case technicalInspectorInputs:
		provisional = pinnedInputsProvisional(input.Code) || input.Evidence.Provisional
	case PinnedCodeSurfaceInputs:
		provisional = pinnedInputsProvisional(input)
	}
	if provisional {
		// Diagnostics remain readable without a successful lookup/descriptor or
		// optional publication, and demand captures again on the next request.
		response, err := producer.RenderSurface(r.Context(), spec)
		if err != nil && !errors.Is(err, ErrPinnedCodeProvisional) {
			return false
		}
		writeIncrementalHeaders(w, response.MediaType)
		_, _ = w.Write(response.Body)
		return true
	}
	ready, err := preparer.PrepareSurface(r.Context(), spec)
	if err != nil {
		return false
	}
	writeIncrementalHeaders(w, ready.MediaType)
	for _, header := range ready.Headers {
		w.Header().Set(string(header.Name), header.Value)
	}
	if ready.Status != 0 {
		w.WriteHeader(ready.Status)
	}
	n, err := w.Write(ready.Body)
	if err == nil && n == len(ready.Body) && http.NewResponseController(w).Flush() == nil {
		a.submitNativePrepared(document, ready)
	}
	return true
}
