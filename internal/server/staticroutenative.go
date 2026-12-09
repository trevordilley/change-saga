package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/semanticgraph"
)

const surfaceStaticNative SurfaceKind = "native-reading-index"

type staticNativeArgs struct{ Anchor string }

func (a staticNativeArgs) canonicalSurfaceArgs() ([]byte, error) { return json.Marshal(a) }

// StaticDeckContent is the shared owned native fragment projection seam.
// The fragment adapter supplies raw captured inputs; view construction happens
// only after lookup, using its normal native projection. It must not reopen a
// selected/original root or retain rendered body bytes as capture inputs.
type StaticDeckContent interface {
	SurfaceInputs
	nativeDeckView(context.Context, *saga.Saga) (*sectionView, error)
	nativeDeckReads(context.Context) ([]SurfaceRequest, error)
}

const StaticDeckFullResponseAdapter = "native-deck-full-200-without-live-conditional-validator-v1"

type StaticResponsePolicy struct {
	Adapter      string `json:"adapter"`
	Status       int    `json:"status"`
	CacheControl string `json:"cache_control"`
	Validator    string `json:"validator"`
}
type StaticResponseAdaptation struct {
	Selector string               `json:"selector"`
	Policy   StaticResponsePolicy `json:"policy"`
}

func staticDeckDeliveryPolicy() StaticResponsePolicy {
	return StaticResponsePolicy{Adapter: StaticDeckFullResponseAdapter, Status: 200, CacheControl: fragmentcache.CacheNoCache, Validator: "full-200-without-live-etag-or-conditional-304"}
}

type staticNativeInputs struct {
	DeckDelivery StaticResponsePolicy

	DeckContent StaticDeckContent `json:"-"`
	DeckDigests map[string]map[string]string
	Comparing   bool

	Chapter, Fragment string
	// Decks holds owned authored records and private native section metadata,
	// never rendered HTML or a root to reopen after selected cleanup.
	Decks []byte
}

func (i staticNativeInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	b, e := json.Marshal(i)
	if e != nil {
		return nil, e
	}
	values := []fragmentcache.InputValue{{Name: "native-reading-index-v1", Value: b}}
	if i.DeckContent != nil {
		inputs, e := i.DeckContent.canonicalSurfaceInputs()
		if e != nil {
			return nil, e
		}
		for _, input := range inputs {
			values = append(values, fragmentcache.InputValue{Name: "native-deck/" + input.Name, Value: input.Value})
		}
	}
	return values, nil
}

type staticNativeProducer struct{}

func (staticNativeProducer) DescribeSurface(context.Context, CapturedViewContext, SurfaceRequest) (SurfaceSpec, error) {
	return SurfaceSpec{}, fmt.Errorf("native reading index requires captured inputs")
}
func (staticNativeProducer) RenderSurface(ctx context.Context, s SurfaceSpec) (SurfaceResponse, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	input, ok := s.OwnedInputs.(staticNativeInputs)
	if !ok {
		return SurfaceResponse{}, fmt.Errorf("invalid native reading index")
	}
	var body bytes.Buffer
	media := "text/html; charset=utf-8"
	switch s.LogicalPath {
	case "/api/locate":
		media = "application/json"
		response := map[string]string{}
		if input.Chapter != "" {
			response["chapter"] = domID(input.Chapter)
		}
		if input.Fragment != "" {
			response["fragment"] = domID(input.Fragment)
			response["target"] = input.Fragment
		}
		if err := json.NewEncoder(&body).Encode(response); err != nil {
			return SurfaceResponse{}, err
		}
	case "/decks":
		raw, err := decodeStaticDeckRecords(input.Decks)
		if err != nil {
			return SurfaceResponse{}, err
		}
		if len(raw.Document.DocumentationDecks()) > 0 {
			if input.DeckContent == nil {
				return SurfaceResponse{}, fmt.Errorf("native deck fragments require owned native projector")
			}
			root, err := input.DeckContent.nativeDeckView(ctx, raw.Document)
			if err != nil {
				return SurfaceResponse{}, err
			}
			stories := &storyLinkDecorator{document: raw.Document, records: raw.Records, digests: map[*saga.Deck]map[string]string{}}
			for _, deck := range raw.Document.DocumentationDecks() {
				digests, ok := input.DeckDigests[deck.Target]
				if !ok {
					return SurfaceResponse{}, fmt.Errorf("missing owned native deck content digests %s", deck.Target)
				}
				stories.digests[deck] = digests
			}
			for _, deck := range root.ChildViews {
				for _, slide := range deck.FragmentViews {
					if err := stories.decorate(slide); err != nil {
						return SurfaceResponse{}, err
					}
				}
			}
			labelDeckRoles(root, raw.Document)
			rng := gitdiff.Range{}
			if input.Comparing {
				rng.Against = "HEAD"
			}
			tmpl, err := newPageTemplateFor(rng)
			if err != nil {
				return SurfaceResponse{}, err
			}
			if err = tmpl.ExecuteTemplate(&body, "deck-viewer", root); err != nil {
				return SurfaceResponse{}, err
			}
		}
	default:
		return SurfaceResponse{}, fmt.Errorf("unknown native reading index")
	}
	policy := fragmentcache.CacheNoStore
	if s.LogicalPath == "/decks" {
		if input.DeckDelivery != staticDeckDeliveryPolicy() {
			return SurfaceResponse{}, fmt.Errorf("native deck delivery requires explicit static validator policy")
		}
		policy = input.DeckDelivery.CacheControl
	}
	return SurfaceResponse{Completion: SurfaceCompleted, Status: 200, MediaType: media, Body: body.Bytes(), Headers: []fragmentcache.Header{{Name: fragmentcache.HeaderCacheControl, Value: policy}}}, ctx.Err()
}
func (staticNativeProducer) DiscoverReadDependencies(ctx context.Context, spec SurfaceSpec, _ []byte) ([]SurfaceRequest, error) {
	input, ok := spec.OwnedInputs.(staticNativeInputs)
	if !ok {
		return nil, fmt.Errorf("invalid native reading inputs")
	}
	if input.DeckContent != nil {
		return input.DeckContent.nativeDeckReads(ctx)
	}
	return nil, ctx.Err()
}
func captureStaticNative(ctx context.Context, selected SelectedSnapshot, doc *saga.Saga, deckContent StaticDeckContent) ([]SurfaceSpec, error) {
	if len(doc.DocumentationDecks()) > 0 && deckContent == nil {
		return nil, fmt.Errorf("required /decks reading endpoint lacks owned native fragment projector")
	}
	var out []SurfaceSpec
	index, err := CaptureStaticAnchorIndex(doc)
	if err != nil {
		return nil, err
	}
	for _, anchor := range index.EmittedAnchors {
		outcome := index.Locate(anchor)
		if outcome.Status != 200 {
			return nil, fmt.Errorf("native emitted anchor missing from captured receipt")
		}

		spec, e := NewSurfaceSpec(nativeAnchorRequest(anchor), staticNativeInputs{Chapter: outcome.ChapterTarget, Fragment: outcome.FragmentTarget}, narrativeRenderer(), nil)
		if e != nil {
			return nil, e
		}
		out = append(out, spec)
	}

	records, e := requirements.LoadWithOptions(selected.SagaRoot, doc.Manifest.ID, requirements.LoadOptions{GitSource: &selected.View.SagaGitSource})
	if e != nil {
		return nil, e
	}
	if e = semanticgraph.ProjectSlideCriterionLinks(doc, &records); e != nil {
		return nil, e
	}
	raw, e := captureStaticDeckRecords(doc, records)
	if e != nil {
		return nil, e
	}
	request := SurfaceRequest{Kind: surfaceStaticNative, Representation: RepresentationAsync, LogicalPath: "/decks", CanonicalArgs: staticNativeArgs{}}
	digests := map[string]map[string]string{}
	for _, deck := range doc.DocumentationDecks() {
		captured, err := saga.CurrentDesignContentDigests(&saga.Saga{Section: &saga.Section{}, Decks: []*saga.Deck{deck}})
		if err != nil {
			return nil, err
		}
		digests[deck.Target] = captured
	}
	spec, e := NewSurfaceSpec(request, staticNativeInputs{DeckDelivery: staticDeckDeliveryPolicy(), Decks: raw, DeckContent: deckContent, DeckDigests: digests, Comparing: selected.View.Snapshot.Comparison.Kind == fragmentcache.CommittedComparison}, narrativeRenderer(), productNarrativeReads(doc))
	if e != nil {
		return nil, e
	}
	out = append(out, spec)
	return out, ctx.Err()
}
