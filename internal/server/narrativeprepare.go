package server

import (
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
	Body        []byte
	ContentType string
	Descriptor  fragmentcache.Descriptor
	Entry       *fragmentcache.Entry
}

type narrativePreparer struct {
	cache   narrativeLookup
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
func (p narrativePreparer) prepareNarrativeFragment(document *saga.Saga, target string, tmpl *template.Template, context *fragmentcache.ContextKey) (preparedNarrativeFragment, bool, error) {
	surface := fragmentcache.Surface{Target: target, Representation: "narrative-html", Version: 1}
	renderer := narrativeRenderer()
	capture := p.capture
	if capture == nil {
		capture = saga.CaptureNarrativeFragment
	}
	captured, err := captureNarrativeInputsWith(document, target, surface, renderer, capture)
	if err != nil {
		return preparedNarrativeFragment{}, false, nil
	}
	var result preparedNarrativeFragment
	if p.cache != nil {
		if hit, ok := p.cache.Lookup(captured.Key, surface, renderer); ok {
			result = preparedNarrativeFragment{Body: hit.Body, ContentType: hit.ContentType, Descriptor: hit.Descriptor}
		}
	}
	if result.Descriptor.Input == "" {
		render := p.render
		if render == nil {
			render = renderNarrativeFragment
		}
		body, contentType, err := render(tmpl, captured.Inputs)
		if err != nil {
			return preparedNarrativeFragment{}, true, err
		}
		result = preparedNarrativeFragment{Body: body, ContentType: contentType, Descriptor: fragmentcache.Descriptor{
			Version: fragmentcache.IdentityVersion, Input: captured.Key, Surface: surface, Renderer: renderer,
			ContentType: contentType, Output: fragmentcache.DigestOutput(body), Dependencies: []fragmentcache.OutputDigest{},
		}}
	}
	if context != nil {
		result.Entry = &fragmentcache.Entry{Version: fragmentcache.IdentityVersion, Context: *context, Surface: surface, Input: captured.Key}
	}
	return result, true, nil
}
