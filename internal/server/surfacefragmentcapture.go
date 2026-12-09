package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/semanticgraph"
)

// This concrete asset selector survives JSON ownership without losing the typed
// args behind SurfaceRequest. It is always reconstructed as a normal asset read.
type fragmentWrapperAsset struct {
	Kind         SurfaceKind
	Path         string
	Args         AssetArgs
	Inputs       AssetSurfaceInputs
	Dependencies []fragmentWrapperAssetSelection
}
type fragmentWrapperAssetSelection struct {
	Kind SurfaceKind
	Path string
	Args AssetArgs
}

func (a fragmentWrapperAssetSelection) request() SurfaceRequest {
	return assetRequest(a.Kind, a.Path, a.Args)
}
func (a fragmentWrapperAsset) request() SurfaceRequest { return assetRequest(a.Kind, a.Path, a.Args) }
func (i fragmentWrapperInputs) reads() ([]SurfaceRequest, error) {
	var reads []SurfaceRequest
	seen := map[string]bool{}
	add := func(r SurfaceRequest) error {
		key, e := r.canonical()
		if e != nil {
			return e
		}
		if !seen[string(key)] {
			seen[string(key)] = true
			reads = append(reads, r)
		}
		return nil
	}
	for _, a := range i.Assets {
		if e := add(a.request()); e != nil {
			return nil, e
		}
		for _, d := range a.Dependencies {
			if e := add(d.request()); e != nil {
				return nil, e
			}
		}
	}
	f := i.Fragment
	if e := add(HistorySurfaceRequest(f.Target)); e != nil {
		return nil, e
	}
	if i.HasCode {
		if e := add(PinnedCodeSurfaceRequest("/api/target-code", PinnedCodeArgs{Target: f.Target})); e != nil {
			return nil, e
		}
	}
	for _, m := range i.Landmarks {
		if m.HasCode {
			if e := add(PinnedCodeSurfaceRequest("/api/target-code", PinnedCodeArgs{Target: m.Landmark.Target})); e != nil {
				return nil, e
			}
		}
		if m.Item != nil && m.Item.Documentation != nil {
			if e := add(TechnicalInspectorRequest("/api/documentation", TechnicalInspectorArgs{Target: m.Item.Documentation.Target, ContentDigest: m.Item.Documentation.Revision, Item: m.Landmark.Target})); e != nil {
				return nil, e
			}
		}
	}
	return reads, nil
}

// CaptureSelectedFragmentWrappers must run inside ReadSelectedSnapshot. The
// supplied inventory is the real selected native asset producer's receipt;
// capture neither invents URLs nor treats source/visual files as wrapper HTML.
func CaptureSelectedFragmentWrappers(ctx context.Context, selected SelectedSnapshot, assets *AssetInventory) (*FragmentWrapperDataset, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if e := selected.ValidateSourceInputs(ctx); e != nil {
		return nil, e
	}
	document, v, e := saga.LoadNarrative(selected.SagaRoot)
	if e != nil {
		return nil, e
	}
	if !v.Valid {
		return nil, fmt.Errorf("fragment wrappers require valid selected narrative: %v", v.Issues)
	}
	if assets == nil {
		return nil, fmt.Errorf("fragment wrappers require selected asset receipts")
	}
	d := &FragmentWrapperDataset{}
	var records *requirements.Document
	var captureErr error
	productWalkSections(&saga.Saga{Section: document.Section}, func(section *saga.Section) {
		if captureErr != nil {
			return
		}
		for _, f := range section.Fragments {
			if saga.IsOrdinaryNarrativeFragment(f) {
				continue
			}
			if captureErr = ctx.Err(); captureErr != nil {
				return
			}
			i := fragmentWrapperInputs{Fragment: *f, HasCode: f.HasCode, Slide: f.SlideMeta, Diagram: f.Diagram}
			i.Fragment.Directory = ""
			i.Fragment.Landmarks = nil
			// Evidence is a lazy native read here; the empty endpoint scope never
			// resolves a source comparison or consumes its reference geometry.
			i.Fragment.Code = nil
			for _, m := range f.Landmarks {
				l := m
				l.Directory, l.Path = "", ""
				l.Code = nil
				i.Landmarks = append(i.Landmarks, fragmentWrapperLandmark{Landmark: l, HasCode: m.HasCode, Item: m.ItemMeta})
			}
			i.Body, captureErr = readAssetFile(selected.SagaRoot, f.Directory, f.Entrypoint)
			if captureErr != nil {
				return
			}
			expected := fragmentAssetURL(f)
			i.Assets, captureErr = captureFragmentWrapperAssets(ctx, assets, f.Target, f.Entrypoint, expected, i.Body)
			if captureErr != nil {
				return
			}
			if f.Diagram != nil {
				// Native optional notes remain absent when unavailable/undecodable; an
				// admitted structured pin, however, must still name its exact saved bytes.
				i.Notes, captureErr = readAssetFile(selected.SagaRoot, f.Directory, f.Diagram.Source)
				if captureErr != nil {
					return
				}
				if coderef.DigestBytes(i.Notes) != f.Diagram.SourceDigest {
					captureErr = fmt.Errorf("fragment diagram source pin mismatch")
					return
				}
			}
			if strings.Contains(f.Target, ":slide:") {
				if records == nil {
					r, e := requirements.LoadWithOptions(selected.SagaRoot, document.Manifest.ID, requirements.LoadOptions{GitSource: &selected.View.SagaGitSource})
					if e != nil {
						captureErr = e
						return
					}
					if e = semanticgraph.ProjectSlideCriterionLinks(document, &r); e != nil {
						captureErr = e
						return
					}
					records = &r
				}
				i.Stories, captureErr = captureFragmentWrapperStories(document, *records, f)
				if captureErr != nil {
					return
				}
			}
			// No selected absolute root survives, including private metadata pointers.
			raw, e := json.Marshal(i)
			if e != nil {
				captureErr = e
				return
			}
			var owned fragmentWrapperInputs
			if e = json.Unmarshal(raw, &owned); e != nil {
				captureErr = e
				return
			}
			if _, e = owned.reads(); e != nil {
				captureErr = e
				return
			}
			// Re-read consumed bytes to reject a capture spanning a working mutation.
			again, e := readAssetFile(selected.SagaRoot, f.Directory, f.Entrypoint)
			if e != nil || !bytes.Equal(again, i.Body) {
				captureErr = fmt.Errorf("fragment entrypoint changed during capture")
				return
			}
			if f.Diagram != nil {
				again, e = readAssetFile(selected.SagaRoot, f.Directory, f.Diagram.Source)
				if e != nil || !bytes.Equal(again, i.Notes) {
					captureErr = fmt.Errorf("fragment notes changed during capture")
					return
				}
			}
			d.entries = append(d.entries, owned)
		}
	})
	if captureErr != nil {
		return nil, captureErr
	}
	if e = selected.ValidateSourceInputs(ctx); e != nil {
		return nil, e
	}
	return d, ctx.Err()
}

// AssetInventory returns detached expected asset inputs for normal registration.
// Original URLs, schemes, provenance, dependencies and deferred checks survive.
func (d *FragmentWrapperDataset) AssetInventory() (*AssetInventory, error) {
	if d == nil {
		return nil, fmt.Errorf("fragment assets require captured dataset")
	}
	inventory := &AssetInventory{}
	seen := map[string][]byte{}
	for _, entry := range d.entries {
		for _, a := range entry.Assets {
			request := a.request()
			key, e := request.canonical()
			if e != nil {
				return nil, e
			}
			raw, e := json.Marshal(a)
			if e != nil {
				return nil, e
			}
			if previous, ok := seen[string(key)]; ok {
				if !bytes.Equal(previous, raw) {
					return nil, fmt.Errorf("fragment asset expectation collision")
				}
				continue
			}
			seen[string(key)] = raw
			var owned fragmentWrapperAsset
			if e = json.Unmarshal(raw, &owned); e != nil {
				return nil, e
			}
			for _, dep := range owned.Dependencies {
				owned.Inputs.Dependencies = append(owned.Inputs.Dependencies, dep.request())
			}
			inventory.Assets = append(inventory.Assets, CapturedAsset{Request: request, Inputs: owned.Inputs, ResourceURL: owned.Inputs.ResourceURL})
		}
	}
	return inventory, nil
}

func captureFragmentWrapperAssets(ctx context.Context, inventory *AssetInventory, target, file, resource string, body []byte) ([]fragmentWrapperAsset, error) {
	var result []fragmentWrapperAsset
	seen := map[string][]byte{}
	var add func(CapturedAsset) error
	add = func(asset CapturedAsset) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		a, ok := asset.Request.CanonicalArgs.(AssetArgs)
		if !ok {
			return fmt.Errorf("fragment asset requires typed args")
		}
		key, e := asset.Request.canonical()
		if e != nil {
			return e
		}
		input := fragmentWrapperAsset{Kind: asset.Request.Kind, Path: asset.Request.LogicalPath, Args: a, Inputs: asset.Inputs}
		for _, dep := range asset.Inputs.Dependencies {
			da, ok := dep.CanonicalArgs.(AssetArgs)
			if !ok {
				return fmt.Errorf("fragment asset requires typed asset dependency")
			}
			input.Dependencies = append(input.Dependencies, fragmentWrapperAssetSelection{Kind: dep.Kind, Path: dep.LogicalPath, Args: da})
		}
		if _, e := input.Inputs.canonicalSurfaceInputs(); e != nil {
			return e
		}
		raw, e := json.Marshal(input)
		if e != nil {
			return e
		}
		if previous, ok := seen[string(key)]; ok {
			if !bytes.Equal(previous, raw) {
				return fmt.Errorf("ambiguous fragment asset receipt")
			}
			return nil
		}
		seen[string(key)] = raw
		result = append(result, input)
		for _, dep := range asset.Inputs.Dependencies {
			wanted, e := dep.canonical()
			if e != nil {
				return e
			}
			found := false
			for _, candidate := range inventory.Assets {
				actual, e := candidate.Request.canonical()
				if e != nil {
					return e
				}
				if bytes.Equal(wanted, actual) {
					found = true
					if e = add(candidate); e != nil {
						return e
					}
				}
			}
			if !found {
				return fmt.Errorf("fragment asset missing required dependency %s", dep.LogicalPath)
			}
		}
		return nil
	}
	found := false
	for _, asset := range inventory.Assets {
		a, ok := asset.Request.CanonicalArgs.(AssetArgs)
		if !ok || a.Package != target || a.File != file {
			continue
		}
		if asset.ResourceURL != resource || asset.Inputs.ResourceURL != resource || asset.Request.LogicalPath != resource || asset.Inputs.Provenance != AssetAuthoredFragment && asset.Inputs.Provenance != AssetAuthoredSlide || !bytes.Equal(asset.Inputs.Bytes, body) {
			return nil, fmt.Errorf("native fragment %s lacks a matching resource receipt", target)
		}
		found = true
		if e := add(asset); e != nil {
			return nil, e
		}
	}
	if !found {
		return nil, fmt.Errorf("native fragment %s missing required selected asset %s", target, resource)
	}
	return result, nil
}
