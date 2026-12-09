package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/reviewstate"
)

// This fixture captures real native application producers, cached page bytes,
// assets, review/code/coverage/deck reads and owner receipts. Its browser server
// has only concrete files: queries never choose bodies or application headers.
func TestStaticNavigationNativeHeaderlessBrowser(t *testing.T) {
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") == "" {
		t.Skip("set installed Playwright package.json")
	}
	output := os.Getenv("STATIC_NAVIGATION_BROWSER_OUTPUT")
	if output == "" {
		output = t.TempDir()
	}
	if err := os.MkdirAll(output, 0700); err != nil {
		t.Fatal(err)
	}
	f := savedHistoryFixture(t)
	// A real selected reviewed range spans native bounded diff windows, so the
	// actual app must consume continuation response headers rather than seeing
	// a one-page toy response.
	source := "package queue\n\nfunc Enqueue() string { return \"updated\" }\n"
	for line := 0; line < 900; line++ {
		source += fmt.Sprintf("// bounded native line %d\n", line)
	}
	writeServerFile(t, filepath.Join(f.repo, "queue.go"), source)
	serverGit(t, f.repo, "add", "queue.go")
	serverGit(t, f.repo, "commit", "-qm", "Bounded native browser diff windows")
	selected := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	f.selection.SagaRevision = selected
	f.selection.ReviewRanges[0].Head = selected
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	owner, _ := reviewApp(t, f.serverReviewFixture, gitdiff.Range{Against: f.base, Head: f.head})
	original := owner.narrativeDocument(t.Context())
	nativeStates := owner.reviewStates(t.Context(), original, owner.sagaFiles(t.Context()).fingerprint)
	var captured *CapturedStaticRoutes
	err := ReadSelectedSnapshot(t.Context(), f.selection, func(ctx context.Context, selected SelectedSnapshot) error {
		facts := staticOriginalNativeFacts(t, owner, selected.View)
		states := map[string]reviewstate.State{}
		for id, state := range nativeStates {
			states[id] = state.State
		}
		facts.Landing = ReviewLandingMetadata{SagaCommit: selected.View.SagaGitSource.Commit, SourceCommit: selected.View.SourceCommit, ReviewRanges: append([]CapturedRange{}, selected.View.ReviewRanges...), States: states}
		var err error
		captured, err = CaptureStaticRoutes(ctx, selected, facts)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	cache, err := fragmentcache.Open(t.TempDir(), captured.View.Owner)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := captured.Prepare(t.Context(), SurfacePreparer{Store: cache})
	if err != nil {
		t.Fatal(err)
	}
	var shells []StaticHTMXShell
	packageInventory := &AssetInventory{}
	var packageResults []PrepareResult
	// Retain exact native specs/results through projection assembly.
	for _, entry := range captured.Registry.specs {
		if inputs, ok := entry.spec.OwnedInputs.(AssetSurfaceInputs); ok {
			result, e := (SurfacePreparer{Producer: entry.producer, Cache: cache}).PrepareSurface(t.Context(), entry.spec)
			if e != nil {
				t.Fatal(e)
			}
			packageInventory.Assets = append(packageInventory.Assets, CapturedAsset{Request: entry.spec.SurfaceRequest, Inputs: inputs, ResourceURL: inputs.ResourceURL})
			packageResults = append(packageResults, result)
		}
		if entry.spec.Kind == SurfacePageShell {
			result, e := (SurfacePreparer{Producer: entry.producer, Cache: cache}).PrepareSurface(t.Context(), entry.spec)
			if e != nil {
				t.Fatal(e)
			}
			shell, e := CaptureStaticHTMXShell(entry.spec, result)
			if e != nil {
				t.Fatal(e)
			}
			shells = append(shells, shell)
		}
	}
	liveServer := httptest.NewServer(newMux(owner))
	defer liveServer.Close()
	type fixtureCase struct {
		Base, Launcher string
		Config         StaticRequestConfig
		Files          map[string]staticRequestFile
	}
	fixture := struct {
		Files   map[string]staticRequestFile `json:"files"`
		Cases   []fixtureCase                `json:"cases"`
		LiveURL string                       `json:"live_url"`
	}{Files: map[string]staticRequestFile{}, LiveURL: liveServer.URL}
	for _, base := range []string{"/", "/repo/", "/org/repo/", "/reviews/", "/assets/"} {
		// Each prefix models a separate deployment. Overlapping prefixes must
		// not overwrite another deployment's concrete directory-index stubs.
		fixture.Files = map[string]staticRequestFile{}
		objectURL := func(d fragmentcache.Descriptor) (string, error) {
			return base + "objects/" + strings.TrimPrefix(string(d.Output), "sha256:") + ".bin", nil
		}
		activeAssets := []PrepareResult{}
		for _, object := range manifest.Objects {
			d := object.Descriptor
			native, ok := cache.Lookup(d.Input, d.Surface, d.Renderer)
			if !ok {
				t.Fatal("native object missing")
			}
			if object.Asset != nil && authoredClass(d.ContentType) == AssetActive {
				for _, result := range packageResults {
					if result.descriptor.Surface.Target == object.Selector && object.Use == StaticPublicRead {
						activeAssets = append(activeAssets, result)
					}
				}
				continue // Active original bytes are inert data, never raw HTTP files.
			}
			path, _ := objectURL(d)
			fixture.Files[path] = staticRequestFile{Body: native.Body, MediaType: d.ContentType}
		}
		requests, e := (SurfacePreparer{}).PrepareStaticRequests(t.Context(), manifest, StaticRequestOptions{BasePath: base, ObjectURL: objectURL, ActiveAssets: activeAssets})
		if e != nil {
			t.Fatal(e)
		}
		htmx, e := (SurfacePreparer{}).PrepareStaticHTMX(t.Context(), requests, shells)
		if e != nil {
			t.Fatal(e)
		}
		directory, e := (SurfacePreparer{}).PrepareStaticDirectories(t.Context(), manifest, base)
		if e != nil {
			t.Fatal(e)
		}
		packages, e := (SurfacePreparer{}).PrepareStaticPackages(t.Context(), packageInventory, packageResults, StaticPackageOptions{BasePath: base})
		if e != nil {
			t.Fatal(e)
		}
		for _, artifact := range packages.Artifacts {
			fixture.Files[artifact.Path] = staticRequestFile{Body: artifact.Result.Body, MediaType: artifact.Result.MediaType}
		}
		navigation, e := (SurfacePreparer{}).PrepareStaticNavigation(t.Context(), requests, htmx, StaticNavigationOptions{Directory: &directory, Packages: &packages})
		if e != nil {
			t.Fatal(e)
		}
		for _, a := range []StaticRequestArtifact{requests.Initializer, requests.Bootstrap, htmx.Initializer, htmx.Bootstrap, navigation.Initializer, navigation.Bootstrap, navigation.Launcher, {Path: directory.Path, Result: directory.Result}} {
			fixture.Files[a.Path] = staticRequestFile{Body: a.Result.Body, MediaType: a.Result.MediaType}
		}
		entries, e := StaticEntries(manifest, strings.TrimSuffix(base, "/"), nil, func(fragmentcache.Descriptor) (string, error) { return navigation.Launcher.Path, nil })
		if e != nil {
			t.Fatal(e)
		}
		for _, entry := range entries {
			fixture.Files[base+entry.File] = staticRequestFile{Body: entry.Body, MediaType: "text/html; charset=utf-8"}
		}
		fixture.Cases = append(fixture.Cases, fixtureCase{base, navigation.Launcher.Path, requests.Config, fixture.Files})
	}
	data, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(output, "fixture.json")
	if err = os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	probe, err := filepath.Abs("staticnavigation_probe.mjs")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), "node", probe, file, output)
	log, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("native navigation browser: %v\n%s", err, log)
	}
	t.Log(string(log))
}
