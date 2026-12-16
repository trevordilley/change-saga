package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/livingapp"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/store"
)

func TestPlanRemovePreservesStoriesAndOtherPlansAcrossFeatures(t *testing.T) {
	for _, crossFeature := range []bool{false, true} {
		name := "single feature"
		if crossFeature {
			name = "cross feature"
		}
		t.Run(name, func(t *testing.T) {
			fixture := newPlanFixture(t)
			root := fixture.root
			git(t, fixture.repo, "remote", "add", "origin", "https://example.test/acme/app.git")
			run(t, Feature, "set-plan", "--feature", testFeature, "--status", "planned", "--priority", "5", root)
			run(t, Plan, "create", "--id", "keep", "--title", "Keep this Plan", root)
			run(t, Plan, "add-phase", "--plan", "first", "--id", "build", "--title", "Build", root)
			run(t, Plan, "add-phase", "--plan", "first", "--id", "gate", "--title", "Check", "--checkpoint", root)
			run(t, Plan, "expect", "--plan", "first", "--checkpoint", "gate", "--id", "works", "--statement", "The fixture works", root)
			run(t, Task, "add", "--plan", "first", "--id", "work", "--title", "Work", "--phase", "build", "--story", planStoryURN, root)
			essay := filepath.Join(t.TempDir(), "task.md")
			writeFile(t, essay, "Implement the fixture work.")
			run(t, Task, "add", "--plan", "first", "--id", "base", "--title", "Base", "--unblocks", "work", "--essay-source", essay, root)
			run(t, Task, "add", "--plan", "keep", "--id", "work", "--title", "Other work", "--story", planStoryURN, root)
			if crossFeature {
				run(t, Feature, "add", "--id", "other", "--title", "Other feature", root)
				run(t, Story, "add", "--feature", "other", "--id", "other-story", "--title", "Other story", "--statement", "As a user I can do another thing", "--persona", personaURNFor("app"), root)
				run(t, Task, "add", "--plan", "first", "--id", "other", "--title", "Other", "--story", "urn:change-saga:app:story:other-story", root)
			}
			assumptions := filepath.Join(t.TempDir(), "assumptions.json")
			writeFile(t, assumptions, `{"human_input":"Synthetic human fixture response: no assumptions or expectations","initial":[],"outcome":[]}`)
			model := filepath.Join(t.TempDir(), "model.json")
			writeFile(t, model, `{"summary":"No application relationships change in this fixture","changes":[]}`)
			run(t, Plan, "set", "--plan", "first", "--assumptions-source", assumptions, "--data-model-source", model, root)
			task := saga.TaskTarget("app", "first", "work")
			if _, err := ApplySlideTransaction(context.Background(), root, t.TempDir(), fixture.repo, planSlideRequest(task), false); err != nil {
				t.Fatal(err)
			}
			runPrototype(t, "add-html", root, "--feature", testFeature, "--id", "shared", "--title", "Shared prototype", "--source", newPrototypeSource(t, `<button id="try">Try</button>`))
			run(t, Plan, "add-prototype", "--plan", "first", "--prototype", "urn:change-saga:app:prototype:shared", root)
			run(t, Plan, "link-review", "--plan", "first", "--review", "pr-7", "--checkpoint", "gate", root)
			// Review evidence survives, even when its delivery link loses its Task.
			reviewItemID := "node"
			if crossFeature {
				request := planSlideRequest(task)
				request.Plan, request.Review = "", "pr-7"
				request.Slide.ID = "delivery"
				if _, err := ApplySlideTransaction(context.Background(), root, root, fixture.repo, request, false); err != nil {
					t.Fatal(err)
				}
				reviewItemID = "work"
			} else {
				visual := filepath.Join(t.TempDir(), "slide.svg")
				writeFile(t, visual, reviewSlideSVG)
				run(t, AddSlide, "--review", "pr-7", "--intent", "explain", "--layout", "diagram", "--source", visual, root, "delivery")
				run(t, AddItem, "--review", "pr-7", "--slide", "delivery", "--kind", "node", "--element-id", "node", "--description", "Delivers the work", "--record", task, root)
			}
			run(t, Cover, "--target", saga.ReviewItemTarget("app", "pr-7", "delivery", reviewItemID), "--path", "queue.go", "--changed-lines", "--repo", fixture.repo, root)
			assertValid(t, root)
			inputsBefore, err := livingapp.LoadStatusInputs(context.Background(), livingapp.StatusOptions{SagaRoot: root})
			if err != nil {
				t.Fatal(err)
			}
			if got := livingapp.DanglingReferences(inputsBefore); len(got) != 0 {
				t.Fatalf("existing Tasks reported missing: %+v", got)
			}
			before := entityFiles(t, root)
			remove := func(preview bool, selector string) removalOutput {
				t.Helper()
				args := []string{"remove", root, "--plan", selector, "--json"}
				if preview {
					args = append(args, "--dry-run")
				}
				var out bytes.Buffer
				if err := Plan(context.Background(), args, &out); err != nil {
					t.Fatalf("remove: %v\n%s", err, &out)
				}
				var result removalOutput
				if err := json.Unmarshal(out.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				return result
			}
			preview := remove(true, saga.PlanTarget("app", "first"))
			if !reflect.DeepEqual(before, entityFiles(t, root)) {
				t.Fatal("preview wrote authored files")
			}
			if !preview.OK || !preview.DryRun || len(preview.Removed) != 1 || preview.Removed[0] != "___plans/first.plan" || len(preview.Adjust) != 1 || preview.Adjust[0].Missing[0] != task {
				t.Fatalf("preview: %+v", preview)
			}
			removed := remove(false, "first")
			preview.DryRun = false
			if !reflect.DeepEqual(preview, removed) {
				t.Fatalf("preview differs from removal: %+v / %+v", preview, removed)
			}
			expected := map[string]string{}
			for path, content := range before {
				if !strings.HasPrefix(filepath.ToSlash(path), "___plans/first.plan/") {
					expected[path] = content
				}
			}
			if !reflect.DeepEqual(expected, entityFiles(t, root)) {
				t.Fatal("removal changed content outside its Plan")
			}
			if _, err := os.Stat(saga.PlanDir(root, "first")); !os.IsNotExist(err) {
				t.Fatalf("Plan directory remains: %v", err)
			}
			assertValid(t, root)
			loadedPlan(t, root, "keep")
			inputs, err := livingapp.LoadStatusInputs(context.Background(), livingapp.StatusOptions{SagaRoot: root})
			if err != nil {
				t.Fatal(err)
			}
			if got := livingapp.Assemble(inputs).Dangling; !reflect.DeepEqual(got, removed.Adjust) {
				t.Fatalf("health differs from removal: %+v / %+v", got, removed.Adjust)
			}
			for _, feature := range []string{testFeature, "other"} {
				listing := run(t, Plan, "list", "--feature", feature, root)
				if strings.Contains(listing, "First plan") {
					t.Fatalf("deleted Plan still listed: %s", listing)
				}
			}
			// Both current-slide and older flat Reviews get a usable repair route.
			slide := saga.ReviewSlideTarget("app", "pr-7", "delivery")
			if crossFeature {
				if !strings.Contains(removed.Adjust[0].Fix, "apply-slide --print-current "+slide) {
					t.Fatalf("repair guidance does not name the Review slide: %s", removed.Adjust[0].Fix)
				}
				var request SlideTransactionRequest
				if err := json.Unmarshal([]byte(run(t, ApplySlide, "--print-current", slide, root)), &request); err != nil {
					t.Fatal(err)
				}
				request.Items[0].Record = ""
				request.RequestID = "clear-removed-task"
				if _, err := ApplySlideTransaction(context.Background(), root, root, fixture.repo, request, false); err != nil {
					t.Fatal(err)
				}
			} else {
				if !strings.Contains(removed.Adjust[0].Fix, "revise-item --review pr-7 --slide delivery --item node") {
					t.Fatal(removed.Adjust[0].Fix)
				}
				run(t, ReviseItem, "--review", "pr-7", "--slide", "delivery", "--item", "node", "--record", "", root)
			}
			if item := loadReviewSlide(t, root, "delivery").Items[0]; item.Record != "" || len(item.Code) != 1 {
				t.Fatalf("repair changed evidence or retained the removed Task: %+v", item)
			}
			status, err := livingapp.LoadStatus(context.Background(), livingapp.StatusOptions{SagaRoot: root})
			if err != nil || len(status.Dangling) != 0 {
				t.Fatalf("repaired link remains unhealthy: %+v / %v", status.Dangling, err)
			}
		})
	}
}

func TestPlanRemoveRejectsInvalidSelectionsAndDeliveredWithoutWrites(t *testing.T) {
	root := newPlanFixture(t).root
	for _, selector := range []string{"", "absent", "../first", "urn:change-saga:other:plan:first", "urn:change-saga:app:plan:first:task:work"} {
		before := entityFiles(t, root)
		var out bytes.Buffer
		if err := Plan(context.Background(), []string{"remove", "--plan", selector, "--json", root}, &out); err == nil || !json.Valid(out.Bytes()) {
			t.Fatalf("accepted selector or invalid JSON: %q / %v / %s", selector, err, &out)
		}
		if !reflect.DeepEqual(before, entityFiles(t, root)) {
			t.Fatal("rejected selection wrote data")
		}
	}
	plan := loadedPlan(t, root, "first")
	delivered := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	plan.DeliveredAt = &delivered
	if err := store.WriteJSON(filepath.Join(plan.Directory, saga.PlanManifestName), plan.PlanManifest, false); err != nil {
		t.Fatal(err)
	}
	before := entityFiles(t, root)
	for _, dryRun := range []bool{false, true} {
		args := []string{"remove", root, "--plan", "first"}
		if dryRun {
			args = append(args, "--dry-run")
		}
		if message := refused(t, planCommand, args...); !strings.Contains(message, "delivered") {
			t.Fatal(message)
		}
		if !reflect.DeepEqual(before, entityFiles(t, root)) {
			t.Fatal("delivered removal wrote data")
		}
	}
}

func TestPlanRemoveEmptyAndRepeatedRemoval(t *testing.T) {
	root := newPlanFixture(t).root
	if out := run(t, Plan, "remove", "--plan", "first", "--dry-run", root); !strings.Contains(out, "Nothing was written") {
		t.Fatal(out)
	}
	run(t, Plan, "remove", "--plan", "first", root)
	before := entityFiles(t, root)
	if message := refused(t, planCommand, "remove", "--plan", "first", root); !strings.Contains(message, "does not exist") {
		t.Fatal(message)
	}
	if !reflect.DeepEqual(before, entityFiles(t, root)) {
		t.Fatal("repeated removal wrote data")
	}
}

func TestPlanRemoveRefusesStructurallyInvalidSagaWithoutWrites(t *testing.T) {
	root := newPlanFixture(t).root
	writeFile(t, filepath.Join(saga.PlanDir(root, "first"), saga.PlanManifestName), "{}")
	before := entityFiles(t, root)
	for _, dryRun := range []bool{false, true} {
		args := []string{"remove", root, "--plan", "first", "--json"}
		if dryRun {
			args = append(args, "--dry-run")
		}
		var out bytes.Buffer
		err := Plan(context.Background(), args, &out)
		if err == nil || !strings.Contains(out.String(), "structurally invalid") || !json.Valid(out.Bytes()) {
			t.Fatalf("invalid removal: %v / %s", err, &out)
		}
		if !reflect.DeepEqual(before, entityFiles(t, root)) {
			t.Fatal("invalid removal wrote data")
		}
	}
}
