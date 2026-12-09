package server

import (
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

func TestStaticNavigationStylesRetainLegacyNarrativeDescriptor(t *testing.T) {
	document, nativeSurface, _ := narrativeInputFixture(t)
	producer := NarrativeSurfaceProducer{Document: document, Template: serverTemplate(t)}
	preparer := SurfacePreparer{Producer: producer}
	spec, err := preparer.DescribeSurface(t.Context(), CapturedViewContext{}, NarrativeSurfaceRequest(nativeSurface.Target))
	if err != nil {
		t.Fatal(err)
	}
	result, err := preparer.PrepareSurface(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if spec.canonicalRequest == result.descriptor.Surface.Target || result.descriptor.Surface != nativeSurface {
		t.Fatal("fixture must preserve the original native narrative identity")
	}
	logical, err := NativeStaticRequest(spec.SurfaceRequest)
	if err != nil {
		t.Fatal(err)
	}
	response, err := staticNativeHTTPResponse(spec.canonicalRequest, *result.descriptor)
	if err != nil {
		t.Fatal(err)
	}
	key, err := logical.Key()
	if err != nil {
		t.Fatal(err)
	}
	entry := StaticRequestEntry{Key: key, Request: logical, Selector: spec.canonicalRequest,
		ExpectedInput: spec.InputFingerprint, Descriptor: *result.descriptor, Response: response}
	config := StaticRequestConfig{Entries: []StaticRequestEntry{entry}}
	got, err := staticNavigationNativeEntry(config, result)
	if err != nil || got.Selector != spec.canonicalRequest || got.Descriptor.Surface != nativeSurface {
		t.Fatal("native descriptor lost its independent typed request binding", err)
	}
	if _, err := staticNavigationStyles(config, nil, nil, []PrepareResult{result}, nil); err != nil {
		t.Fatal("ordinary native HTML was refused by style capture", err)
	}
	for _, name := range []string{"input", "descriptor", "body"} {
		t.Run(name, func(t *testing.T) {
			changed := cloneStaticPackageResult(result)
			bad := entry
			switch name {
			case "input":
				bad.ExpectedInput = fragmentcache.InputKey("input:v1:sha256:" + strings.Repeat("f", 64))
			case "descriptor":
				changed.descriptor.Surface.Target += "-other"
			case "body":
				changed.Body = append(changed.Body, ' ')
			}
			if _, err := staticNavigationNativeEntry(StaticRequestConfig{Entries: []StaticRequestEntry{bad}}, changed); err == nil {
				t.Fatal("foreign or changed native receipt accepted")
			}
		})
	}
}
