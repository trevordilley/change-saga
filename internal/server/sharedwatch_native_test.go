package server

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/planstore"
	"github.com/twentyideas/changesaga/internal/saga"
)

// This reproduces the immutable-entry collision: the selected commits remain
// fixed while the native Plan owner consumes a newly detected review landing.
func TestSharedWatchNativeLandingContext(t *testing.T) {
	t.Setenv(fragmentcache.DirEnv, t.TempDir())
	f := newServerReviewFixture(t)
	fragment := filepath.Join(serverFeatureDir(f.root), "landing-prose.fragment")
	writeServerFile(t, filepath.Join(fragment, "fragment.json"), `{"version":2,"id":"landing-prose","title":"Prose","media_type":"text/markdown","entrypoint":"content.md"}`)
	writeServerFile(t, filepath.Join(fragment, "content.md"), "Unchanged native prose.\n")
	addServerPlan(t, f.root, "first")
	addServerTask(t, f.root, "first", "work", "urn:change-saga:app:story:missing")
	if err := planstore.LinkReview(f.root, "first", "pr-7"); err != nil {
		t.Fatal(err)
	}
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Selected Plan")
	selection := SnapshotSelection{SagaRoot: f.root, SagaRevision: "HEAD", Repository: fragmentcache.Namespace{Kind: fragmentcache.LocalNamespace, ID: "landing-test"}}
	selection, err := staticExportSelection(t.Context(), selection)
	if err != nil {
		t.Fatal(err)
	}
	var keys []fragmentcache.ContextKey
	var inputs []fragmentcache.InputKey
	var proseInputs []fragmentcache.InputKey
	for pass := 0; pass < 3; pass++ {
		err := ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
			facts, err := captureStaticExportNativeFacts(ctx, selected)
			if err != nil {
				return err
			}
			if err := bindSelectedNativeFacts(&selected, &facts); err != nil {
				return err
			}
			plans, err := CaptureSelectedPlans(ctx, selected, facts.PlanComparisons...)
			if err != nil {
				return err
			}
			producer := staticCorePageProducer{plans.PageProducer(PageShellData{SagaID: "app"})}
			spec, err := producer.DescribeSurface(ctx, selected.View, PlanPageRequest(PlanPageArgs{Plan: "first", Section: "tasks"}))
			if err != nil {
				return err
			}
			prose := NarrativeSurfaceProducer{Document: mustSelectedDocument(t, selected.SagaRoot)}
			proseSpec, err := prose.DescribeSurface(ctx, selected.View, NarrativeSurfaceRequest(saga.FragmentTarget("app", "landing-prose")))
			if err != nil {
				return err
			}
			proseInputs = append(proseInputs, proseSpec.InputFingerprint)
			key, err := selected.View.Snapshot.Key()
			keys = append(keys, key)
			inputs = append(inputs, spec.InputFingerprint)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if pass == 0 {
			base := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "main"))
			head := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
			landed := strings.TrimSpace(serverGit(t, f.repo, "commit-tree", head+"^{tree}", "-p", base, "-p", f.head, "-m", "Merge pull request #7"))
			serverGit(t, f.repo, "update-ref", "refs/heads/main", landed)
		} else if pass == 1 {
			serverGit(t, f.repo, "update-ref", "refs/heads/unconsumed", selection.SagaRevision)
		}
	}
	if inputs[0] == inputs[1] {
		t.Fatal("native Plan did not consume changed landing facts")
	}
	if keys[0] == keys[1] {
		t.Fatal("different native inputs collide at one immutable context/surface entry")
	}
	if keys[1] != keys[2] || inputs[1] != inputs[2] {
		t.Fatal("unconsumed ref invented a new native facts context")
	}
	if proseInputs[0] != proseInputs[1] || proseInputs[1] != proseInputs[2] {
		t.Fatal("native context refinement changed unchanged prose inputs")
	}
}

func TestSharedWatchNativeCatalogRejectsConflictingAssetBeforeYield(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	selection, err := resolveSelectedNativeSelection(t.Context(), watchObserved(t, a))
	if err != nil {
		t.Fatal(err)
	}
	var badUnits, siblings int
	err = ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		facts, err := captureSelectedNativeFacts(ctx, selected)
		if err != nil {
			return err
		}
		return withSelectedNativeCatalog(ctx, selected, facts, func(ctx context.Context, producer SurfaceProducer, catalog ReadSurfaceCatalog) error {
			native := producer.(*selectedNativeCatalog)
			request := assetRequest(SurfaceAsset, "/app.js", AssetArgs{Package: "native-shell", File: "app.js"})
			if err := native.acquireRequest(ctx, request); err != nil {
				return err
			}
			if len(native.assets.Assets) == 0 {
				return fmt.Errorf("native asset fixture is empty")
			}
			duplicate := native.assets.Assets[0]
			badKey, err := duplicate.Request.canonical()
			if err != nil {
				return err
			}
			duplicate.Inputs.Bytes = append(append([]byte{}, duplicate.Inputs.Bytes...), []byte("conflicting native expectation")...)
			native.assets.Assets = append(native.assets.Assets, duplicate)
			return catalog.EnumerateReadSurfaces(ctx, selected.View, func(s CatalogSurface) error {
				key, err := s.Request.canonical()
				if err != nil {
					return err
				}
				if string(key) == string(badKey) {
					badUnits++
				} else {
					siblings++
				}
				return nil
			})
		})
	})
	if err == nil || !strings.Contains(err.Error(), "incompatible expected inputs") || badUnits != 0 || siblings == 0 {
		t.Fatal("first-match asset hid conflicting native expectation", err, badUnits, siblings)
	}
}

func TestSharedWatchUnconsumedRefSkipsSameNativeContext(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	publications := 0
	a.sharedWatch = &sharedWatchHooks{publish: func(context.Context, fragmentcache.SnapshotContext, fragmentcache.Descriptor, []byte) error {
		publications++
		return nil
	}}
	var previous fragmentcache.ContextKey
	if err := a.prepareSharedSelectionOnce(t.Context(), watchObserved(t, a), &previous); err != nil {
		t.Fatal(err)
	}
	before := publications
	serverGit(t, a.sourceDir, "update-ref", "refs/heads/unconsumed", strings.TrimSpace(serverGit(t, a.sourceDir, "rev-parse", "HEAD")))
	if err := a.prepareSharedSelectionOnce(t.Context(), watchObserved(t, a), &previous); err != nil {
		t.Fatal(err)
	}
	if before == 0 || publications != before {
		t.Fatal("unconsumed ref reran unchanged selected units", before, publications)
	}
}
