package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/saga"
)

func selectedFixture(t *testing.T) (SnapshotSelection, string, string, string) {
	t.Helper()
	document, _, _ := narrativeInputFixture(t)
	root := document.Root
	repo := filepath.Dir(root)
	repo, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	serverGit(t, repo, "init", "-q", "-b", "main")
	serverGit(t, repo, "config", "user.name", "Selected test")
	serverGit(t, repo, "config", "user.email", "selected@example.test")
	writeServerFile(t, filepath.Join(repo, "prototype", "index.html"), "old prototype")
	writeServerFile(t, filepath.Join(repo, "source.txt"), "old source\n")
	writeServerFile(t, filepath.Join(repo, "nested", ".gitattributes"), "*.txt diff=custom\n")
	writeServerFile(t, filepath.Join(repo, "nested", "data.txt"), "old nested\n")
	record := filepath.Join(root, "___inventory", "entry.story", "current.json")
	writeServerFile(t, record, `{"version":1,"content":{"title":"Old history"}}`)
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "selected")
	old := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	writeServerFile(t, record, `{"version":1,"content":{"title":"Future history"}}`)
	writeServerFile(t, filepath.Join(repo, "prototype", "index.html"), "new prototype")
	writeServerFile(t, filepath.Join(repo, "source.txt"), "new source\n")
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "future")
	future := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	serverGit(t, repo, "mv", "capture.saga", "moved.saga")
	serverGit(t, repo, "commit", "-qm", "move Saga")
	root = filepath.Join(repo, "moved.saga")
	return SnapshotSelection{SagaRoot: root, SagaRevision: old, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/app.git"}}, repo, old, future
}

func mustSelectedDocument(t *testing.T, root string) *saga.Saga {
	t.Helper()
	doc, validation, err := saga.LoadNarrative(root)
	if err != nil || !validation.Valid {
		t.Fatalf("captured narrative: %v %#v", err, validation)
	}
	return doc
}

func TestSelectedSnapshotIsolationMovedSagaAndNormalCache(t *testing.T) {
	selection, repo, old, future := selectedFixture(t)
	t.Setenv(fragmentcache.DirEnv, t.TempDir())
	target := saga.FragmentTarget("capture", "story")
	tmpl := serverTemplate(t)
	ordinary := NarrativeSurfaceProducer{Document: mustSelectedDocument(t, selection.SagaRoot), Template: tmpl}
	ordinarySpec, err := (SurfacePreparer{Producer: ordinary}).DescribeSurface(context.Background(), CapturedViewContext{}, NarrativeSurfaceRequest(target))
	if err != nil {
		t.Fatal(err)
	}
	fragmentFile := filepath.Join(selection.SagaRoot, "___features", "core.feature", "story.fragment", "content.md")
	writeServerFile(t, fragmentFile, "DIRTY Saga\n")
	writeServerFile(t, filepath.Join(selection.SagaRoot, "saga.json"), `{"version":5,"id":"DIRTY","title":"Dirty metadata","source":{"repository":"https://example.test/dirty.git"}}`)
	writeServerFile(t, filepath.Join(repo, "source.txt"), "DIRTY source\n")
	writeServerFile(t, filepath.Join(repo, "prototype", "index.html"), "DIRTY prototype")
	// Dirty attributes must not replace the committed source attributes.
	writeServerFile(t, filepath.Join(repo, "nested", ".gitattributes"), "*.txt -diff\n")
	before := serverGit(t, repo, "status", "--porcelain")
	branches := serverGit(t, repo, "for-each-ref", "--format=%(refname)", "refs/heads")
	worktrees := serverGit(t, repo, "worktree", "list", "--porcelain")
	selection.ReviewRanges = []SelectedRange{{ID: "saved", Base: old, Head: future, Exact: true}}
	selection.Comparison = &SelectedRange{Base: old, Head: future}
	selection.RequiredSourceCommits = []string{old, future}
	var sourceRoot, sagaRoot string
	var capturedView CapturedViewContext
	var result PrepareResult
	oldDigest, _ := currentrecord.Digest(map[string]string{"title": "Old history"})
	futureDigest, _ := currentrecord.Digest(map[string]string{"title": "Future history"})
	err = PrepareSelectedSurfaces(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) (SurfaceProducer, ReadSurfaceCatalog, error) {
		sourceRoot, sagaRoot, capturedView = selected.SourceRoot, selected.SagaRoot, selected.View
		view := selected.View
		if view.Owner.SagaRoot != selection.SagaRoot || view.OriginalSagaRepository != repo || view.OriginalSourceRepository != repo || view.SagaLocation.Path != "moved.saga" || view.SagaGitSource.SagaPath != "capture.saga" || view.SagaGitSource.Commit != old || view.SourceCommit != old {
			t.Fatalf("lost original/selected context: %+v", view)
		}
		if view.Snapshot.Comparison.Base != old || view.Snapshot.Comparison.Head != future || len(view.ReviewRanges) != 1 || view.ReviewRanges[0].Head != future {
			t.Fatalf("lost comparison bounds: %+v", view)
		}
		if view.CodeResolver.Repository() != repo {
			t.Fatal("resolver discovered temporary repository")
		}
		// Advance the owning branch DURING preparation without touching dirty files.
		next := strings.TrimSpace(serverGit(t, repo, "commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", "advance during capture"))
		serverGit(t, repo, "update-ref", "refs/heads/main", next)
		body, found, err := view.CodeResolver.Blob(ctx, view.SourceCommit, "source.txt")
		if err != nil || !found || string(body) != "old source\n" {
			t.Fatalf("source read leaked HEAD: %s %v", body, err)
		}
		for file, want := range map[string]string{"source.txt": "old source\n", "prototype/index.html": "old prototype", "nested/.gitattributes": "*.txt diff=custom\n"} {
			body, err := os.ReadFile(filepath.Join(selected.SourceRoot, filepath.FromSlash(file)))
			if err != nil || string(body) != want {
				t.Fatalf("captured %s = %q, %v", file, body, err)
			}
		}
		history, err := currentrecord.FindGitContentAt(view.SagaGitSource, "___inventory/entry.story", oldDigest)
		if err != nil || history.Commit != old {
			t.Fatalf("retained history: %+v, %v", history, err)
		}
		if _, err := currentrecord.FindGitContentAt(view.SagaGitSource, "___inventory/entry.story", futureDigest); err == nil {
			t.Fatal("history leaked future content")
		}
		doc := mustSelectedDocument(t, selected.SagaRoot)
		producer := NarrativeSurfaceProducer{Document: doc, Template: tmpl}
		return producer, producer, nil
	}, func(surface CatalogSurface, prepared PrepareResult) error {
		if surface.Request.CanonicalArgs.(NarrativeArgs).Target == target {
			result = prepared
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Completion != SurfaceCompleted || !bytes.Contains(result.Body, []byte("A captured story.")) || bytes.Contains(result.Body, []byte("DIRTY")) {
		t.Fatalf("captured bytes: %+v", result)
	}
	for _, root := range []string{sourceRoot, sagaRoot} {
		if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("temporary root survived: %s %v", root, err)
		}
	}
	if after := serverGit(t, repo, "status", "--porcelain"); after != before {
		t.Fatalf("changed original files: %s => %s", before, after)
	}
	if serverGit(t, repo, "symbolic-ref", "--short", "HEAD") != "main\n" || serverGit(t, repo, "for-each-ref", "--format=%(refname)", "refs/heads") != branches {
		t.Fatal("changed owning branches")
	}
	// The test deliberately advanced main; compare worktree paths rather than HEAD.
	if strings.Count(serverGit(t, repo, "worktree", "list", "--porcelain"), "worktree ") != strings.Count(worktrees, "worktree ") {
		t.Fatal("source worktree registration survived")
	}
	cache, err := fragmentcache.Default(fragmentcache.CacheOwner{SagaRoot: selection.SagaRoot})
	if err != nil {
		t.Fatal(err)
	}
	hit, ok := cache.Lookup(ordinarySpec.InputFingerprint, ordinarySpec.Surface, ordinarySpec.Renderer)
	if !ok || !bytes.Equal(hit.Body, result.Body) {
		t.Fatal("selected preparation did not warm the ordinary narrative key/owner")
	}
	portable, _ := json.Marshal(capturedView.Snapshot)
	if bytes.Contains(portable, []byte(sourceRoot)) || bytes.Contains(portable, []byte(sagaRoot)) || bytes.Contains(portable, []byte(repo)) {
		t.Fatalf("temporary/local path in portable context: %s", portable)
	}
	firstKey, _ := capturedView.Snapshot.Key()
	err = ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		key, _ := selected.View.Snapshot.Key()
		if key != firstKey || selected.View.AttributesIdentity != capturedView.AttributesIdentity {
			t.Fatal("new temporary placement changed context identity")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSelectedSnapshotCleanupOnFailureAndCancellation(t *testing.T) {
	for _, cancelVisit := range []bool{false, true} {
		t.Run(map[bool]string{false: "failure", true: "cancellation"}[cancelVisit], func(t *testing.T) {
			selection, repo, _, _ := selectedFixture(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			before := serverGit(t, repo, "worktree", "list", "--porcelain")
			var sagaRoot, sourceRoot string
			failure := errors.New("producer failure")
			err := ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, selected SelectedSnapshot) error {
				sagaRoot, sourceRoot = selected.SagaRoot, selected.SourceRoot
				// Start the owned object reader before cancellation/close.
				if _, _, err := selected.View.CodeResolver.Blob(ctx, selected.View.SourceCommit, "source.txt"); err != nil {
					return err
				}
				if cancelVisit {
					cancel()
					return nil
				}
				return failure
			})
			want := failure
			if cancelVisit {
				want = context.Canceled
			}
			if !errors.Is(err, want) {
				t.Fatalf("error = %v, want %v", err, want)
			}
			for _, root := range []string{sagaRoot, sourceRoot} {
				if root == "" {
					t.Fatal("did not reach captured callback")
				}
				if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("leaked %s: %v", root, err)
				}
			}
			if serverGit(t, repo, "worktree", "list", "--porcelain") != before {
				t.Fatal("leaked source worktree registration")
			}
		})
	}
}

func TestSelectedSnapshotMissingObjectsNeverFallback(t *testing.T) {
	selection, repo, old, _ := selectedFixture(t)
	missing := strings.Repeat("a", 40)
	for _, name := range []string{"Saga", "source", "source pin", "Saga pin", "saved review", "repository"} {
		t.Run(name, func(t *testing.T) {
			selected := selection
			want := missing
			switch name {
			case "Saga":
				selected.SagaRevision = missing
			case "source":
				selected.SourceRevision = missing
			case "source pin":
				selected.RequiredSourceCommits = []string{missing, strings.Repeat("b", 40)}
			case "Saga pin":
				selected.RequiredSagaCommits = []string{missing}
			case "saved review":
				selected.ReviewRanges = []SelectedRange{{ID: "saved", Base: old, Head: missing, Exact: true}}
			case "repository":
				selected.SourceRepository = filepath.Join(t.TempDir(), "missing")
				want = "unavailable"
			}
			before := serverGit(t, repo, "worktree", "list", "--porcelain")
			called := false
			err := ReadSelectedSnapshot(context.Background(), selected, func(context.Context, SelectedSnapshot) error { called = true; return nil })
			if err == nil || !strings.Contains(err.Error(), want) || called {
				t.Fatalf("missing exact object used fallback: called=%v error=%v", called, err)
			}
			if name == "source pin" && !strings.Contains(err.Error(), strings.Repeat("b", 40)) {
				t.Fatal("did not report all missing pins")
			}
			if serverGit(t, repo, "worktree", "list", "--porcelain") != before {
				t.Fatal("allocated worktree before preflight completed")
			}
		})
	}
}

func TestSelectedSnapshotSeparateSourceExplicitOrCommittedCursor(t *testing.T) {
	selection, sagaRepo, _, _ := selectedFixture(t)
	sourceRepo := t.TempDir()
	serverGit(t, sourceRepo, "init", "-q", "-b", "main")
	serverGit(t, sourceRepo, "config", "user.name", "Selected test")
	serverGit(t, sourceRepo, "config", "user.email", "selected@example.test")
	writeServerFile(t, filepath.Join(sourceRepo, "asset.html"), "old asset")
	serverGit(t, sourceRepo, "add", ".")
	serverGit(t, sourceRepo, "commit", "-qm", "source")
	sourceOID := strings.TrimSpace(serverGit(t, sourceRepo, "rev-parse", "HEAD"))
	selection.SourceRepository = sourceRepo
	selection.SourceNamespace = fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/source.git"}
	if err := ReadSelectedSnapshot(context.Background(), selection, func(context.Context, SelectedSnapshot) error { t.Fatal("guessed separate HEAD"); return nil }); err == nil || !strings.Contains(err.Error(), "explicit source revision") {
		t.Fatalf("missing mapping: %v", err)
	}
	selection.SourceRevision = sourceOID
	check := func(ctx context.Context, selected SelectedSnapshot) error {
		if selected.View.SourceCommit != sourceOID || selected.View.Snapshot.Source.Repository != selection.SourceNamespace {
			t.Fatal("lost separate source identity")
		}
		return nil
	}
	if err := ReadSelectedSnapshot(context.Background(), selection, check); err != nil {
		t.Fatal(err)
	}
	writeServerFile(t, filepath.Join(selection.SagaRoot, saga.CursorName), `{"version":5,"commit":"`+sourceOID+`"}`)
	serverGit(t, sagaRepo, "add", ".")
	serverGit(t, sagaRepo, "commit", "-qm", "cursor")
	selection.SagaRevision = strings.TrimSpace(serverGit(t, sagaRepo, "rev-parse", "HEAD"))
	selection.SourceRevision = ""
	// Dirty cursor is deliberately different from the selected committed mapping.
	writeServerFile(t, filepath.Join(selection.SagaRoot, saga.CursorName), `{"version":5,"commit":"`+strings.Repeat("a", 40)+`"}`)
	if err := ReadSelectedSnapshot(context.Background(), selection, check); err != nil {
		t.Fatal(err)
	}
}

func TestSelectedSnapshotSourceOverrideAndExplicitMergeBase(t *testing.T) {
	selection, repo, old, future := selectedFixture(t)
	selection.SourceRevision = future
	// Divergent declared base; the comparison must retain its merge-base, while
	// an exact saved review range must retain the deliberately different bound.
	side := strings.TrimSpace(serverGit(t, repo, "commit-tree", future+"^{tree}", "-p", old, "-m", "divergent base"))
	selection.Comparison = &SelectedRange{ID: "comparison", Base: side, Head: future}
	selection.ReviewRanges = []SelectedRange{{ID: "saved", Base: side, Head: future, Exact: true}}
	err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		if selected.View.SourceCommit != future || selected.View.Snapshot.Snapshot.Commit != old || selected.View.Snapshot.Comparison.Base != old || selected.View.ReviewRanges[0].Base != side {
			t.Fatalf("incorrect resolved selection: %+v", selected.View)
		}
		data, err := os.ReadFile(filepath.Join(selected.SourceRoot, "prototype", "index.html"))
		if err != nil || string(data) != "new prototype" {
			t.Fatalf("explicit source selection ignored: %s %v", data, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSelectedSnapshotRejectsChangedNativeInputsAndCleansUp(t *testing.T) {
	selection, repo, _, _ := selectedFixture(t)
	before := serverGit(t, repo, "worktree", "list", "--porcelain")
	err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		serverGit(t, repo, "config", "diff.custom.binary", "true")
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "inputs changed") {
		t.Fatalf("changed config accepted under captured identity: %v", err)
	}
	if serverGit(t, repo, "worktree", "list", "--porcelain") != before {
		t.Fatal("changed-input failure leaked worktree")
	}
}

func TestSelectedSnapshotRefResolutionIsOncePerOriginalRepository(t *testing.T) {
	_, repo, old, future := selectedFixture(t)
	serverGit(t, repo, "update-ref", "refs/heads/selection", old)
	resolve := selectedCommitResolver(context.Background())
	first, err := resolve(repo, "selection", "source selection")
	if err != nil {
		t.Fatal(err)
	}
	serverGit(t, repo, "update-ref", "refs/heads/selection", future)
	second, err := resolve(repo, "selection", "saved review")
	if err != nil || first != old || second != first {
		t.Fatalf("moving ref resolved twice: %s %s %v", first, second, err)
	}
}

func TestSelectedSnapshotPreservesOriginalConditionalAndWorktreeSettings(t *testing.T) {
	for _, setting := range []string{"onbranch", "gitdir", "worktree"} {
		t.Run(setting, func(t *testing.T) {
			selection, repo, old, future := selectedFixture(t)
			selection.Comparison = &SelectedRange{Base: old, Head: future}
			// A native binary driver actually consumes the conditional setting.
			writeServerFile(t, filepath.Join(repo, ".git", "info", "attributes"), "source.txt diff=conditional\n")
			serverGit(t, repo, "config", "diff.conditional.binary", "false")
			switch setting {
			case "onbranch", "gitdir":
				config := filepath.Join(t.TempDir(), "conditional-config")
				writeServerFile(t, config, "[diff \"conditional\"]\n binary = true\n")
				key := "includeIf.onbranch:main.path"
				if setting == "gitdir" {
					key = "includeIf.gitdir:" + filepath.ToSlash(filepath.Join(repo, ".git")) + ".path"
				}
				serverGit(t, repo, "config", key, config)
			case "worktree":
				serverGit(t, repo, "config", "extensions.worktreeConfig", "true")
				serverGit(t, repo, "config", "--worktree", "diff.conditional.binary", "true")
			}
			before := serverGit(t, repo, "config", "--null", "--list")
			beforeFiles := serverGit(t, repo, "status", "--porcelain")
			originalBranch := serverGit(t, repo, "symbolic-ref", "HEAD")
			var initialIdentity string
			err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
				initialIdentity = selected.View.AttributesIdentity
				output, err := gitexec.Output(ctx, "-C", selected.SourceRoot, "config", "--get", "diff.conditional.binary")
				if err != nil || strings.TrimSpace(string(output)) != "true" {
					t.Fatalf("original %s setting lost: %s %v", setting, output, err)
				}
				changes, err := gitdiff.TreeChanges(ctx, selected.SourceRoot, old, future)
				if err != nil {
					return err
				}
				binary := false
				for _, change := range changes {
					if change.NewPath == "source.txt" || change.OldPath == "source.txt" {
						binary = change.Binary
					}
				}
				if !binary {
					t.Fatalf("native comparison did not consume original %s setting: %+v", setting, changes)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if serverGit(t, repo, "config", "--null", "--list") != before || serverGit(t, repo, "status", "--porcelain") != beforeFiles || serverGit(t, repo, "symbolic-ref", "HEAD") != originalBranch {
				t.Fatal("original settings/files/branch changed")
			}
			// A changed consumed value must select a different source identity.
			var firstIdentity string
			if err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
				firstIdentity = selected.View.AttributesIdentity
				if initialIdentity != firstIdentity {
					t.Fatal("temporary root changed original-settings comparison identity")
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			// Changing effective info attributes must also change the captured identity.
			override := filepath.Join(repo, ".git", "info", "attributes")
			writeServerFile(t, override, "source.txt -diff\n")
			if err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
				if firstIdentity == selected.View.AttributesIdentity {
					t.Fatal("consumed attribute edit did not change source identity")
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSelectedSnapshotNativeGitUsesSelectedIndexAndOriginalConfig(t *testing.T) {
	selection, repo, old, future := selectedFixture(t)
	selection.Comparison = &SelectedRange{Base: old, Head: future}
	// The selected source commit has no root attributes. A staged live attribute
	// must not leak through Git's index fallback when the original Gitdir is used.
	writeServerFile(t, filepath.Join(repo, ".gitattributes"), "source.txt -diff\n")
	serverGit(t, repo, "add", ".gitattributes")
	err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		changes, err := gitdiff.TreeChanges(ctx, selected.SourceRoot, old, future)
		if err != nil {
			return err
		}
		sourceFound := false
		for _, change := range changes {
			if change.NewPath == "source.txt" || change.OldPath == "source.txt" {
				sourceFound = true
				if change.Binary {
					t.Fatal("dirty original index leaked into selected native comparison")
				}
			}
		}
		if !sourceFound {
			t.Fatal("native source change absent")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if serverGit(t, repo, "diff", "--cached", "--name-only") != ".gitattributes\n" {
		t.Fatal("selected read changed owning index")
	}
}

func TestSelectedSnapshotPreservesOriginalRelativeAttributesFile(t *testing.T) {
	selection, repo, old, future := selectedFixture(t)
	selection.Comparison = &SelectedRange{Base: old, Head: future}
	attributes := filepath.Join(repo, "rules", "attributes")
	writeServerFile(t, attributes, "source.txt -diff\n")
	serverGit(t, repo, "config", "core.attributesFile", "rules/attributes")
	originalIdentity, err := gitdiff.ComparisonIdentity(context.Background(), repo, old, future)
	if err != nil {
		t.Fatal(err)
	}
	var capturedIdentity string
	err = ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		capturedIdentity = selected.View.AttributesIdentity
		if capturedIdentity != originalIdentity {
			t.Fatal("generated read-tree flags entered otherwise equal native comparison identity")
		}
		changes, err := gitdiff.TreeChanges(ctx, selected.SourceRoot, old, future)
		if err != nil {
			return err
		}
		for _, change := range changes {
			if change.NewPath == "source.txt" && change.Binary {
				return nil
			}
		}
		t.Fatal("relative original attribute file lost in native comparison")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	writeServerFile(t, attributes, "source.txt diff\n")
	err = ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		if selected.View.AttributesIdentity == capturedIdentity {
			t.Fatal("consumed original attribute file edit did not change identity")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSelectedSnapshotFailedSourceRegistrationKeepsOriginalError(t *testing.T) {
	selection, repo, _, _ := selectedFixture(t)
	// A file at Git's registration directory makes add fail before creation.
	// Cleanup must remove its temporary parent, not invent a missing-worktree
	// error for a resource Git never registered.
	writeServerFile(t, filepath.Join(repo, ".git", "worktrees"), "block registration")
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	t.Setenv("TMP", temp)
	t.Setenv("TEMP", temp)
	err := ReadSelectedSnapshot(context.Background(), selection, func(context.Context, SelectedSnapshot) error {
		t.Fatal("callback ran after failed registration")
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "worktree add") || strings.Contains(err.Error(), "remove selected source worktree") {
		t.Fatalf("registration failure obscured by cleanup: %v", err)
	}
	entries, readErr := os.ReadDir(temp)
	if readErr != nil || len(entries) != 0 {
		t.Fatalf("failed registration leaked temporary data: %v %v", entries, readErr)
	}
	data, readErr := os.ReadFile(filepath.Join(repo, ".git", "worktrees"))
	if readErr != nil || string(data) != "block registration" {
		t.Fatal("failed capture changed original registration obstruction")
	}
}

func TestSelectedSnapshotPartialCheckoutFailureCleansRegisteredWorktree(t *testing.T) {
	selection, repo, _, _ := selectedFixture(t)
	// A required native checkout filter fails after Git begins creation. Whether
	// Git rolls back itself or leaves a registered partial tree, capture owns no
	// worktree afterward and retains the actual add failure.
	writeServerFile(t, filepath.Join(repo, ".gitattributes"), "source.txt filter=failed-read\n")
	serverGit(t, repo, "add", ".gitattributes")
	serverGit(t, repo, "commit", "-qm", "require failing checkout filter")
	selection.SagaRevision = strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	serverGit(t, repo, "config", "filter.failed-read.required", "true")
	serverGit(t, repo, "config", "filter.failed-read.smudge", "false")
	before := serverGit(t, repo, "worktree", "list", "--porcelain")
	temp := t.TempDir()
	t.Setenv("TMPDIR", temp)
	t.Setenv("TMP", temp)
	t.Setenv("TEMP", temp)
	err := ReadSelectedSnapshot(context.Background(), selection, func(context.Context, SelectedSnapshot) error {
		t.Fatal("callback ran after failed checkout")
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "worktree add") || strings.Contains(err.Error(), "remove selected source worktree") {
		t.Fatalf("checkout failure obscured by cleanup: %v", err)
	}
	if serverGit(t, repo, "worktree", "list", "--porcelain") != before {
		t.Fatal("failed checkout left registered source worktree")
	}
	entries, readErr := os.ReadDir(temp)
	if readErr != nil || len(entries) != 0 {
		t.Fatalf("failed checkout leaked temporary data: %v %v", entries, readErr)
	}
}
