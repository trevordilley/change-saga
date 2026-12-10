package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestSharedHostedRuntimeNativeOutcomes(t *testing.T) {
	root, repo := technicalFixture(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/a.git")
	technicalPreparedEssay(t, root)
	writeServerFile(t, filepath.Join(serverFeatureDir(root), "alpha.chapter", "chapter.json"), `{"version":2,"id":"alpha","title":"Alpha"}`)
	writeServerFile(t, filepath.Join(serverFeatureDir(root), "alpha.chapter", "detail.md"), "Actual native alias.\n")
	commitServerDocumentation(t, root)
	err := ReadSelectedSnapshot(t.Context(), technicalPreparedSelection(root), func(ctx context.Context, selected SelectedSnapshot) error {
		document, validation, err := saga.LoadNarrative(selected.SagaRoot)
		if err != nil || !validation.Valid {
			t.Fatalf("native document: %v %v", err, validation)
		}
		store, err := fragmentcache.Open(t.TempDir(), selected.View.Owner)
		if err != nil {
			return err
		}
		client := newHostedPublishClient()
		native := &selectedNativeCatalog{capture: &staticCapture{selected: selected, document: document}}
		runtime, err := newSharedHostedRuntime(ctx, selected.View, native, SurfacePreparer{Store: store}, fragmentcache.SharedOptions{UploadBucket: "test-bucket"}, client)
		if err != nil {
			return err
		}
		if err = runtime.anchors(ctx); err != nil {
			return err
		}
		history := NewSelectedHistorySurfaceProducer(selected, document, serverTemplate(t), nil)
		spec, err := describeStaticNative(ctx, selected.View, history, ChangeSurfaceRequest())
		if err != nil {
			return err
		}
		if err = runtime.observingAbsence(ctx, spec); err != nil {
			return err
		}
		if _, exists := store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer); exists {
			t.Fatal("runtime manufactured a descriptor for native observing absence")
		}
		record := recordLinkPrefix + url.PathEscape("urn:change-saga:"+document.Manifest.ID+":feature:"+document.Features[0].ID)
		body := []byte(`<a href="` + record + `?view=saga#saved">Record</a><a href="/chapters/alpha">Chapter</a><template><a href="/chapters/absent">Inert</a></template><a href="https://elsewhere.test/chapters/absent">External</a>`)
		if err = runtime.aliases(ctx, PrepareResult{SurfaceResponse: SurfaceResponse{Body: body, MediaType: "text/html; charset=utf-8"}}); err != nil {
			return err
		}
		kinds := map[string]int{}
		for key, object := range client.objects {
			if !strings.Contains(key, "/outcomes/") {
				continue
			}
			var outcome SharedHostedNativeOutcome
			if err = json.Unmarshal(object.body, &outcome); err != nil {
				return err
			}
			kinds[outcome.Kind]++
			if outcome.Redirect != nil {
				path, entry, err := sharedHostedEntryBytes(runtime.projection, StaticRequest{Path: outcome.Redirect.Path, Representation: RepresentationFull})
				if err != nil {
					return err
				}
				entryKey, _ := sharedHostedRuntimeKey(path)
				if !bytes.Equal(client.objects[entryKey].body, entry) {
					t.Fatal("actual emitted native alias is not directly browsable", outcome.Redirect.Path)
				}
			}
		}
		if kinds["anchors"] != 1 || kinds["observing-absence"] != 1 || kinds["redirect"] != 2 {
			t.Fatal("runtime omitted native outcome or traversed inert/external links", kinds)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
