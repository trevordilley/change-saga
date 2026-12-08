package server

import (
	"context"
	"html/template"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

// warmNarrativeFragments extends the watcher's existing sequential warm pass.
// It owns at most one prepared result beyond the bounded persistence intake;
// a refusal ends the pass without waiting or retaining bodies for a retry.
func (a *app) warmNarrativeFragments(ctx context.Context) {
	owner := a.fragmentPersistence
	if owner == nil || ctx.Err() != nil || owner.ctx.Err() != nil {
		return
	}
	files := a.sagaFiles(ctx)
	if ctx.Err() != nil || owner.ctx.Err() != nil {
		return
	}
	document := files.narrative()
	if document == nil || ctx.Err() != nil || owner.ctx.Err() != nil {
		return
	}
	observation := owner.contextFor(document)
	if observation == nil {
		return
	}
	// These stats only detect a superseded enumeration. They are neither render
	// inputs nor evidence of a clean commit; prepare still captures twice and
	// pairs the exact descriptor key with its own DTO. Even unchanged stats do
	// not promise an atomic working tree or that every edit will be warmed.
	current := func() bool {
		if ctx.Err() != nil || owner.ctx.Err() != nil {
			return false
		}
		_, fingerprint, _, err := sagaFingerprints(a.root, false)
		return err == nil && fingerprint == files.fingerprint && ctx.Err() == nil && owner.ctx.Err() == nil
	}
	// Keep cancellation checks inside the existing two-capture preparation too:
	// cancellation during a capture must prevent the next capture or producer.
	preparer := a.narratives
	if cache := preparer.cache; cache != nil {
		preparer.cache = warmNarrativeLookup{ctx: ctx, owner: owner, cache: cache}
	}
	capture := preparer.capture
	if capture == nil {
		capture = saga.CaptureNarrativeFragment
	}
	preparer.capture = func(root, id string, fragment *saga.Fragment) (saga.NarrativeFragmentInputs, saga.Validation, error) {
		if ctx.Err() != nil {
			return saga.NarrativeFragmentInputs{}, saga.Validation{}, ctx.Err()
		}
		if owner.ctx.Err() != nil {
			return saga.NarrativeFragmentInputs{}, saga.Validation{}, owner.ctx.Err()
		}
		return capture(root, id, fragment)
	}
	render := preparer.render
	if render == nil {
		render = renderNarrativeFragment
	}
	preparer.render = func(tmpl *template.Template, inputs saga.NarrativeFragmentInputs) ([]byte, string, error) {
		if ctx.Err() != nil {
			return nil, "", ctx.Err()
		}
		if owner.ctx.Err() != nil {
			return nil, "", owner.ctx.Err()
		}
		return render(tmpl, inputs)
	}
	var walk func(*saga.Section) bool
	walk = func(section *saga.Section) bool {
		if !current() {
			return false
		}
		for _, fragment := range section.Fragments {
			if !current() {
				return false
			}
			if !saga.IsOrdinaryNarrativeFragment(fragment) {
				continue
			}
			ready, eligible, err := preparer.prepareNarrativeFragment(document, fragment.Target, a.template, observation)
			if !current() {
				return false
			}
			if err == nil && eligible && !owner.trySubmit(ready) {
				return false
			}
		}
		for _, child := range section.Children {
			if !walk(child) {
				return false
			}
		}
		return true
	}
	walk(document.Section)
}

type warmNarrativeLookup struct {
	ctx   context.Context
	owner *fragmentPersistence
	cache narrativeLookup
}

func (lookup warmNarrativeLookup) Lookup(key fragmentcache.InputKey, surface fragmentcache.Surface, renderer fragmentcache.Renderer) (fragmentcache.Fragment, bool) {
	if lookup.ctx.Err() != nil || lookup.owner.ctx.Err() != nil {
		return fragmentcache.Fragment{}, false
	}
	return lookup.cache.Lookup(key, surface, renderer)
}
