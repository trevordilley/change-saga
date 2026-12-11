package server

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/planstore"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// A second real selected callback has a different extracted tree and closed old
// resolvers. Native facts and shell inputs must stay byte-equivalent without
// retaining or reading the expired checkout. Mutating one returned input must
// not affect another independently decoded acquisition.
func TestNativeAcquisitionReusesDetachedMetadataAndNativeShellBytes(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	selection, err := resolveSelectedNativeSelection(t.Context(), watchObserved(t, a))
	if err != nil {
		t.Fatal(err)
	}
	checkNativeAcquisitionReuse(t, selection)
}

func TestNativeAcquisitionReviewMetadataMatchesNativeInputs(t *testing.T) {
	f := newServerReviewFixture(t)
	documentTheFixture(t, f)
	addServerPlan(t, f.root, "memo")
	for _, phase := range []saga.PlanPhase{{ID: "build", Title: "Build"}, {ID: "review", Title: "Review", Checkpoint: &saga.PlanCheckpoint{}}} {
		if err := planstore.AddPhase(f.root, "memo", phase, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := planstore.AddTask(f.root, "memo", saga.TaskManifest{ID: "task", Title: "Task", Phase: "build", Story: "urn:change-saga:app:story:place-an-order"}, nil, ""); err != nil {
		t.Fatal(err)
	}
	if err := planstore.LinkCheckpointReview(f.root, "memo", "pr-7", "review"); err != nil {
		t.Fatal(err)
	}
	if _, err := requirements.AddStory(f.root, "app", requirements.AddStoryInput{Feature: serverFeature, ID: "current-record", Title: "Current record story", Statement: "Current record flags survive native reads", AcceptanceCriteria: []requirements.Criterion{{ID: "visible", Statement: "Current story remains visible"}}}); err != nil {
		t.Fatal(err)
	}
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Native current record and checkpoint metadata")
	t.Setenv(fragmentcache.DirEnv, t.TempDir())
	head := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	selection, err := resolveSelectedNativeSelection(t.Context(), SnapshotSelection{SagaRoot: f.root, SagaRevision: head, SourceRevision: f.head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/native-metadata.git"}})
	if err != nil {
		t.Fatal(err)
	}
	checkNativeAcquisitionReuse(t, selection)
}

func checkNativeAcquisitionReuse(t *testing.T, selection SnapshotSelection) {
	t.Helper()
	counts := map[string]int{}
	ctx := context.WithValue(t.Context(), nativeAcquisitionObserverKey{}, func(event string) { counts[event]++ })
	var expectedReceipt string
	var expectedShell []byte
	var expectedDeclarations string
	var firstRoot string
	for pass := 0; pass < 3; pass++ {
		err := ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, selected SelectedSnapshot) error {
			if pass > 0 {
				if _, err := os.Stat(firstRoot); !os.IsNotExist(err) {
					t.Fatal("old selected tree still exists", err)
				}
			} else {
				firstRoot = selected.SagaRoot
			}
			cache, err := fragmentcache.Default(selected.View.Owner)
			if err != nil {
				return err
			}
			ctx = context.WithValue(ctx, nativeAcquisitionCacheKey{}, cache)
			facts, err := captureSelectedNativeFacts(ctx, selected)
			if err != nil {
				return err
			}
			receipt, err := selectedNativeFactsReceipt(selected, facts)
			if err != nil {
				return err
			}
			var shells []PageShellData
			for _, request := range []SurfaceRequest{DirectoryPageRequest("/", ""), DirectoryPageRequest("/requirements", ""), DirectoryPageRequest("/technical/erd", ""), DirectoryPageRequest("/features", "all")} {
				shell, err := facts.Shell(ctx, selected.View, request)
				if err != nil {
					return err
				}
				shells = append(shells, shell)
			}
			encoded, err := json.Marshal(shells)
			if err != nil {
				return err
			}
			if pass == 0 {
				expectedReceipt, expectedShell = receipt, encoded
			} else if receipt != expectedReceipt || string(encoded) != string(expectedShell) {
				t.Fatalf("reused metadata changed native inputs\n%s\n%s", expectedShell, encoded)
			}
			var declarations []string
			err = withSelectedNativeCatalog(ctx, selected, facts, func(ctx context.Context, _ SurfaceProducer, catalog ReadSurfaceCatalog) error {
				needs, err := catalog.(*selectedNativeCatalog).DeclaredSurfaces(ctx)
				if err != nil {
					return err
				}
				for _, need := range needs {
					key, err := need.Request.canonical()
					if err != nil {
						return err
					}
					declarations = append(declarations, string(key))
				}
				return nil
			})
			if err != nil {
				return err
			}
			declared, _ := json.Marshal(declarations)
			if pass == 0 {
				expectedDeclarations = string(declared)
			} else if string(declared) != expectedDeclarations {
				t.Fatal("cached metadata changed native declaration identities")
			}
			if pass == 1 {
				facts.declarations.records.SagaID = "mutated-returned-copy"
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(counts, map[string]int{"capture": 1, "reuse": 2}) {
		t.Fatalf("did not avoid repeated native capture: %v", counts)
	}
}

func TestNativeAcquisitionRefChangeRecapturesButKeepsFactsReceipt(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	selection, err := resolveSelectedNativeSelection(t.Context(), watchObserved(t, a))
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	ctx := context.WithValue(t.Context(), nativeAcquisitionObserverKey{}, func(event string) { counts[event]++ })
	var before string
	for pass := 0; pass < 2; pass++ {
		if pass == 1 {
			serverGit(t, a.sourceDir, "update-ref", "refs/devswarm/native-cache-unused", selection.SourceRevision)
		}
		err := ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, selected SelectedSnapshot) error {
			cache, err := fragmentcache.Default(selected.View.Owner)
			if err != nil {
				return err
			}
			facts, err := captureSelectedNativeFacts(context.WithValue(ctx, nativeAcquisitionCacheKey{}, cache), selected)
			if err != nil {
				return err
			}
			r, err := selectedNativeFactsReceipt(selected, facts)
			if err != nil {
				return err
			}
			if pass == 0 {
				before = r
			} else if r != before {
				return fmt.Errorf("irrelevant ref changed native facts")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if counts["capture"] != 2 || counts["reuse"] != 0 {
		t.Fatal("raw observation was not rechecked", counts)
	}
}

func TestNativeAcquisitionCorruptionAndMutableInputChangesNeverAuthorizeReuse(t *testing.T) {
	for _, change := range []string{"corrupt", "config", "attributes", "cancel"} {
		t.Run(change, func(t *testing.T) {
			a, _, _ := watchNarrativeFixture(t)
			selection, err := resolveSelectedNativeSelection(t.Context(), watchObserved(t, a))
			if err != nil {
				t.Fatal(err)
			}
			refused := false
			err = ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
				cache, err := fragmentcache.Default(selected.View.Owner)
				if err != nil {
					return err
				}
				ctx = context.WithValue(ctx, nativeAcquisitionCacheKey{}, cache)
				facts, err := captureSelectedNativeFacts(ctx, selected)
				if err != nil {
					return err
				}
				if facts.declarations.memo == nil {
					return fmt.Errorf("memo not installed")
				}
				if change == "corrupt" {
					dir, ok := facts.declarations.memo.cache.Lookup(facts.declarations.memo.key)
					if !ok {
						return fmt.Errorf("no cached native input record")
					}
					if err := os.WriteFile(filepath.Join(dir, "facts.json"), []byte("damaged"), 0o600); err != nil {
						return err
					}
				} else if change == "config" {
					serverGit(t, a.sourceDir, "config", "diff.algorithm", "patience")
				} else if change == "attributes" {
					writeServerFile(t, filepath.Join(a.sourceDir, ".git", "info", "attributes"), "* -diff\n")
				} else {
					cancelled, cancel := context.WithCancel(ctx)
					cancel()
					ctx = cancelled
				}
				actual, err := captureSelectedNativeFacts(ctx, selected)
				if change == "corrupt" {
					return err
				}
				if err == nil || actual.Shell != nil {
					return fmt.Errorf("changed %s reused stale facts", change)
				}
				refused = true
				return nil
			})
			if change == "config" || change == "attributes" {
				if !refused || err == nil {
					t.Fatalf("selected input change was not refused: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}
