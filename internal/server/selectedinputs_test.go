package server

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/twentyideas/changesaga/internal/prepdiag"
	"github.com/twentyideas/changesaga/internal/requirements"
)

func TestSelectedInputsReuseRealNativeLoadsWithoutProjectionMutation(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	diagnostic := filepath.Join(t.TempDir(), "inputs")
	t.Setenv("CHANGE_SAGA_PREP_DIAGNOSTIC", diagnostic)
	trace := prepdiag.NewFromEnv()
	ctx := prepdiag.With(t.Context(), trace)
	err := readResolvedPublicationSnapshot(ctx, watchObserved(t, a), func(ctx context.Context, s SelectedSnapshot) error {
		if s.inputs == nil {
			t.Fatal("committed input provider missing")
		}
		doc, validation, err := s.loadNarrative(ctx)
		if err != nil || !validation.Valid {
			t.Fatal(err, validation)
		}
		same, _, err := s.loadNarrative(ctx)
		if err != nil || same != doc {
			t.Fatal("narrative reloaded", err)
		}
		records, err := s.loadRecords(ctx, doc.Manifest.ID)
		if err != nil {
			return err
		}
		records.Relations = append(records.Relations, requirements.Relation{ID: "caller-only"})
		again, err := s.loadRecords(ctx, doc.Manifest.ID)
		if err != nil {
			return err
		}
		for _, r := range again.Relations {
			if r.ID == "caller-only" {
				t.Fatal("caller changed shared relation projection")
			}
		}
		for range 2 {
			if _, err = s.loadQuality(ctx); err != nil {
				return err
			}
			if _, err = s.loadInventory(ctx, doc.Manifest.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	trace.Write("complete")
	// readResolvedPublicationSnapshot also used the provider while resolving ranges.
	data, err := os.ReadFile(diagnostic + ".complete.json")
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		Counts map[string]int `json:"counts"`
	}
	if err = json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"narrative", "records", "quality", "inventory"} {
		if report.Counts["input_load_"+name] != 1 {
			t.Fatal("input was not acquired exactly once", name, report.Counts)
		}
	}
}

func TestResolvedPublicationSnapshotMatchesTwoSnapshotSelection(t *testing.T) {
	f := newServerReviewFixture(t)
	documentTheFixture(t, f)
	a := &app{root: f.root, sourceDir: f.repo}
	selection := watchObserved(t, a)
	resolved, err := resolveSelectedNativeSelection(t.Context(), selection)
	if err != nil {
		t.Fatal(err)
	}
	var expected CapturedViewContext
	var expectedFacts string
	err = ReadPublicationSnapshot(t.Context(), resolved, func(ctx context.Context, s SelectedSnapshot) error {
		expected = s.View
		facts, e := captureSelectedNativeFacts(ctx, s)
		if e != nil {
			return e
		}
		expectedFacts, e = selectedNativeFactsReceipt(s, facts)
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	err = readResolvedPublicationSnapshot(t.Context(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		if !reflect.DeepEqual(expected.Snapshot, s.View.Snapshot) || !reflect.DeepEqual(expected.ReviewRanges, s.View.ReviewRanges) {
			t.Fatalf("selection identity changed: old=%+v new=%+v", expected, s.View)
		}
		facts, e := captureSelectedNativeFacts(ctx, s)
		if e != nil {
			return e
		}
		actual, e := selectedNativeFactsReceipt(s, facts)
		if e == nil && actual != expectedFacts {
			t.Fatal("native facts changed", expectedFacts, actual)
		}
		if e != nil {
			return e
		}
		independent := s
		independent.inputs = nil
		for _, args := range []ProductPageArgs{{Kind: DirectoryFeature, ID: serverFeature}, {Kind: DirectoryStory, ID: "place-an-order"}, {Kind: DirectoryCriterion, ID: "place-an-order", CriterionID: "queued"}} {
			request := ProductPageRequest(args)
			baseline, err := CaptureSelectedProductPage(ctx, independent, request, facts.RelatedReviews)
			if err != nil {
				return err
			}
			reused, err := CaptureSelectedProductPage(ctx, s, request, facts.RelatedReviews)
			if err != nil {
				return err
			}
			want, err := baseline.canonicalSurfaceInputs()
			if err != nil {
				return err
			}
			got, err := reused.canonicalSurfaceInputs()
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(want, got) {
				t.Fatalf("shared native product inputs changed %s", request.LogicalPath)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
