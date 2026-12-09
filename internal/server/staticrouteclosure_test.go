package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/saga"
)

type staticRecordingStore struct {
	surfaceStore
	attempts int
	failAt   int
	before   func() error
}

func (s *staticRecordingStore) PublishContext(ctx context.Context, key fragmentcache.ContextKey, d fragmentcache.Descriptor, body []byte) error {
	s.attempts++
	if s.before != nil {
		if err := s.before(); err != nil {
			return err
		}
	}
	if s.failAt == s.attempts {
		return errors.New("native publication unavailable")
	}
	return s.surfaceStore.PublishContext(ctx, key, d, body)
}

func TestStaticRouteVerifiesCompleteClosureBeforeNativePublication(t *testing.T) {
	p, spec, _, _ := surfaceFixture(t)
	registry := NewStaticRouteRegistry()
	spec.Dependencies = []SurfaceRequest{NarrativeSurfaceRequest(saga.FragmentTarget("capture", "not-captured"))}
	if err := registry.Register(spec, p.Producer); err != nil {
		t.Fatal(err)
	}
	store := &staticRecordingStore{surfaceStore: p.Store}
	manifest, err := registry.Prepare(context.Background(), CapturedViewContext{Snapshot: surfaceContext("closure-first")}, SurfacePreparer{Store: store})
	if err == nil || manifest.Version != 0 || store.attempts != 0 {
		t.Fatal("unclosed graph published or advertised", err, store.attempts)
	}
	if _, ok := store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer); ok {
		t.Fatal("unclosed expected object was persisted")
	}
	registry = NewStaticRouteRegistry()
	spec.Dependencies = nil
	if err = registry.Register(spec, p.Producer); err != nil {
		t.Fatal(err)
	}
	manifest, err = registry.Prepare(context.Background(), CapturedViewContext{Snapshot: surfaceContext("closure-first")}, SurfacePreparer{Store: store, ValidateContext: func(context.Context) error { return errors.New("original selected context changed") }})
	if err == nil || manifest.Version != 0 || store.attempts != 0 {
		t.Fatal("context failure acquired native publication", err)
	}
}
func TestStaticRoutePartialNativePublicationNeverAdvertisesManifest(t *testing.T) {
	sources := planSurfaceFixture(t)
	units, err := describePlanTaskEssays(context.Background(), sources.Document.Plans[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(units) < 2 {
		t.Fatal("native Task essay fixture must contain multiple units")
	}
	registry := NewStaticRouteRegistry()
	renders := 0
	for _, unit := range units[:2] {
		if err = registry.Register(unit.Spec, staticCountingProducer{unit.Producer, &renders}); err != nil {
			t.Fatal(err)
		}
	}
	native, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: sources.Document.Root})
	if err != nil {
		t.Fatal(err)
	}
	validations := 0
	store := &staticRecordingStore{surfaceStore: native, failAt: 2, before: func() error {
		if renders != 2 || validations < 2 {
			return errors.New("publication preceded full closure/context validation")
		}
		return nil
	}}
	snapshot := surfaceContext("publication-failure")
	snapshot.SagaID = sources.Document.Manifest.ID
	manifest, err := registry.Prepare(context.Background(), CapturedViewContext{Snapshot: snapshot}, SurfacePreparer{Store: store, ValidateContext: func(context.Context) error { validations++; return nil }})
	if err == nil || manifest.Version != 0 || store.attempts != 2 {
		t.Fatal("partially failed native entry set advertised", err, store.attempts)
	}
}

type staticWrongRequestProducer struct {
	SurfaceProducer
	spec SurfaceSpec
}

func (p staticWrongRequestProducer) DescribeSurface(context.Context, CapturedViewContext, SurfaceRequest) (SurfaceSpec, error) {
	return p.spec, nil
}
func TestStaticRouteNativeFamilyWhitelistAndSpecIdentity(t *testing.T) {
	p, spec, _, _ := surfaceFixture(t)
	for _, family := range []StaticNativeFamily{{Producer: p.Producer}, {Producer: p.Producer, Kinds: []SurfaceKind{"unreviewed-completed-bytes"}}, {Producer: p.Producer, Kinds: []SurfaceKind{SurfaceNarrative, SurfaceNarrative}}} {
		if err := family.Validate(); err == nil {
			t.Fatal("generic/unreviewed family admitted")
		}
	}
	request := NarrativeSurfaceRequest(saga.FragmentTarget("capture", "different"))
	if _, err := describeStaticNative(context.Background(), CapturedViewContext{}, staticWrongRequestProducer{p.Producer, spec}, request); err == nil {
		t.Fatal("producer described another request")
	}
	aliased := spec
	aliased.Surface.Target = "unrelated-native-resource"
	if err := NewStaticRouteRegistry().Register(aliased, p.Producer); err == nil {
		t.Fatal("native surface identity differs from selected request")
	}
	wrong, err := NewSurfaceSpec(spec.SurfaceRequest, planTaskEssayInputs{Body: "Raw owned prose", Namespace: "heading"}, spec.Renderer, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = NewStaticRouteRegistry().Register(wrong, p.Producer); err == nil {
		t.Fatal("wrong owning schema blessed as native narrative")
	}
}

func TestStaticRouteCompositeColdMissAfterSelectedAndOriginalCleanup(t *testing.T) {
	root, repo := technicalFixture(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/a.git")
	technicalPreparedEssay(t, root)
	commitServerDocumentation(t, root)
	base := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	writeServerFile(t, filepath.Join(repo, "proof.go"), "package proof\nfunc Value() int { return 17 }\n")
	serverGit(t, repo, "add", "proof.go")
	serverGit(t, repo, "commit", "-qm", "captured source rows")
	head := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	selection := technicalPreparedSelection(root)
	selection.Comparison = &SelectedRange{ID: "opening", Base: base, Head: head, Exact: true}
	registry := NewStaticRouteRegistry()
	var saved CapturedViewContext
	var borrowed []string
	renders := 0
	err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		saved = selected.View
		borrowed = []string{selected.SagaRoot, selected.SourceRoot}
		document, v, err := saga.LoadNarrative(selected.SagaRoot)
		if err != nil || !v.Valid {
			return fmt.Errorf("selected document: %v %v", err, v)
		}
		tmpl, err := newPageTemplateFor(gitdiff.Range{Against: base, Head: head})
		if err != nil {
			return err
		}
		coverage := NewSelectedCoverageSurfaceProducer(selected, document, tmpl)
		history := NewSelectedHistorySurfaceProducer(selected, document, tmpl, coverage)
		narrative := NarrativeSurfaceProducer{Document: document, Template: tmpl}
		comparison := ComparisonSurfaceProducer{Document: document, Template: tmpl, SourceRoot: selected.SourceRoot, Range: gitdiff.Range{Against: base, Head: head}}
		owners := map[SurfaceKind]SurfaceProducer{SurfaceNarrative: narrative, SurfaceComparison: comparison, SurfaceCoverage: coverage, SurfaceHistory: history}
		var prose SurfaceRequest
		productWalkSections(document, func(section *saga.Section) {
			for _, fragment := range section.Fragments {
				if prose.Kind == "" && saga.IsOrdinaryNarrativeFragment(fragment) {
					prose = NarrativeSurfaceRequest(fragment.Target)
				}
			}
		})
		if prose.Kind == "" {
			return errors.New("real native prose selection missing")
		}
		queue := []SurfaceRequest{prose, ComparisonSurfaceRequest("/api/code", ComparisonArgs{Limit: 1}), CoverageTotalsSurfaceRequest(), LayersSurfaceRequest(), ChangeSurfaceRequest()}
		capture := staticCapture{registry: registry, selected: selected}
		for i := 0; i < len(queue); i++ {
			request := queue[i]
			key, err := request.canonical()
			if err != nil {
				return err
			}
			if _, ok := registry.specs[string(key)]; ok {
				continue
			}
			owner := owners[request.Kind]
			if owner == nil {
				return fmt.Errorf("missing actual native owner %s", request.Kind)
			}
			spec, err := describeStaticNative(ctx, selected.View, owner, request)
			if err != nil {
				return err
			}
			if request.LogicalPath == "/api/change" && capture.nativeAbsence(spec) {
				return errors.New("selected comparison change became absence")
			}
			if err = registry.Register(spec, staticCountingProducer{owner, &renders}); err != nil {
				return err
			}
			if err = capture.registerVisuals(ctx, spec); err != nil {
				return err
			}
			reads, err := owner.DiscoverReadDependencies(ctx, spec, nil)
			if err != nil {
				return err
			}
			queue = append(queue, spec.Dependencies...)
			queue = append(queue, reads...)
		}
		if renders != 0 {
			return errors.New("native template projection occurred before lookup")
		}
		return selected.ValidateSourceInputs(ctx)
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range borrowed {
		if _, err = os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("selected callback root survived", path, err)
		}
	}
	store, err := fragmentcache.Open(t.TempDir(), saved.Owner)
	if err != nil {
		t.Fatal(err)
	}
	offline := repo + "-offline"
	if err = os.Rename(repo, offline); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(offline, repo)
	manifest, err := registry.Prepare(context.Background(), saved, SurfacePreparer{Store: store})
	if err != nil {
		t.Fatal(err)
	}
	if renders == 0 || len(manifest.Objects) < 5 {
		t.Fatal("real native composite cold miss not exercised", renders, len(manifest.Objects))
	}
	change := false
	for _, object := range manifest.Objects {
		if registry.specs[object.Selector].spec.LogicalPath == "/api/change" {
			change = object.Descriptor.Status == 0 || object.Descriptor.Status == 200
		}
	}
	if !change || len(manifest.NativeAbsences) != 0 {
		t.Fatal("comparison-selected change lacks its normal descriptor")
	}
	sourceRows := false
	for _, entry := range registry.specs {
		if entry.spec.LogicalPath == "/api/file-diff" {
			body := mustStaticLookup(t, SurfacePreparer{Store: store}, entry.spec)
			sourceRows = bytes.Contains(body, []byte("Value")) && bytes.Contains(body, []byte("17"))
		}
	}
	if !sourceRows {
		t.Fatal("owned comparison source rows lost after cleanup")
	}
	cold := renders
	if _, err = registry.Prepare(context.Background(), saved, SurfacePreparer{Store: store}); err != nil {
		t.Fatal(err)
	}
	if renders != cold {
		t.Fatal("native projections executed on normal-store hits")
	}
}

type staticAdditionalReads struct {
	SurfaceProducer
	reads []SurfaceRequest
	calls *int
}

func (p staticAdditionalReads) DiscoverReadDependencies(ctx context.Context, spec SurfaceSpec, body []byte) ([]SurfaceRequest, error) {
	*p.calls++
	reads, err := p.SurfaceProducer.DiscoverReadDependencies(ctx, spec, body)
	return append(reads, p.reads...), err
}

func TestStaticRouteRechecksEveryEquivalentProviderDuringClosure(t *testing.T) {
	sources := planSurfaceFixture(t)
	units, err := describePlanTaskEssays(context.Background(), sources.Document.Plans[0])
	if err != nil || len(units) < 3 {
		t.Fatal("native essay fixture", err)
	}
	registry := NewStaticRouteRegistry()
	document, _, _ := narrativeInputFixture(t)
	nativeSpecs, err := captureStaticNative(context.Background(), SelectedSnapshot{SagaRoot: document.Root}, document, nil)
	if err != nil {
		t.Fatal(err)
	}
	var deckSpec SurfaceSpec
	for _, spec := range nativeSpecs {
		if spec.LogicalPath == "/decks" {
			deckSpec = spec
		}
	}
	if err = registry.Register(deckSpec, staticNativeProducer{}); err != nil {
		t.Fatal(err)
	}
	narrative := NarrativeSurfaceProducer{Document: document, Template: serverTemplate(t)}
	for _, dependency := range deckSpec.Dependencies {
		spec, err := narrative.DescribeSurface(context.Background(), CapturedViewContext{}, dependency)
		if err != nil {
			t.Fatal(err)
		}
		if err = registry.Register(spec, narrative); err != nil {
			t.Fatal(err)
		}
	}
	first, late := units[0].Spec, units[0].Spec
	first.Dependencies = []SurfaceRequest{units[1].Spec.SurfaceRequest}
	late.Dependencies = []SurfaceRequest{first.SurfaceRequest}
	initialCalls, laterCalls := 0, 0
	if err = registry.Register(first, staticAdditionalReads{units[0].Producer, nil, &initialCalls}); err != nil {
		t.Fatal(err)
	}
	registry.captureMissing = func(request SurfaceRequest) error {
		key, err := request.canonical()
		if err != nil {
			return err
		}
		for _, unit := range units[1:3] {
			if unit.Spec.canonicalRequest != string(key) {
				continue
			}
			if err = registry.Register(unit.Spec, unit.Producer); err != nil {
				return err
			}
			if unit.Spec.canonicalRequest == units[1].Spec.canonicalRequest {
				if err = registry.Register(deckSpec, staticNativeProducer{}); err != nil {
					return err
				}
				return registry.Register(late, staticAdditionalReads{units[0].Producer, []SurfaceRequest{units[2].Spec.SurfaceRequest}, &laterCalls})
			}
			return nil
		}
		return fmt.Errorf("unexpected native essay dependency %s", key)
	}
	store, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: sources.Document.Root})
	if err != nil {
		t.Fatal(err)
	}
	view := CapturedViewContext{Snapshot: surfaceContext("overlapping-native-owners")}
	manifest, err := registry.Prepare(context.Background(), view, SurfacePreparer{Store: store})
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Objects) != 4+len(deckSpec.Dependencies) || len(manifest.Adaptations) != 1 || initialCalls < 2 || laterCalls == 0 {
		t.Fatal("late equivalent provider was not rechecked", len(manifest.Objects), initialCalls, laterCalls)
	}
	for _, object := range manifest.Objects {
		if object.Selector == first.canonicalRequest && len(object.Dependencies) != 3 {
			t.Fatal("equivalent declared/discovered reads lost", object.Dependencies)
		}
	}
	beforeInitial, beforeLater := initialCalls, laterCalls
	if _, err = registry.Prepare(context.Background(), view, SurfacePreparer{Store: store}); err != nil {
		t.Fatal(err)
	}
	if initialCalls != beforeInitial+1 || laterCalls != beforeLater+1 {
		t.Fatal("normal-store hit omitted a provider read contract")
	}
}
