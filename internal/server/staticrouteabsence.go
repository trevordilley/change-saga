package server

import (
	"fmt"
	"reflect"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

const staticObservingReason = "Observing has no change; open the Saga with --against to compare."

// This is the sole accepted native absence. It reproduces writeHistorySurface's
// observing http.Error response, without manufacturing a normal descriptor.
func staticObservingAbsence(spec SurfaceSpec, request StaticRequest) StaticNativeAbsence {
	return StaticNativeAbsence{Selector: spec.canonicalRequest, Request: request, ExpectedInput: spec.InputFingerprint,
		Mode: fragmentcache.NoComparison, Status: 404, MediaType: "text/plain; charset=utf-8",
		Headers: []fragmentcache.Header{{Name: fragmentcache.HeaderContentTypeOptions, Value: "nosniff"}},
		Body:    staticObservingReason + "\n", Reason: staticObservingReason}
}
func (a StaticNativeAbsence) Validate() error {
	expected, err := NativeStaticRequest(ChangeSurfaceRequest())
	if err != nil {
		return err
	}
	actualKey, err := a.Request.Key()
	if err != nil {
		return err
	}
	expectedKey, _ := expected.Key()
	selector, _ := ChangeSurfaceRequest().canonical()
	if a.Selector != string(selector) || actualKey != expectedKey || a.Mode != fragmentcache.NoComparison ||
		a.Status != 404 || a.MediaType != "text/plain; charset=utf-8" || a.Reason != staticObservingReason || a.Body != staticObservingReason+"\n" ||
		!reflect.DeepEqual(a.Headers, []fragmentcache.Header{{Name: fragmentcache.HeaderContentTypeOptions, Value: "nosniff"}}) {
		return fmt.Errorf("absence is not the exact native observing change contract")
	}
	return a.ExpectedInput.Validate()
}
