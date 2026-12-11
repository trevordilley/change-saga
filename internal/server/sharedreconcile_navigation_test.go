package server

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

func TestSharedReconcileNavigationRootsPrecedeUnrelatedAnnotations(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	// Include a real story/criterion owner, then stop after its independent
	// criterion shell rather than traversing/rendering a whole site.
	storyDir := filepath.Join(a.root, "___features", "core.feature", "___requirements", "stories", "navigation.story")
	writeServerFile(t, filepath.Join(storyDir, "story.json"), `{"$schema":"https://changesaga.dev/schema/v3/story.schema.json","version":3,"id":"navigation","created_at":"2026-08-21T12:00:00Z"}`)
	writeServerFile(t, filepath.Join(storyDir, "revisions", "r1.json"), `{"$schema":"https://changesaga.dev/schema/v3/story-revision.schema.json","version":3,"id":"r1","story":"urn:change-saga:capture:story:navigation","parents":[],"title":"Navigation story","statement":"Native story","priority":"must","personas":[],"citations":[],"acceptance_criteria":[{"id":"media","statement":"Criterion independently usable"}],"created_at":"2026-08-21T12:00:00Z"}`)
	writeServerFile(t, filepath.Join(storyDir, "events", "e1.json"), `{"$schema":"https://changesaga.dev/schema/v3/story-event.schema.json","version":3,"id":"e1","story":"urn:change-saga:capture:story:navigation","parents":[],"state":"proposed","created_at":"2026-08-21T12:00:00Z"}`)
	serverGit(t, a.sourceDir, "add", ".")
	serverGit(t, a.sourceDir, "commit", "-qm", "Native criterion navigation")
	selection := watchObserved(t, a)
	err := ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		facts, err := captureSelectedNativeFacts(ctx, selected)
		if err != nil {
			return err
		}
		if err = bindSelectedNativeFacts(&selected, &facts); err != nil {
			return err
		}
		return withSelectedNativeCatalog(ctx, selected, facts, func(ctx context.Context, p SurfaceProducer, c ReadSurfaceCatalog) error {
			n := p.(*selectedNativeCatalog)
			if len(n.navigationRoots) < 3 {
				return fmt.Errorf("no actual feature navigation root")
			}
			root := n.navigationRoots[2]
			for i, kind := range []DirectoryDetailKind{DirectoryFeature, DirectoryStory, DirectoryCriterion} {
				args := n.navigationRoots[i].CanonicalArgs.(ProductPageArgs)
				if args.Kind != kind {
					return fmt.Errorf("native hierarchy order %d: %v", i, args)
				}
			}
			expected, _ := root.canonical()
			if root.Kind != SurfaceProductPage {
				return fmt.Errorf("navigation root has no native product owner")
			}
			visited := false
			sentinel := fmt.Errorf("root observed")
			err := c.EnumerateReadSurfaces(ctx, selected.View, func(surface CatalogSurface) error {
				if surface.Request.Kind == SurfacePageShell && surface.Request.LogicalPath == root.LogicalPath {
					shell := surface.Request.CanonicalArgs.(PageShellArgs)
					key, _ := shell.Page.canonical()
					if string(key) != string(expected) {
						return fmt.Errorf("root selector changed")
					}
					spec, e := p.DescribeSurface(ctx, selected.View, surface.Request)
					if e != nil {
						return e
					}
					result, e := (SurfacePreparer{Producer: p}).PrepareSurface(ctx, spec)
					if e != nil {
						return e
					}
					if result.Completion != SurfaceCompleted || !strings.Contains(result.MediaType, "text/html") {
						return fmt.Errorf("root did not prepare independently")
					}
					visited = true
					return sentinel
				}
				if surface.Request.Kind == SurfaceDeprecationRead {
					return fmt.Errorf("annotation traversal preceded independent navigation")
				}
				return nil
			})
			if !visited || err != sentinel {
				return fmt.Errorf("independent root missing: %v", err)
			}
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSharedNavigationDeliveryRetryKeepsPassBound(t *testing.T) {
	r := &sharedReconcileState{}
	r.begin(fragmentcache.ContextKey("selected"))
	req := PageShellRequest(ProductPageRequest(ProductPageArgs{Kind: DirectoryCriterion, ID: "story", CriterionID: "media"}), RepresentationFull, PageStaticReadOnly)
	if !sharedProductNavigationRequest(req) {
		t.Fatal("criterion is not an independent delivery root")
	}
	id, _ := req.canonical()
	due, err := r.dueDelivery(string(id))
	if !due || err != nil {
		t.Fatal(due, err)
	}
	r.complete(string(id), true, true, ErrSurfaceNotCompleted)
	if r.attemptCount() != 1 {
		t.Fatal("navigation did not use the normal pass budget")
	}
	r.now = func() time.Time { return time.Now().Add(time.Hour) }
	due, err = r.dueDelivery(string(id))
	if !due || err != nil {
		t.Fatal("same-sweep delivery cannot recover", due, err)
	}
	if r.attemptCount() != 2 {
		t.Fatal("retry bypassed the normal pass budget")
	}
}
