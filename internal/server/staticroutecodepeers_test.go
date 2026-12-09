package server

import (
	"bytes"
	"context"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

func TestStaticRouteCodeWrapperDeclaresNativeDeprecationReads(t *testing.T) {
	f := newServerReviewFixture(t)
	for _, name := range []string{"deleted.txt", "before-name.txt"} {
		writeServerFile(t, filepath.Join(f.repo, name), name+"\n")
	}
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Native wrapper base")
	base := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	serverGit(t, f.repo, "rm", "deleted.txt")
	serverGit(t, f.repo, "mv", "before-name.txt", "after-name.txt")
	serverGit(t, f.repo, "commit", "-qm", "Native deleted and renamed wrappers")
	head := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	selection := SnapshotSelection{SagaRoot: f.root, SourceRepository: f.repo, SagaRevision: head, SourceRevision: head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}, Comparison: &SelectedRange{Base: base, Head: head, Exact: true}, ReviewRanges: []SelectedRange{{ID: "pr-7", Base: base, Head: head, Exact: true}}}
	native := &app{root: f.root, sourceDir: f.repo, template: serverTemplate(t)}
	err := ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		document := mustSelectedDocument(t, selected.SagaRoot)
		capture := staticCapture{document: document, selected: selected, registry: NewStaticRouteRegistry(), deprecationInputs: &DeprecationReadDataset{}, deprecationCaptured: map[string]bool{}}
		producer := ComparisonSurfaceProducer{Document: document, SourceRoot: selected.SourceRoot, Template: serverTemplate(t)}
		for _, route := range []string{"/api/code", "/reviews/pr-7/code"} {
			for _, args := range []ComparisonArgs{{File: "deleted.txt"}, {File: "after-name.txt"}, {Ref: base + ":before-name.txt"}} {
				request := ComparisonSurfaceRequest(route, args)
				spec, err := producer.DescribeSurface(ctx, selected.View, request)
				if err != nil {
					return err
				}
				spec, err = capture.withPeerReads(ctx, spec)
				if err != nil {
					return err
				}
				input := spec.OwnedInputs.(ComparisonSurfaceInputs)
				expected := fileLocation(input.Catalog.BaseOID, input.Catalog.HeadOID, input.SelectedPath, false)
				var dependency SurfaceRequest
				found := false
				for _, read := range spec.Dependencies {
					if args, ok := read.CanonicalArgs.(DeprecationReadArgs); ok && args.Reference == expected && args.Compact {
						dependency = read
						found = true
					}
				}
				if !found {
					t.Fatalf("native selected wrapper omitted exact owned deprecation read: %s %s", route, expected)
				}
				ready, err := (SurfacePreparer{Producer: producer}).PrepareSurface(ctx, spec)
				if err != nil {
					return err
				}
				if !bytes.Contains(ready.Body, []byte("ref="+url.QueryEscape(expected))) {
					t.Fatalf("declared selector differs from emitted native wrapper: %s", expected)
				}
				logical, err := NativeStaticRequest(dependency)
				if err != nil {
					return err
				}
				resolved, err := capture.registry.Resolve(logical)
				if err != nil {
					return err
				}
				owned, err := capture.registry.DescribeSurface(ctx, selected.View, resolved)
				if err != nil {
					return err
				}
				dep, err := (SurfacePreparer{Producer: capture.registry}).PrepareSurface(ctx, owned)
				if err != nil {
					return err
				}
				baseline := nativeDeprecationResponse(t, native, dependency.CanonicalArgs.(DeprecationReadArgs))
				if dep.Status != baseline.Code || !bytes.Equal(dep.Body, baseline.Body.Bytes()) {
					t.Fatalf("native wrapper peer body differs %s: %d/%d", expected, dep.Status, baseline.Code)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
