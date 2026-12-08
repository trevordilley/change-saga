package server

import (
	"encoding/json"
	"fmt"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

// capturedNarrativeInputs pairs owned render inputs with their exact key. A
// successful live capture is only a bounded observation, never a commit claim.
// Callers own Inputs and must not mutate them while using Key or rendering.
type capturedNarrativeInputs struct {
	Inputs saga.NarrativeFragmentInputs
	Key    fragmentcache.InputKey
}

// captureNarrativeInputs resolves through the current validated narrative, then
// compares two complete package captures. Any error is a cache bypass: callers
// retain their existing live fallback and must neither look up nor persist a
// prepared result for this attempt. No producer, template or cache runs here.
func captureNarrativeInputs(document *saga.Saga, target string, surface fragmentcache.Surface, renderer fragmentcache.Renderer) (capturedNarrativeInputs, error) {
	return captureNarrativeInputsWith(document, target, surface, renderer, saga.CaptureNarrativeFragment)
}

type narrativeCaptureFunc func(string, string, *saga.Fragment) (saga.NarrativeFragmentInputs, saga.Validation, error)

// The injected capture seam makes an edit between observations deterministic
// in tests without a global hook, retry loop or filesystem timing assumption.
func captureNarrativeInputsWith(document *saga.Saga, target string, surface fragmentcache.Surface, renderer fragmentcache.Renderer, capture narrativeCaptureFunc) (capturedNarrativeInputs, error) {
	if document == nil || document.Section == nil {
		return capturedNarrativeInputs{}, fmt.Errorf("narrative capture requires a validated document")
	}
	selected := findFragmentByTarget(document, target)
	if selected == nil || surface.Target != target {
		return capturedNarrativeInputs{}, fmt.Errorf("narrative capture requires a known matching surface target")
	}
	var result capturedNarrativeInputs
	for i := 0; i < 2; i++ {
		inputs, validation, err := capture(document.Root, document.Manifest.ID, selected)
		if err != nil {
			return capturedNarrativeInputs{}, err
		}
		if !validation.Valid {
			return capturedNarrativeInputs{}, fmt.Errorf("narrative capture failed validation")
		}
		key, err := narrativeInputKey(inputs, surface, renderer)
		if err != nil {
			return capturedNarrativeInputs{}, err
		}
		if i == 1 && key != result.Key {
			return capturedNarrativeInputs{}, fmt.Errorf("narrative inputs changed between captures")
		}
		result = capturedNarrativeInputs{Inputs: inputs, Key: key}
	}
	return result, nil
}

// Canonical struct JSON captures every typed field in declaration order. There
// are no maps, arbitrary objects, checkout paths, global stats or source commits
// in the preimage. Renderer and representation identity are explicit arguments.
func narrativeInputKey(inputs saga.NarrativeFragmentInputs, surface fragmentcache.Surface, renderer fragmentcache.Renderer) (fragmentcache.InputKey, error) {
	if inputs.Target != surface.Target {
		return "", fmt.Errorf("narrative input target does not match surface")
	}
	encoded, err := json.Marshal(inputs)
	if err != nil {
		return "", err
	}
	return (fragmentcache.CapturedInputs{
		Version: fragmentcache.IdentityVersion, Surface: surface, Renderer: renderer,
		Values: []fragmentcache.InputValue{{Name: "narrative-fragment", Value: encoded}},
	}).Fingerprint()
}
