package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"golang.org/x/net/html"
)

func TestSharedReconcileDeckSlideDeprecationsBeforeHomeProse(t *testing.T) {
	for _, holdKind := range []SurfaceKind{SurfaceNarrative, SurfaceHistory} {
		t.Run(string(holdKind), func(t *testing.T) {
			selection, repo, _ := sharedDecksFixture(t)
			document := mustSelectedDocument(t, selection.SagaRoot)
			wantedTargets := map[string]bool{}
			for _, deck := range document.DocumentationDecks() {
				wantedTargets[deck.Target] = true
				for _, slide := range deck.Slides {
					wantedTargets[slide.Target] = true
				}
			}
			targets := requirements.DeprecationTargets{Root: selection.SagaRoot, SagaID: document.Manifest.ID}
			pin, err := targets.Pin(document.Decks[0].Slides[0].Target, "")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = requirements.AddDeprecation(selection.SagaRoot, document.Manifest.ID, requirements.AddDeprecationInput{ID: "retired-slide", RevisionID: "r1", EventID: "active", DeprecationDefinition: requirements.DeprecationDefinition{Scope: "content", Reason: "Use the current slide.", Target: pin}}); err != nil {
				t.Fatal(err)
			}
			for _, part := range []struct{ dir, id string }{{applayout.OverviewPitch, "pitch"}, {applayout.OverviewDescription, "description"}} {
				dir := filepath.Join(selection.SagaRoot, applayout.OverviewDir, part.dir)
				writeServerFile(t, filepath.Join(dir, "fragment.json"), fmt.Sprintf(`{"version":2,"id":%q,"title":%q,"media_type":"text/markdown","entrypoint":"content.md"}`, part.id, part.id))
				writeServerFile(t, filepath.Join(dir, "content.md"), "Actual native HOME prose.\n")
			}
			serverGit(t, repo, "add", ".")
			serverGit(t, repo, "commit", "-qm", "Actual native slide deprecation and HOME lazy prose")
			selection.SagaRevision = strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
			selection.SourceRevision = selection.SagaRevision
			owner := &app{root: selection.SagaRoot, sourceDir: repo, template: serverTemplate(t)}
			native := httptest.NewRecorder()
			newMux(owner).ServeHTTP(native, httptest.NewRequest(http.MethodGet, "/decks", nil))
			if native.Code != 200 {
				t.Fatal(native.Code)
			}
			tree, err := html.Parse(bytes.NewReader(native.Body.Bytes()))
			if err != nil {
				t.Fatal(err)
			}
			expected := map[string]*httptest.ResponseRecorder{}
			requests := map[string]SurfaceRequest{}
			var walk func(*html.Node)
			walk = func(node *html.Node) {
				if node.Type == html.ElementNode {
					href := ""
					loader := false
					for _, a := range node.Attr {
						if a.Key == "hx-get" {
							href = a.Val
						}
						if a.Key == "data-deprecation-load" {
							loader = true
						}
					}
					if loader {
						u, e := url.Parse(href)
						if e != nil {
							t.Fatal(e)
						}
						if u.Path == "/api/deprecations" && wantedTargets[u.Query().Get("target")] {
							if u.Query().Get("compact") != "1" || u.Query().Get("children") != "1" {
								t.Fatal("native template deprecation semantics changed", href)
							}
							r, e := DeprecationReadRequestFromQuery(u.Query())
							if e != nil {
								t.Fatal(e)
							}
							id, e := r.canonical()
							if e != nil {
								t.Fatal(e)
							}
							requests[string(id)] = r
							expected[string(id)] = nativeDeprecationResponse(t, owner, r.CanonicalArgs.(DeprecationReadArgs))
						}
					}
				}
				for child := node.FirstChild; child != nil; child = child.NextSibling {
					walk(child)
				}
			}
			walk(tree)
			if len(expected) != len(wantedTargets) || len(expected) != 2 {
				t.Fatalf("actual deck/slide compact selectors missing: %d/%d", len(expected), len(wantedTargets))
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			completed := map[string]bool{}
			held, home, decks := false, false, false
			assetCount := 0
			err = ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, selected SelectedSnapshot) error {
				facts, e := captureSelectedNativeFacts(ctx, selected)
				if e != nil {
					return e
				}
				if e = bindSelectedNativeFacts(&selected, &facts); e != nil {
					return e
				}
				store, e := fragmentcache.Open(t.TempDir(), selected.View.Owner)
				if e != nil {
					return e
				}
				key, e := selected.View.Snapshot.Key()
				if e != nil {
					return e
				}
				targets := map[string]bool{saga.FragmentTarget(document.Manifest.ID, "pitch"): true, saga.FragmentTarget(document.Manifest.ID, "description"): true}
				return withSelectedNativeCatalog(ctx, selected, facts, func(ctx context.Context, producer SurfaceProducer, catalog ReadSurfaceCatalog) error {
					n := producer.(*selectedNativeCatalog)
					for i, family := range n.families {
						if !staticKindIn(holdKind, family.Kinds) {
							continue
						}
						original := family.Producer
						if prose, ok := original.(NarrativeSurfaceProducer); ok {
							n.families[i].Catalog = prose
						}
						n.families[i].Producer = sharedDecksOrderingOwner{SurfaceProducer: original, before: func(ctx context.Context, r SurfaceRequest) error {
							target := ""
							switch args := r.CanonicalArgs.(type) {
							case NarrativeArgs:
								target = args.Target
							case HistoryArgs:
								target = args.Target
							}
							if r.Kind == holdKind && targets[target] {
								held = true
								cancel()
								return ctx.Err()
							}
							return ctx.Err()
						}}
					}
					p := SurfacePreparer{Producer: producer, Store: store}
					client := newHostedPublishClient()
					runtime, e := newSharedHostedRuntime(ctx, selected.View, n, p, fragmentcache.SharedOptions{UploadBucket: "test-bucket"}, client)
					if e != nil {
						return e
					}
					return catalog.EnumerateReadSurfaces(ctx, selected.View, func(surface CatalogSurface) error {
						r := surface.Request
						isHome := r.Kind == SurfacePageShell && r.LogicalPath == "/" && r.Representation == RepresentationFull
						if !isHome && r.LogicalPath != "/decks" && r.Kind != SurfaceAsset && r.Kind != SurfaceVisual && r.Kind != SurfaceDeprecationRead {
							return nil
						}
						spec, e := producer.DescribeSurface(ctx, selected.View, r)
						if e != nil {
							return e
						}
						checkCtx, done := p.withSurfaceInputs(ctx)
						if e = selectedNativeChecks(checkCtx, spec); e != nil {
							return e
						}
						checks, e := done()
						if e != nil {
							return e
						}
						result, e := p.PrepareSurface(ctx, spec)
						if e != nil {
							return e
						}
						result.preparedInputs = append(checks, result.preparedInputs...)
						if _, e = p.EnsurePersist(ctx, key, result); e != nil {
							return e
						}
						if isHome {
							home = true
						}
						if r.Kind == SurfaceAsset || r.Kind == SurfaceVisual {
							if strings.HasPrefix(r.LogicalPath, "/f/") {
								if len(completed) != len(expected) {
									return fmt.Errorf("deferred visual preceded exact native deprecation Ready receipts")
								}
								assetCount++
							}
							return nil
						}
						if r.LogicalPath == "/decks" {
							decks = true
							if !home || !bytes.Equal(result.Body, native.Body.Bytes()) {
								return fmt.Errorf("early deck native body/order changed")
							}
							input := spec.OwnedInputs.(staticNativeInputs)
							strict, e := captureStaticDeck(ctx, selected, mustSelectedDocument(t, selected.SagaRoot), input.DeckContent)
							if e != nil {
								return e
							}
							if strict.InputFingerprint != spec.InputFingerprint || strict.Renderer != spec.Renderer {
								return fmt.Errorf("peer dependencies changed native deck key/renderer")
							}
							found := map[string]bool{}
							for _, read := range spec.Dependencies {
								id, e := read.canonical()
								if e != nil {
									return e
								}
								if _, ok := expected[string(id)]; ok {
									found[string(id)] = true
								}
							}
							if len(found) != len(expected) {
								return fmt.Errorf("native deck peer metadata omitted exact template slide/deck selectors: %d/%d", len(found), len(expected))
							}
							if e = runtime.unitReady(ctx, selected.View, spec, result); e != nil {
								return e
							}
							return nil
						}
						if r.Kind != SurfaceDeprecationRead {
							return nil
						}
						id, e := r.canonical()
						if e != nil {
							return e
						}
						if response, ok := expected[string(id)]; ok {
							if assetCount != 0 || !home || !decks {
								return fmt.Errorf("native deprecation peer was delayed behind unrelated deferred assets")
							}
							assertNativeDeprecationResponse(t, result.SurfaceResponse, response)
							if len(result.Body) == 0 {
								return fmt.Errorf("actual recorded deprecation produced fake empty body")
							}
							if _, ok := store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer); !ok {
								return fmt.Errorf("deprecation missing normal-store receipt")
							}
							if e = runtime.unitReady(ctx, selected.View, spec, result); e != nil {
								return fmt.Errorf("peer Ready %s: %w", r.LogicalPath, e)
							}
							declaration, e := runtime.declaration(ctx, r)
							if e != nil {
								return e
							}
							receipt, e := sharedHostedRuntimeKey(declaration.Declaration.Route.ReceiptURL)
							if e != nil {
								return e
							}
							object, ok := client.objects[receipt]
							if !ok {
								return fmt.Errorf("exact native peer has no Ready receipt")
							}
							var ready SharedHostedReadyReceipt
							if e = json.Unmarshal(object.body, &ready); e != nil {
								return e
							}
							found := false
							for _, entry := range ready.Entries {
								if entry.Key == ready.Key {
									path, e := sharedHostedRuntimeKey(entry.ObjectURL)
									if e != nil {
										return e
									}
									raw, ok := client.objects[path]
									if !ok || !bytes.Equal(raw.body, result.Body) || entry.ExpectedInput != spec.InputFingerprint || entry.Descriptor.Output != result.OutputDigest || entry.Response.Status != response.Code || entry.Response.MediaType != response.Header().Get("Content-Type") {
										return fmt.Errorf("Ready peer changed native response/key")
									}
									found = true
								}
							}
							if !found {
								return fmt.Errorf("Ready omitted exact peer")
							}
							completed[string(id)] = true
						}
						return nil
					})
				})
			})
			if !held || !errors.Is(err, context.Canceled) {
				t.Fatal("did not reach held native HOME prose/history", held, err)
			}
			if !home || !decks || assetCount == 0 || len(completed) != len(requests) {
				t.Fatalf("HOME %s recursion starved native deck/slide deprecation Ready: home=%v decks=%v assets=%d complete=%d/%d", holdKind, home, decks, assetCount, len(completed), len(requests))
			}
			t.Logf("actual template deck+slide compact/children selectors=%d: native bytes/status/headers/input/output/store/Ready exact before %d deferred assets and held HOME %s; cancellation retained", len(completed), assetCount, holdKind)
		})
	}
}

func TestStaticRouteDeprecationBatchPreservesNativeSelectors(t *testing.T) {
	selection, _, _ := sharedDecksFixture(t)
	err := ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		document := mustSelectedDocument(t, selected.SagaRoot)
		deck := document.DocumentationDecks()[0]
		args := []DeprecationReadArgs{
			{Target: deck.Target, Compact: true, Children: true},
			{Target: deck.Slides[0].Target, Compact: true, Children: true},
			{Target: deck.Target, Compact: true, Children: true},
		}
		capture := &staticCapture{document: document, selected: selected, registry: NewStaticRouteRegistry(), deprecationInputs: &DeprecationReadDataset{}, deprecationCaptured: map[string]bool{}}
		requests, err := capture.ensureDeprecations(ctx, args)
		if err != nil {
			return err
		}
		if len(requests) != len(args) {
			return fmt.Errorf("batch changed requested selector multiplicity")
		}
		for index, arg := range args {
			independent, err := CaptureSelectedDeprecationReads(ctx, selected, document, []DeprecationReadArgs{arg})
			if err != nil {
				return err
			}
			want, _ := DeprecationReadRequest(arg).canonical()
			got, _ := requests[index].canonical()
			if !bytes.Equal(got, want) {
				return fmt.Errorf("batch reordered native request")
			}
			// Compare compact and automatically expanded full-detail inputs to
			// the same native capture API called independently for each selector.
			for _, row := range independent.reads {
				want, err := independent.DescribeSurface(ctx, selected.View, row.Request)
				if err != nil {
					return err
				}
				got, err := capture.registry.DescribeSurface(ctx, selected.View, row.Request)
				if err != nil {
					return err
				}
				if got.InputFingerprint != want.InputFingerprint || got.Renderer != want.Renderer || got.Surface != want.Surface {
					return fmt.Errorf("batch changed native compact/detail identity")
				}
			}
		}
		before := len(capture.deprecationInputs.reads)
		if _, err := capture.ensureDeprecations(ctx, args); err != nil {
			return err
		}
		if len(capture.deprecationInputs.reads) != before {
			return fmt.Errorf("batch duplicated already captured native reads")
		}
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := capture.ensureDeprecations(canceled, args); !errors.Is(err, context.Canceled) {
			return fmt.Errorf("captured batch ignored cancellation: %w", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
