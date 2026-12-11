package server

import (
	"context"
	"html/template"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

type narrativeLookup interface {
	Lookup(fragmentcache.InputKey, fragmentcache.Surface, fragmentcache.Renderer) (fragmentcache.Fragment, bool)
}

// preparedNarrativeFragment owns everything needed to serve or republish this
// result, even if cleanup removes its original cache object after Lookup.
// Entry is optional: byte preparation is independent of context bookkeeping.
type preparedNarrativeFragment struct {
	Body           []byte
	ContentType    string
	Descriptor     fragmentcache.Descriptor
	Entry          *fragmentcache.Entry
	Discovery      []byte
	DiscoveryStore *fragmentcache.Store
}

type narrativePreparer struct {
	cache   narrativeLookup
	shared  *fragmentcache.SharedReader
	capture narrativeCaptureFunc
	render  func(*template.Template, saga.NarrativeFragmentInputs) ([]byte, string, error)
}

func narrativeRenderer() fragmentcache.Renderer {
	return fragmentcache.Renderer{ID: rendererIdentity, FormatVersion: 1}
}

// prepareNarrativeFragment captures before lookup and renders that same owned
// capture once on a miss. eligible=false means capture failed or is unsupported;
// callers must use their live fallback, without cache lookup or persistence.
// Producer failures are errors, never a reason to serve partial output or retry.
func (p narrativePreparer) prepareNarrativeFragment(document *saga.Saga, target string, tmpl *template.Template, contextKey *fragmentcache.ContextKey) (preparedNarrativeFragment, bool, error) {
	return p.prepareNarrativeFragmentContext(context.Background(), document, target, tmpl, contextKey)
}

// HTTP callers pass request cancellation through capture, shared lookup and
// ordinary generation. Direct/warmed callers retain the original wrapper.
func (p narrativePreparer) prepareNarrativeFragmentContext(ctx context.Context, document *saga.Saga, target string, tmpl *template.Template, contextKey *fragmentcache.ContextKey) (preparedNarrativeFragment, bool, error) {
	preparer := SurfacePreparer{Cache: p.cache, Shared: p.shared, Producer: NarrativeSurfaceProducer{Document: document, Template: tmpl, capture: p.capture, render: p.render}}
	spec, err := preparer.DescribeSurface(ctx, CapturedViewContext{}, NarrativeSurfaceRequest(target))
	if err != nil {
		if ctx.Err() != nil {
			return preparedNarrativeFragment{}, true, ctx.Err()
		}
		return preparedNarrativeFragment{}, false, nil
	}
	ready, err := preparer.PrepareSurface(ctx, spec)
	if err != nil {
		return preparedNarrativeFragment{}, true, err
	}
	result := preparedNarrativeFragment{Body: ready.Body, ContentType: ready.MediaType, Descriptor: *ready.descriptor, Discovery: ready.discovery, DiscoveryStore: ready.discoveryStore}
	if contextKey != nil {
		result.Entry = &fragmentcache.Entry{Version: fragmentcache.IdentityVersion, Context: *contextKey, Surface: spec.Surface, Input: spec.InputFingerprint}
	}
	return result, true, nil
}
