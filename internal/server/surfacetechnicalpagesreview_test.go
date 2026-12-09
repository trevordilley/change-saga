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
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/prototypes"
	"github.com/twentyideas/changesaga/internal/requirements"
)

func TestPreparedTechnicalAuthoredMissingSavedPinsRemainRequiredUtility(t *testing.T) {
	root, _ := technicalFixture(t)
	doc := diagram.Document{Version: 1, Width: 400, Height: 200, Elements: []diagram.Element{{ID: "node", Kind: "node", Shape: "rect", Label: "Board", Width: 200, Height: 100, Style: "normal"}}}
	if _, err := requirements.PublishWhiteboard(context.Background(), root, "test", "architecture", "", "", "Architecture", doc); err != nil {
		t.Fatal(err)
	}
	targets := requirements.DeprecationTargets{Root: root, SagaID: "test"}
	missing := "sha256:" + strings.Repeat("f", 64)
	for id, target := range map[string]string{"missing-board": "urn:change-saga:test:whiteboard:architecture", "missing-definition": "urn:change-saga:test:component:store"} {
		pin, err := targets.Pin(target, "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := requirements.AddDeprecation(root, "test", requirements.AddDeprecationInput{ID: id, DeprecationDefinition: requirements.DeprecationDefinition{Reason: "Keep the authored exact saved reading selection", Scope: "content", Target: pin}}); err != nil {
			t.Fatal(err)
		}
		// Model a real merged authored pin whose object is no longer resolvable.
		// It stays in committed current data, rather than being merely a caller URL.
		dir := filepath.Join(root, requirements.DeprecationPackagePath(id))
		record, err := currentrecord.Read(dir)
		if err != nil {
			t.Fatal(err)
		}
		var revision requirements.DeprecationRevision
		if err = json.Unmarshal(record.Content, &revision); err != nil {
			t.Fatal(err)
		}
		revision.Target.ContentDigest, revision.Target.Revision = missing, ""
		record.Content, err = currentrecord.Content(revision)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(record)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, currentrecord.Name), encoded, 0600); err != nil {
			t.Fatal(err)
		}
	}
	commitServerDocumentation(t, root)
	pages, _, _ := captureTechnicalTest(t, root)
	var requests []CatalogSurface
	if err := (PageShellCatalog{Pages: pages, Capability: PageStaticReadOnly}).EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(surface CatalogSurface) error {
		args := surface.Request.CanonicalArgs.(PageShellArgs).Page.CanonicalArgs.(TechnicalPageArgs)
		if args.ContentDigest == missing {
			if surface.Use != ReadSurfaceUtility {
				t.Fatalf("authored missing pin was demoted from required utility: %+v", args)
			}
			requests = append(requests, surface)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 8 {
		t.Fatalf("missing saved board/definition representations omitted: %d", len(requests))
	}
	store, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	preparer := SurfacePreparer{Producer: pages.PageProducer(PageShellData{SagaID: "test", ShellVersion: "owned"}), Store: store}
	key, err := surfaceContext("required-missing-pins").Key()
	if err != nil {
		t.Fatal(err)
	}
	for _, surface := range requests {
		spec, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, surface.Request)
		if err != nil {
			t.Fatal(err)
		}
		failed, err := preparer.PrepareSurface(context.Background(), spec)
		if err == nil || failed.Completion != SurfaceFailed || failed.descriptor != nil {
			t.Fatal("missing required pin became successful closure", surface.Request, err)
		}
		if _, err := preparer.EnsurePersist(context.Background(), key, failed); !errors.Is(err, ErrSurfaceNotCompleted) {
			t.Fatal("failed required pin persisted", err)
		}
		assertSurfaceUnpublished(t, preparer, spec)
	}
	gap := TechnicalPageRequest(TechnicalPageArgs{Kind: DirectoryWhiteboardDetail, ID: "infrastructure"})
	foundGap := false
	if err := pages.EnumerateReadSurfaces(context.Background(), CapturedViewContext{}, func(surface CatalogSurface) error {
		candidate, _ := surface.Request.canonical()
		wanted, _ := gap.canonical()
		if bytes.Equal(candidate, wanted) {
			foundGap = true
			if surface.Use != ReadSurfaceUtility {
				t.Fatal("optional current native gap ceased to be a utility reading page")
			}
		}
		return nil
	}); err != nil || !foundGap {
		t.Fatal("native current gap omitted", err)
	}
	spec, err := preparer.DescribeSurface(context.Background(), CapturedViewContext{}, PageShellRequest(gap, RepresentationCore, PageStaticReadOnly))
	if err != nil {
		t.Fatal(err)
	}
	ready, err := preparer.PrepareSurface(context.Background(), spec)
	if err != nil || ready.Completion != SurfaceCompleted || !strings.Contains(string(ready.Body), "has not been authored yet") {
		t.Fatal("owned current gap no longer renders as native utility", err)
	}
	if _, err = pages.Content(TechnicalPageRequest(TechnicalPageArgs{Kind: DirectoryWhiteboardDetail, ID: "unknown-caller-selection"})); err == nil {
		t.Fatal("unknown selection substituted current content")
	}
}

func TestPreparedTechnicalRepoPrototypeUsesSelectedSourceCommitAfterHEADMoves(t *testing.T) {
	root, repo := termSaga(t)
	writeServerFile(t, filepath.Join(repo, "demo/index.html"), "<h1>Selected prototype</h1>")
	writeServerFile(t, filepath.Join(repo, "demo/unused.css"), "h1{color:blue}")
	serverGit(t, repo, "add", "demo")
	serverGit(t, repo, "commit", "-qm", "selected prototype package")
	selectedSource := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	source, err := prototypes.ResolveRepoSource(context.Background(), repo, "demo/index.html", "demo", selectedSource)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = prototypes.AddRepo(root, "test", prototypes.AddRepoInput{Feature: "core", ID: "repo-demo", Title: "Repo demo", State: prototypes.StateReady, Source: source}); err != nil {
		t.Fatal(err)
	}
	registry, err := prototypes.Load(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	pin, err := currentrecord.Digest(*registry.Find("repo-demo").CurrentRevision)
	if err != nil {
		t.Fatal(err)
	}
	doc := diagram.Document{Version: 1, Width: 1200, Height: 800, Elements: []diagram.Element{{ID: "app", Kind: "prototype", Label: "Try repo", X: 40, Y: 100, Width: 700, Height: 500, Style: "primary", Source: &diagram.SourceReference{Target: "urn:change-saga:test:prototype:repo-demo", Revision: pin}}}}
	if _, err = requirements.PublishWhiteboard(context.Background(), root, "test", "architecture", "", "", "Architecture", doc); err != nil {
		t.Fatal(err)
	}
	selectedSaga := commitServerDocumentation(t, root)
	selection := SnapshotSelection{SagaRoot: root, SagaRevision: selectedSaga, SourceRevision: selectedSource, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/a.git"}}
	args := TechnicalPageArgs{Kind: DirectoryWhiteboardDetail, ID: "architecture"}
	capture := func(requireMovingDifference bool) (TechnicalPageContent, SurfaceSpec) {
		t.Helper()
		var content TechnicalPageContent
		var spec SurfaceSpec
		var borrowed string
		err := ReadSelectedSnapshot(context.Background(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
			borrowed = selected.SagaRoot
			if selected.View.SourceCommit != selectedSource {
				t.Fatal("source selection moved")
			}
			reader := &app{root: selected.SagaRoot, sourceDir: selected.SourceRoot}
			document, note := reader.prototypeDocument("test")
			if note != "" {
				t.Fatal(note)
			}
			prototype, revision, err := document.ResolvePinAt("urn:change-saga:test:prototype:repo-demo", pin, selected.View.SagaGitSource)
			if err != nil {
				return err
			}
			observed := reader.capturePrototypeSourceAt(ctx, document, *prototype, *revision, selected.View.SourceCommit)
			if observed.RepoStale != "" || observed.RepoUnavailable || observed.PackageUnavailable {
				t.Fatal("native exact selected source became stale/unavailable", observed)
			}
			if requireMovingDifference && reader.capturePrototypeSource(ctx, document, *prototype, *revision).RepoStale == "" {
				t.Fatal("fixture did not distinguish moving original HEAD from selected source")
			}
			pages, err := CaptureSelectedTechnicalPages(ctx, selected)
			if err != nil {
				return err
			}
			content, err = pages.Content(TechnicalPageRequest(args))
			if err != nil {
				return err
			}
			spec, err = pages.PageProducer(PageShellData{SagaID: "test", ShellVersion: "owned"}).DescribeSurface(ctx, selected.View, PageShellRequest(TechnicalPageRequest(args), RepresentationFull, PageStaticReadOnly))
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = os.Stat(borrowed); !os.IsNotExist(err) {
			t.Fatal("borrowed root survived")
		}
		return content, spec
	}
	_, before := capture(false)
	writeServerFile(t, filepath.Join(repo, "demo/index.html"), "<h1>Later original HEAD</h1>")
	serverGit(t, repo, "add", "demo/index.html")
	serverGit(t, repo, "commit", "-qm", "advance original branch after selection")
	content, after := capture(true)
	if before.InputFingerprint != after.InputFingerprint {
		t.Fatal("selected page key followed moving original HEAD")
	}
	offline := repo + "-offline"
	if err = os.Rename(repo, offline); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(offline, repo)
	page, err := content.pageContent(context.Background(), PageStaticReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	previews := page.Technical.Whiteboard.Prototypes
	if len(previews) != 1 || previews[0].Status != "Saved prototype" || previews[0].Notice != "" || previews[0].FrameURL == "" {
		t.Fatalf("selected prototype disagrees with captured source after cleanup: %+v", previews)
	}
	response, err := (PageShellProducer{}).RenderSurface(context.Background(), after)
	if err != nil || !strings.Contains(string(response.Body), "Saved prototype") {
		t.Fatal("owned selected page reopened source or lost its status", err)
	}
}
