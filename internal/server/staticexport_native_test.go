package server

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/planstore"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestStaticExportRelatedFactsIgnoreDirtyOriginalSourceAndIndex(t *testing.T) {
	f := newServerReviewFixture(t)
	documentTheFixture(t, f)
	commit := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	selection := SnapshotSelection{SagaRoot: f.root, SagaRevision: commit, SourceRevision: f.head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}}
	selection, err := staticExportSelection(t.Context(), selection)
	if err != nil {
		t.Fatal(err)
	}
	var previous map[string][]relatedReviewView
	for capture := range 2 {
		if capture == 1 {
			writeServerFile(t, filepath.Join(f.repo, "queue.go"), "package future\n\nfunc NewGeometry(){}\n")
			serverGit(t, f.repo, "add", "queue.go")
			serverGit(t, f.repo, "commit", "-qm", "Advance original beyond selected source")
			writeServerFile(t, filepath.Join(f.repo, ".gitattributes"), "*.go binary\n")
			serverGit(t, f.repo, "add", ".gitattributes")
			writeServerFile(t, filepath.Join(f.repo, "queue.go"), "DIRTY ORIGINAL SOURCE\n")
		}
		before := serverGit(t, f.repo, "status", "--porcelain")
		err := ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
			facts, err := captureStaticExportNativeFacts(ctx, selected)
			if err != nil {
				return err
			}
			if facts.RelatedReviews.incomplete || facts.RelatedReviews.Reviews != 1 {
				t.Fatal("incomplete selected native intersections")
			}
			if capture == 0 {
				previous = facts.RelatedReviews.byRecord
			} else if !reflect.DeepEqual(previous, facts.RelatedReviews.byRecord) {
				t.Fatal("dirty original/source index changed selected review footnotes", previous, facts.RelatedReviews.byRecord)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if after := serverGit(t, f.repo, "status", "--porcelain"); before != after {
			t.Fatal("export capture changed original source/index")
		}
	}
}

func TestStaticExportNativeReviewPlanFacts(t *testing.T) {
	f := newServerReviewFixture(t)
	documentTheFixture(t, f)
	addServerPlan(t, f.root, "native")
	for _, phase := range []saga.PlanPhase{{ID: "build", Title: "Build"}, {ID: "review", Title: "Native checkpoint", Checkpoint: &saga.PlanCheckpoint{}}} {
		if err := planstore.AddPhase(f.root, "native", phase, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := planstore.AddTask(f.root, "native", saga.TaskManifest{ID: "first", Title: "Native task", Phase: "build", Story: "urn:change-saga:app:story:place-an-order"}, nil, ""); err != nil {
		t.Fatal(err)
	}
	if err := planstore.LinkCheckpointReview(f.root, "native", "pr-7", "review"); err != nil {
		t.Fatal(err)
	}
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Selected native Plan checkpoint")
	commit := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	selection := SnapshotSelection{SagaRoot: f.root, SagaRevision: commit, SourceRevision: f.head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}, Comparison: &SelectedRange{Base: "main"}}
	t.Setenv(fragmentcache.DirEnv, t.TempDir())
	resolved, err := staticExportSelection(t.Context(), selection)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Comparison.Head != f.head || len(resolved.ReviewRanges) != 1 || resolved.ReviewRanges[0].Head != commit {
		t.Fatal("opening and saved review ranges were conflated", resolved)
	}
	err = ReadSelectedSnapshot(t.Context(), resolved, func(ctx context.Context, selected SelectedSnapshot) error {
		facts, err := captureStaticExportNativeFacts(ctx, selected)
		if err != nil {
			return err
		}
		document := mustReviewDocument(t, selected.SagaRoot)
		if err = facts.Landing.validate(selected, document); err != nil {
			return err
		}
		if facts.RelatedReviews == nil || facts.RelatedReviews.incomplete || facts.RelatedReviews.Reviews != 1 {
			t.Fatal("native intersection was skipped/incomplete", facts.RelatedReviews)
		}
		if len(facts.RelatedReviews.For("urn:change-saga:app:story:place-an-order")) != 1 || len(facts.RelatedReviews.For("urn:change-saga:app:story:name-the-package")) != 0 {
			t.Fatal("selected native code intersections lost")
		}
		checkpoint := facts.Checkpoints["pr-7"]
		if checkpoint == nil || checkpoint.Checkpoint != "review" || checkpoint.PlanHref != "/plans/native" {
			t.Fatal("native checkpoint missing", checkpoint)
		}
		if len(facts.PlanComparisons) != 1 || facts.PlanComparisons[0].PlanID != "native" || len(facts.PlanComparisons[0].Reviews) != 1 {
			t.Fatal("native Plan comparison missing", facts.PlanComparisons)
		}
		if facts.Newness == nil || !facts.Newness.Known {
			t.Fatal("selected historical newness used extracted Saga locator", facts.Newness)
		}
		_, err = CaptureStaticRoutes(ctx, selected, facts)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
