package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/testfixture"
)

func TestSharedReconcilePrimaryShellVariantsNativeParity(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	addServerPlan(t, a.root, "work")
	addServerTask(t, a.root, "work", "first", "urn:change-saga:"+serverSagaID(t, a.root)+":story:missing")
	serverGit(t, a.sourceDir, "add", ".")
	serverGit(t, a.sourceDir, "commit", "-qm", "Primary shell variants")
	selection, err := resolveSelectedNativeSelection(t.Context(), watchObserved(t, a))
	if err != nil {
		t.Fatal(err)
	}
	matched := map[SurfaceKind]map[Representation]bool{}
	err = ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		facts, err := captureSelectedNativeFacts(ctx, selected)
		if err != nil {
			return err
		}
		if err = bindSelectedNativeFacts(&selected, &facts); err != nil {
			return err
		}
		directories, err := CaptureSelectedDirectories(ctx, selected, facts.Newness)
		if err != nil {
			return err
		}
		products, err := CaptureSelectedProductPages(ctx, selected, directories, facts.RelatedReviews)
		if err != nil {
			return err
		}
		plans, err := CaptureSelectedPlans(ctx, selected, facts.PlanComparisons...)
		if err != nil {
			return err
		}
		return withSelectedNativeCatalog(ctx, selected, facts, func(ctx context.Context, producer SurfaceProducer, catalog ReadSurfaceCatalog) error {
			return catalog.EnumerateReadSurfaces(ctx, selected.View, func(surface CatalogSurface) error {
				if sharedNativePrimaryPage(surface.Request) {
					return fmt.Errorf("raw primary Core became a competing public alias")
				}
				args, ok := surface.Request.CanonicalArgs.(PageShellArgs)
				if !ok {
					return nil
				}
				kind := args.Page.Kind
				if kind != SurfacePlanPage && kind != SurfaceProductPage {
					return nil
				}
				if kind == SurfacePlanPage && args.Page.LogicalPath != "/plans/work/tasks/first" {
					return nil
				}
				if matched[kind] == nil {
					matched[kind] = map[Representation]bool{}
				}
				if matched[kind][surface.Request.Representation] {
					return nil
				}
				shell, err := facts.Shell(ctx, selected.View, args.Page)
				if err != nil {
					return err
				}
				var baseline SurfaceProducer
				if kind == SurfacePlanPage {
					baseline = plans.PageProducer(shell)
				} else {
					baseline = products.PageProducer(shell)
				}
				want, err := baseline.DescribeSurface(ctx, selected.View, surface.Request)
				if err != nil {
					return err
				}
				actual, err := producer.DescribeSurface(ctx, selected.View, surface.Request)
				if err != nil {
					return err
				}
				if args.Capability != PageStaticReadOnly || want.InputFingerprint != actual.InputFingerprint || want.Renderer != actual.Renderer {
					return fmt.Errorf("native shell inputs/renderer differ: %s", surface.Request.LogicalPath)
				}
				ready, err := (SurfacePreparer{Producer: producer}).PrepareSurface(ctx, actual)
				if err != nil {
					return err
				}
				native, err := (SurfacePreparer{Producer: baseline}).PrepareSurface(ctx, want)
				if err != nil {
					return err
				}
				if !bytes.Equal(ready.Body, native.Body) || ready.Status != native.Status || ready.MediaType != native.MediaType || !reflect.DeepEqual(ready.Headers, native.Headers) {
					return fmt.Errorf("native shell response differs: %s %s", actual.LogicalPath, actual.Representation)
				}
				// Compare Full and both HX responses with the ordinary native HTTP
				// compositor as well, independently of PageShellProducer.RenderSurface.
				if actual.Representation != RepresentationCore {
					input := want.OwnedInputs.(pageShellInputs)
					if err := json.Unmarshal(input.shell, &shell); err != nil {
						return err
					}
					page, err := input.content.pageContent(ctx, PageStaticReadOnly)
					if err != nil {
						return err
					}
					shell.apply(page)
					req := httptest.NewRequest("GET", actual.LogicalPath, nil)
					if actual.Representation != RepresentationFull {
						req.Header.Set("HX-Request", "true")
						req.Header.Set("HX-Target", "page")
						if actual.Representation == RepresentationHXKeptShell {
							req.Header.Set("X-Saga-Shell", shell.ShellVersion)
						}
					}
					response := httptest.NewRecorder()
					nativeRange := gitdiff.Range{}
					if shell.Comparing {
						nativeRange.Against = "HEAD"
					}
					nativeTemplate, err := newPageTemplateFor(nativeRange)
					if err != nil {
						return err
					}
					(&app{template: nativeTemplate}).renderPage(response, req, page, "failure")
					if !bytes.Equal(ready.Body, response.Body.Bytes()) || response.Code != ready.Status {
						return fmt.Errorf("ordinary native compositor differs: %s %s", actual.LogicalPath, actual.Representation)
					}
				}
				matched[kind][actual.Representation] = true
				return nil
			})
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []SurfaceKind{SurfaceProductPage, SurfacePlanPage} {
		if len(matched[kind]) != 4 {
			t.Fatalf("missing native variants for %s: %v", kind, matched[kind])
		}
	}
}

func TestSharedReconcileInspectorSelectedDemandParityAndCleanup(t *testing.T) {
	root, repo := technicalFixture(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/a.git")
	pins, err := testfixture.WriteERDWhiteboardFixture(t.Context(), root, repo)
	if err != nil {
		t.Fatal(err)
	}
	inventory, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	ref := inventory.Find("urn:change-saga:test:component:reader").CurrentRevision.Code[0].Reference
	pin := pins["cloud-record"]
	board := inspectorTestBoard(t, root, "actions", ref, &pin)
	commitServerDocumentation(t, root)
	requests := []SurfaceRequest{
		TechnicalInspectorRequest("/api/documentation", TechnicalInspectorArgs{Target: pin.Target, ContentDigest: pin.Revision}),
		TechnicalInspectorRequest("/api/diagram-annotation", TechnicalInspectorArgs{Target: pin.Target, ContentDigest: pin.Revision}),
		TechnicalInspectorRequest("/api/whiteboard-element", TechnicalInspectorArgs{Board: "actions", ContentDigest: whiteboardContentDigest(*board), Element: "owner"}),
		TechnicalInspectorRequest("/api/whiteboard-element", TechnicalInspectorArgs{Board: "actions", ContentDigest: whiteboardContentDigest(*board), Element: "owner", Panel: "code"}),
		TechnicalInspectorRequest("/api/documentation", TechnicalInspectorArgs{Target: "urn:change-saga:test:system:flags", ContentDigest: currentServerPin(t, root, "urn:change-saga:test:system:flags"), Interaction: "read"}),
	}
	var detached []SurfaceSpec
	var expected []SurfaceResponse
	var borrowed string
	err = ReadSelectedSnapshot(t.Context(), technicalPreparedSelection(root), func(ctx context.Context, selected SelectedSnapshot) error {
		borrowed = selected.SagaRoot
		eager, err := CaptureSelectedTechnicalInspectors(ctx, selected)
		if err != nil {
			return err
		}
		facts, err := captureSelectedNativeFacts(ctx, selected)
		if err != nil {
			return err
		}
		if err = bindSelectedNativeFacts(&selected, &facts); err != nil {
			return err
		}
		return withSelectedNativeCatalog(ctx, selected, facts, func(ctx context.Context, p SurfaceProducer, _ ReadSurfaceCatalog) error {
			n := p.(*selectedNativeCatalog)
			// The normal runtime initializes native family owners before visits.
			for _, family := range n.families {
				for _, kind := range family.Kinds {
					n.capture.owners[kind] = family
				}
			}
			for _, request := range requests {
				if err := n.acquireRequest(ctx, request); err != nil {
					return err
				}
				if n.inspectors != nil {
					return fmt.Errorf("one request acquired the entire inspector catalog")
				}
				key, err := request.canonical()
				if err != nil {
					return err
				}
				if err := n.registerExpectedInputs(ctx, request, string(key)); err != nil {
					return err
				}
				got, err := n.inspectorProducer.DescribeSurface(ctx, selected.View, request)
				if err != nil {
					return err
				}
				want, err := eager.Producer().DescribeSurface(ctx, selected.View, request)
				if err != nil {
					return err
				}
				actualInputs, _ := got.OwnedInputs.canonicalSurfaceInputs()
				expectedInputs, _ := want.OwnedInputs.canonicalSurfaceInputs()
				if got.InputFingerprint != want.InputFingerprint || got.Renderer != want.Renderer || !reflect.DeepEqual(actualInputs, expectedInputs) || !reflect.DeepEqual(got.Dependencies, want.Dependencies) {
					return fmt.Errorf("selected inspector ownership differs: %s", inspectorHref(request))
				}
				body, err := eager.Producer().RenderSurface(ctx, want)
				if err != nil {
					return err
				}
				detached = append(detached, got)
				expected = append(expected, body)
			}
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(borrowed); !os.IsNotExist(err) {
		t.Fatal("selected source tree survived callback", err)
	}
	moved := repo + "-offline"
	if err := os.Rename(repo, moved); err != nil {
		t.Fatal(err)
	}
	defer os.Rename(moved, repo)
	for i, spec := range detached {
		raw, _ := json.Marshal(spec.OwnedInputs)
		if bytes.Contains(raw, []byte(repo)) || bytes.Contains(raw, []byte(borrowed)) {
			t.Fatal("source handle escaped owned inputs")
		}
		got, err := (TechnicalInspectorSurfaceProducer{Template: serverTemplate(t)}).RenderSurface(t.Context(), spec)
		if err != nil || !reflect.DeepEqual(got, expected[i]) {
			t.Fatalf("detached native inspector response differs: %s %v", inspectorHref(spec.SurfaceRequest), err)
		}
	}
}

// Denial is at the actual fake SDK context-entry PUT, after object/descriptor
// acceptance. It exercises the same immutable transaction as a real origin.
type sharedEssayDeniedS3 struct {
	*watchS3
	denied  string
	deny    bool
	denials int
}

func (s *sharedEssayDeniedS3) PutObject(ctx context.Context, in *s3.PutObjectInput, options ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	if s.deny && aws.ToString(in.Key) == s.denied {
		s.denials++
		return nil, watchHTTPError(403)
	}
	return s.watchS3.PutObject(ctx, in, options...)
}

func TestSharedReconcilePrivateEssayOriginRetryAfterParentHit(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	addServerPlan(t, a.root, "work")
	addServerTask(t, a.root, "work", "first", "urn:change-saga:"+serverSagaID(t, a.root)+":story:missing")
	writeServerFile(t, filepath.Join(saga.PlanDir(a.root, "work"), saga.PlanTasksDir, "first"+saga.TaskSuffix, saga.TaskEssayName), "# Native essay\n\nRetry this **private unit**.")
	addServerTask(t, a.root, "work", "second", "urn:change-saga:"+serverSagaID(t, a.root)+":story:missing")
	writeServerFile(t, filepath.Join(saga.PlanDir(a.root, "work"), saga.PlanTasksDir, "second"+saga.TaskSuffix, saga.TaskEssayName), "Independent cold essay.")
	serverGit(t, a.sourceDir, "add", ".")
	serverGit(t, a.sourceDir, "commit", "-qm", "Private essay publication")
	remote := &sharedEssayDeniedS3{watchS3: newWatchS3(), deny: true}
	var child fragmentcache.Descriptor
	var contextKey fragmentcache.ContextKey
	var childBody []byte
	parents, privateAliases := 0, 0
	coldSiblingEntry := ""
	a.sharedWatch = &sharedWatchHooks{
		selectSurface: func(_ context.Context, _ CapturedViewContext, s CatalogSurface) error {
			if s.Request.Kind == surfacePlanTaskEssay {
				privateAliases++
			}
			return nil
		},
		publish: func(ctx context.Context, c fragmentcache.SnapshotContext, d fragmentcache.Descriptor, b []byte) error {
			key, err := c.Key()
			if err != nil {
				return err
			}
			if strings.Contains(d.Surface.Target, `"Kind":"plan-task-essay"`) && strings.Contains(d.Surface.Target, `"Task":"first"`) {
				child = d
				contextKey = key
				childBody = append([]byte(nil), b...)
				remote.denied, _ = fragmentcache.SharedEntryKey(key, d.Surface)
			}
			if strings.Contains(d.Surface.Target, `"Kind":"plan-task-essay"`) && strings.Contains(d.Surface.Target, `"Task":"second"`) {
				coldSiblingEntry, _ = fragmentcache.SharedEntryKey(key, d.Surface)
			}
			unit, err := fragmentcache.NewSharedPublishUnit(c, d, b)
			if err != nil {
				return err
			}
			return unit.Publish(ctx, a.shared, remote)
		},
		unitReady: func(_ context.Context, _ CapturedViewContext, spec SurfaceSpec, _ PrepareResult) error {
			if spec.Kind == surfacePlanTaskEssay {
				privateAliases++
			}
			if spec.Kind == SurfacePageShell && sharedTestPage(spec.SurfaceRequest).Kind == SurfacePlanPage {
				parents++
			}
			return nil
		},
	}
	renders := 0
	ctx := context.WithValue(t.Context(), surfaceRenderObserverKey{}, func(event surfaceRenderEvent) {
		if event.Kind == string(SurfacePageShell) {
			renders++
		}
	})
	selection := watchObserved(t, a)
	if err := a.prepareSharedSelection(ctx, selection); err == nil || remote.denials != 1 {
		t.Fatal("private origin denial was lost", err, remote.denials)
	}
	if child.Input == "" || parents == 0 || renders == 0 || privateAliases != 0 {
		t.Fatal("private essay/parent fixture did not exercise native publication", parents, renders, privateAliases)
	}
	remote.mu.Lock()
	_, accepted := remote.objects[remote.denied]
	_, coldSiblingAccepted := remote.objects[coldSiblingEntry]
	remote.mu.Unlock()
	if coldSiblingEntry == "" || !coldSiblingAccepted {
		t.Fatal("failed child blocked independent private essay cold-origin entry")
	}
	if accepted {
		t.Fatal("denied child context entry was invented")
	}
	firstContext, firstInput := contextKey, child.Input
	remote.deny = false
	renders = 0
	if err := a.prepareSharedSelection(ctx, selection); err != nil {
		t.Fatal(err)
	}
	if renders != 0 || contextKey != firstContext || child.Input != firstInput || privateAliases != 0 {
		t.Fatal("retry rerendered parent, changed context or exposed private alias", renders, privateAliases)
	}
	remote.mu.Lock()
	_, accepted = remote.objects[remote.denied]
	remote.mu.Unlock()
	if !accepted {
		t.Fatal("parent hit erased private child retry obligation")
	}
	// A different ordinary local owner reads the exact private descriptor/object.
	cdn := sharedResponseReader(t, time.Second, remote.serve)
	store, err := fragmentcache.Open(t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	var unit planTaskEssayUnit
	err = ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, s SelectedSnapshot) error {
		d, err := CaptureSelectedPlans(ctx, s)
		if err != nil {
			return err
		}
		return visitSharedPlanEssayUnits(ctx, d, func(_ context.Context, spec SurfaceSpec, p SurfaceProducer) error {
			if spec.CanonicalArgs.(planTaskEssayArgs).Task == "first" {
				unit = planTaskEssayUnit{Spec: spec, Producer: p.(planTaskEssayProducer)}
			}
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	misses := 0
	hitCtx := context.WithValue(t.Context(), surfaceRenderObserverKey{}, func(surfaceRenderEvent) { misses++ })
	ready, err := (SurfacePreparer{Producer: unit.Producer, Store: store, Shared: cdn.reader}).PrepareSurface(hitCtx, unit.Spec)
	if err != nil || misses != 0 || !bytes.Equal(ready.Body, childBody) || ready.descriptor.Input != child.Input {
		t.Fatal("ordinary private essay shared hit failed", err, misses)
	}
	if len(cdn.requests()) != 2 {
		t.Fatal("ordinary child hit did not directly address descriptor/object", cdn.requests())
	}
	t.Logf("same-context private entry repaired after parent hit, zero parent misses; descriptor %s", child.Input)
}

func TestSharedReconcileInspectorDemandIgnoresUnrelatedFailedCode(t *testing.T) {
	root, repo := technicalFixture(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/a.git")
	inventory, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	goodTarget := "urn:change-saga:test:component:reader"
	goodPin := currentServerPin(t, root, goodTarget)
	badEvidence := append([]requirements.Evidence{}, inventory.Find(goodTarget).CurrentRevision.Code...)
	badEvidence[0].Reference.Commit = strings.Repeat("f", 40)
	if _, err := requirements.WriteTechnical(root, "test", "component", "broken", "r1", nil, requirements.TechnicalDefinition{Name: "Unavailable unrelated code", Explanation: "Must not gate another selection", Code: badEvidence}, true); err != nil {
		t.Fatal(err)
	}
	badTarget := "urn:change-saga:test:component:broken"
	badPin := currentServerPin(t, root, badTarget)
	commitServerDocumentation(t, root)
	unrelatedAcquisitions := 0
	ctx := context.WithValue(t.Context(), sharedNativeCaptureHooksKey{}, &sharedNativeCaptureHooks{
		product: func(context.Context, SelectedSnapshot, SurfaceRequest, *relatedReviewIndex) (ProductPageContent, error) {
			unrelatedAcquisitions++
			return ProductPageContent{}, fmt.Errorf("unrelated product owner is held")
		},
		technical: func(context.Context, SelectedSnapshot, *technicalNewness) (*TechnicalPageDataset, error) {
			unrelatedAcquisitions++
			return nil, fmt.Errorf("unrelated technical page owner is held")
		},
	})
	err = ReadSelectedSnapshot(ctx, technicalPreparedSelection(root), func(ctx context.Context, selected SelectedSnapshot) error {
		// Strict export keeps its full-family acquisition contract.
		if _, err := CaptureSelectedTechnicalInspectors(ctx, selected); err == nil {
			return fmt.Errorf("fixture did not fail eager unrelated code capture")
		}
		facts, err := captureSelectedNativeFacts(ctx, selected)
		if err != nil {
			return err
		}
		if err = bindSelectedNativeFacts(&selected, &facts); err != nil {
			return err
		}
		return withSelectedNativeCatalog(ctx, selected, facts, func(ctx context.Context, p SurfaceProducer, _ ReadSurfaceCatalog) error {
			n := p.(*selectedNativeCatalog)
			good := TechnicalInspectorRequest("/api/documentation", TechnicalInspectorArgs{Target: goodTarget, ContentDigest: goodPin})
			if err := n.acquireRequest(ctx, good); err != nil {
				return err
			}
			before, err := n.inspectorProducer.DescribeSurface(ctx, selected.View, good)
			if err != nil {
				return fmt.Errorf("unrelated failed code blocked selected inspector: %w", err)
			}
			bad := TechnicalInspectorRequest("/api/documentation", TechnicalInspectorArgs{Target: badTarget, ContentDigest: badPin})
			if _, err := n.inspectorProducer.DescribeSurface(ctx, selected.View, bad); err == nil {
				return fmt.Errorf("selected broken code unexpectedly captured")
			}
			after, err := n.inspectorProducer.DescribeSurface(ctx, selected.View, good)
			if err != nil {
				return err
			}
			if before.InputFingerprint != after.InputFingerprint || n.inspectors != nil {
				return fmt.Errorf("failed inspector poisoned another selection or captured the whole family")
			}
			unknown := TechnicalInspectorRequest("/api/unknown", TechnicalInspectorArgs{})
			_, err = n.inspectorProducer.DescribeSurface(ctx, selected.View, unknown)
			var selection *selectionError
			if !errors.As(err, &selection) || selection.status != 404 {
				return fmt.Errorf("unknown native admission/status changed: %v", err)
			}
			return nil
		})
	})
	if err != nil || unrelatedAcquisitions != 0 {
		t.Fatal("selected inspector acquired an unrelated native owner", err, unrelatedAcquisitions)
	}
}
