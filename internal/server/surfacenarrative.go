package server

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"strings"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

type NarrativeArgs struct {
	Target string `json:"target"`
}

func (a NarrativeArgs) canonicalSurfaceArgs() ([]byte, error) {
	if !strings.HasPrefix(a.Target, "urn:change-saga:") || strings.TrimSpace(a.Target) != a.Target || strings.ContainsAny(a.Target, "\r\n\x00") {
		return nil, fmt.Errorf("narrative requires an exact Saga target")
	}
	return json.Marshal(a)
}

type NarrativeSurfaceInputs struct{ Fragment saga.NarrativeFragmentInputs }

func (i NarrativeSurfaceInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	encoded, err := json.Marshal(i.Fragment)
	return []fragmentcache.InputValue{{Name: "narrative-fragment", Value: encoded}}, err
}

func NarrativeSurfaceRequest(target string) SurfaceRequest {
	return SurfaceRequest{Kind: SurfaceNarrative, Representation: RepresentationCore, LogicalPath: "/api/fragment", CanonicalArgs: NarrativeArgs{Target: target}}
}

// NarrativeSurfaceProducer adapts the existing native fragment capture and
// template. Its subset intentionally exposes only the existing read-only body;
// later shell/family peers own full-page and HX composition.
type NarrativeSurfaceProducer struct {
	Document *saga.Saga
	Template *template.Template
	capture  narrativeCaptureFunc
	render   func(*template.Template, saga.NarrativeFragmentInputs) ([]byte, string, error)
}

var _ SurfaceProducer = NarrativeSurfaceProducer{}
var _ ReadSurfaceCatalog = NarrativeSurfaceProducer{}

func (p NarrativeSurfaceProducer) DescribeSurface(ctx context.Context, _ CapturedViewContext, request SurfaceRequest) (SurfaceSpec, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceSpec{}, err
	}
	args, ok := request.CanonicalArgs.(NarrativeArgs)
	if !ok || request.Kind != SurfaceNarrative || request.Representation != RepresentationCore || request.LogicalPath != "/api/fragment" {
		return SurfaceSpec{}, fmt.Errorf("unsupported narrative semantic selection")
	}
	canonical, err := request.canonical()
	if err != nil {
		return SurfaceSpec{}, err
	}
	surface := fragmentcache.Surface{Target: args.Target, Representation: "narrative-html", Version: 1}
	capture := p.capture
	if capture == nil {
		capture = saga.CaptureNarrativeFragment
	}
	captured, err := captureNarrativeInputsWith(p.Document, args.Target, surface, narrativeRenderer(), func(root, id string, fragment *saga.Fragment) (saga.NarrativeFragmentInputs, saga.Validation, error) {
		if err := ctx.Err(); err != nil {
			return saga.NarrativeFragmentInputs{}, saga.Validation{}, err
		}
		return capture(root, id, fragment)
	})
	if err != nil {
		return SurfaceSpec{}, err
	}
	if err := ctx.Err(); err != nil {
		return SurfaceSpec{}, err
	}
	return SurfaceSpec{SurfaceRequest: request, OwnedInputs: NarrativeSurfaceInputs{Fragment: captured.Inputs}, Dependencies: []SurfaceRequest{}, InputFingerprint: captured.Key, Surface: surface, Renderer: narrativeRenderer(), canonicalRequest: string(canonical)}, nil
}

func (p NarrativeSurfaceProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	inputs, ok := spec.OwnedInputs.(NarrativeSurfaceInputs)
	if !ok || spec.Kind != SurfaceNarrative || spec.Representation != RepresentationCore {
		return SurfaceResponse{}, fmt.Errorf("invalid narrative surface inputs")
	}
	render := p.render
	if render == nil {
		render = renderNarrativeFragment
	}
	body, contentType, err := render(p.Template, inputs.Fragment)
	return SurfaceResponse{Completion: SurfaceCompleted, Body: body, MediaType: contentType, Status: 200}, err
}

func (p NarrativeSurfaceProducer) DiscoverReadDependencies(ctx context.Context, _ SurfaceSpec, _ []byte) ([]SurfaceRequest, error) {
	return []SurfaceRequest{}, ctx.Err()
}

func (p NarrativeSurfaceProducer) EnumerateReadSurfaces(ctx context.Context, _ CapturedViewContext, yield func(CatalogSurface) error) error {
	if p.Document == nil || p.Document.Section == nil {
		return fmt.Errorf("narrative catalog requires a validated document")
	}
	var walk func(*saga.Section) error
	walk = func(section *saga.Section) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		for _, fragment := range section.Fragments {
			if err := ctx.Err(); err != nil {
				return err
			}
			if saga.IsOrdinaryNarrativeFragment(fragment) {
				if err := yield(CatalogSurface{Request: NarrativeSurfaceRequest(fragment.Target), Use: ReadSurfaceUtility}); err != nil {
					return err
				}
			}
		}
		for _, child := range section.Children {
			if err := walk(child); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(p.Document.Section)
}
