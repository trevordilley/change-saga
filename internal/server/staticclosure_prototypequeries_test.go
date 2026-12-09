package server

import (
	"bytes"
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/prototypes"
)

func TestStaticClosurePrototypeFileQueryMatchesNative(t *testing.T) {
	selection, repo, _ := selectedAssetsFixture(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/app.git")
	source := t.TempDir()
	index := `<!doctype html><a href="nested/next.html?tag=one&tag=two#saved">Next</a>`
	next := `<!doctype html><h1 id="saved">Saved nested page</h1><a href="../index.html?">Back</a>`
	writeServerFile(t, filepath.Join(source, "index.html"), index)
	writeServerFile(t, filepath.Join(source, "nested/next.html"), next)
	if _, err := prototypes.AddHTML(selection.SagaRoot, "capture", prototypes.AddHTMLInput{Feature: "core", ID: "query-nav", Title: "Query navigation", State: prototypes.StateReady, SourcePath: source}); err != nil {
		t.Fatal(err)
	}
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "Prototype query navigation")
	selection.SagaRevision = strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	registry, err := prototypes.Load(selection.SagaRoot, "capture")
	if err != nil {
		t.Fatal(err)
	}
	revision := registry.Find("query-nav").CurrentRevision
	indexURL := prototypeFileHref("query-nav", revision.ID, "html/index.html")
	nextURL := prototypeFileHref("query-nav", revision.ID, "html/nested/next.html")
	native := newMux(&app{root: selection.SagaRoot, sourceDir: repo, template: serverTemplate(t)})
	for _, file := range []struct{ path, body string }{{indexURL, index}, {nextURL, next}} {
		plain, queried := httptest.NewRecorder(), httptest.NewRecorder()
		native.ServeHTTP(plain, httptest.NewRequest("GET", file.path, nil))
		native.ServeHTTP(queried, httptest.NewRequest("GET", file.path+"?tag=one&tag=two", nil))
		if plain.Code != 200 || queried.Code != 200 || plain.Body.String() != file.body || !bytes.Equal(plain.Body.Bytes(), queried.Body.Bytes()) {
			t.Fatalf("native prototype file query changed bytes/status: %s %d/%d", file.path, plain.Code, queried.Code)
		}
		for _, header := range []string{"Content-Type", "Cache-Control", "Content-Security-Policy"} {
			if plain.Header().Get(header) != queried.Header().Get(header) {
				t.Fatalf("native prototype query changed %s", header)
			}
		}
	}
	output := closureExport(t, selection)
	publication := closurePublication(t, output)
	found := false
	for _, entry := range publication.Requests.Entries {
		if entry.Request.Path == indexURL {
			found = true
			if !bytes.Equal(closureBody(t, output, entry), []byte(index)) {
				t.Fatal("export rewrote native prototype query/hash bytes")
			}
		}
	}
	if !found {
		t.Fatal("actual native prototype entry absent")
	}
	if err := os.RemoveAll(repo); err != nil {
		t.Fatal(err)
	}
	if report, err := VerifyStaticExport(context.Background(), output); err != nil || !report.Complete {
		t.Fatalf("source-free prototype query closure: %v %+v", err, report.Issues)
	}
}

func TestStaticClosurePrototypeQueryNeedsExactPackageReceipt(t *testing.T) {
	const resource = "/p/demo/sha256-pinned/html/nested/next.html"
	const delivery = "/published/p/demo/sha256-pinned/html/nested/next.html"
	input := fragmentcache.InputKey("sha256:" + strings.Repeat("a", 64))
	for _, test := range []struct {
		name, reference string
		provenance      AssetProvenance
		missingFile     bool
		foreignReceipt  bool
		wantIssue       string
	}{
		{name: "authored HTML query and hash", reference: "nested/next.html?tag=one&tag=two#saved", provenance: AssetHTMLPrototype},
		{name: "repository query", reference: "nested/next.html?build=two", provenance: AssetRepositoryPrototype},
		{name: "empty query marker", reference: "nested/next.html?", provenance: AssetHTMLPrototype},
		{name: "missing file", reference: "nested/next.html?tag=one", provenance: AssetHTMLPrototype, missingFile: true, wantIssue: "local-reference"},
		{name: "different pin", reference: "/p/demo/sha256-other/html/nested/next.html?tag=one", provenance: AssetHTMLPrototype, wantIssue: "unowned-read"},
		{name: "uncaptured member", reference: "nested/missing.html?tag=one", provenance: AssetHTMLPrototype, wantIssue: "unowned-read"},
		{name: "native API still exact", reference: "/api/code?file=next.html&invented=true", provenance: AssetHTMLPrototype, wantIssue: "unowned-read"},
		{name: "nonprototype asset", reference: "nested/next.html?tag=one", provenance: AssetAuthoredSlide, wantIssue: "unowned-read"},
		{name: "different delivery input", reference: "nested/next.html?tag=one", provenance: AssetHTMLPrototype, foreignReceipt: true, wantIssue: "unowned-read"},
	} {
		t.Run(test.name, func(t *testing.T) {
			v := &staticClosureVerifier{ctx: t.Context(), p: staticExportPublication{BasePath: "/published/",
				PackageResources: []StaticPackageResource{{NativeInput: input, Asset: AssetMetadata{Provenance: test.provenance, ResourceURL: resource}, Path: delivery}},
				Navigation:       StaticNavigationConfig{Resources: []StaticNavigationResource{{NativeInput: input, ResourceURL: resource, Path: delivery}}}},
				entries: map[string]StaticRequestEntry{}, files: map[string][]byte{}, external: map[string]bool{}}
			if !test.missingFile {
				v.files[strings.TrimPrefix(delivery, "/published/")] = []byte("exact captured delivery")
			}
			if test.foreignReceipt {
				v.p.Navigation.Resources[0].NativeInput = "foreign"
			}
			v.reference("owned prototype", "/p/demo/sha256-pinned/html/index.html", test.reference, "href", "a", true)
			if test.wantIssue == "" {
				if len(v.report.Issues) != 0 || v.report.ParsedReads != 1 {
					t.Fatal(v.report)
				}
			} else if len(v.report.Issues) != 1 || v.report.Issues[0].Code != test.wantIssue {
				t.Fatalf("wanted %s: %+v", test.wantIssue, v.report)
			}
		})
	}
}
