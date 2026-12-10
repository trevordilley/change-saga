package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

type subsetConflictBytes struct {
	Key                      string
	Old, Candidate           []byte
	OldMedia, CandidateMedia string
}
type subsetDiagnosticClient struct {
	*hostedPublishClient
	conflicts []subsetConflictBytes
}

func (c *subsetDiagnosticClient) PutObject(ctx context.Context, in *s3.PutObjectInput, options ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	data, err := io.ReadAll(in.Body)
	if err != nil {
		return nil, err
	}
	copyInput := *in
	copyInput.Body = bytes.NewReader(data)
	if old, ok := c.objects[aws.ToString(in.Key)]; ok && (!bytes.Equal(old.body, data) || old.media != aws.ToString(in.ContentType)) {
		c.conflicts = append(c.conflicts, subsetConflictBytes{aws.ToString(in.Key), bytes.Clone(old.body), bytes.Clone(data), old.media, aws.ToString(in.ContentType)})
	}
	return c.hostedPublishClient.PutObject(ctx, &copyInput, options...)
}

func TestSharedHostedNativeParentStandalonePackageSubsetReuse(t *testing.T) {
	selection, repo, _ := sharedDecksFixture(t)
	document := mustSelectedDocument(t, selection.SagaRoot)
	deck := document.Decks[0]
	for i, id := range []string{"second", "third"} {
		target := saga.SlideTarget(document.Manifest.ID, id)
		name, err := saga.FlatSlideFilename(deck.Target, target, i+1)
		if err != nil {
			t.Fatal(err)
		}
		asset, err := saga.FlatSlideAssetFilename(name, ".svg")
		if err != nil {
			t.Fatal(err)
		}
		writeServerJSON(t, filepath.Join(deck.Directory, name), saga.SlideManifest{Version: 4, ID: id, DeckID: deck.ID, Title: id, Rank: i + 1, Intent: "explain", Layout: "diagram", MediaType: "image/svg+xml", Entrypoint: asset, Takeaway: "Actual independently owned visual."})
		writeServerFile(t, filepath.Join(deck.Directory, asset), `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 100"><text>`+id+`</text></svg>`)
	}
	deck.Overview = &saga.DeckOverview{Body: "![One](slide:change)\n\n![Two](slide:second)\n\n![Three](slide:third)"}
	writeServerJSON(t, filepath.Join(selection.SagaRoot, deck.Path), deck.DeckManifest)
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "Actual native three immediate SVG packages")
	selection.SagaRevision = strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	selection.SourceRevision = selection.SagaRevision
	native := httptest.NewRecorder()
	newMux(&app{root: selection.SagaRoot, sourceDir: repo, template: serverTemplate(t)}).ServeHTTP(native, httptest.NewRequest(http.MethodGet, "/decks", nil))
	if native.Code != 200 {
		t.Fatalf("native fixture status=%d", native.Code)
	}
	output := t.TempDir()
	if err := os.MkdirAll(output, 0700); err != nil {
		t.Fatal(err)
	}
	stop := errors.New("normal three-package cached closure inspected")
	err := ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		facts, err := captureSelectedNativeFacts(ctx, selected)
		if err != nil {
			return err
		}
		if err = bindSelectedNativeFacts(&selected, &facts); err != nil {
			return err
		}
		store, err := fragmentcache.Open(t.TempDir(), selected.View.Owner)
		if err != nil {
			return err
		}
		key, err := selected.View.Snapshot.Key()
		if err != nil {
			return err
		}
		return withSelectedNativeCatalog(ctx, selected, facts, func(ctx context.Context, producer SurfaceProducer, catalog ReadSurfaceCatalog) error {
			n := producer.(*selectedNativeCatalog)
			p := SurfacePreparer{Producer: producer, Store: store}
			var parent SharedHostedUnit
			inspected := false
			runtime := &sharedHostedRuntime{view: selected.View, native: n, preparer: p}
			return catalog.EnumerateReadSurfaces(ctx, selected.View, func(surface CatalogSurface) error {
				r := surface.Request
				if r.Kind != SurfaceAsset && r.Kind != SurfaceVisual && r.LogicalPath != "/decks" {
					return nil
				}
				spec, err := producer.DescribeSurface(ctx, selected.View, r)
				if err != nil {
					return err
				}
				checkCtx, done := p.withSurfaceInputs(ctx)
				if err = selectedNativeChecks(checkCtx, spec); err != nil {
					return err
				}
				checks, err := done()
				if err != nil {
					return err
				}
				result, err := p.PrepareSurface(ctx, spec)
				if err != nil {
					return err
				}
				result.preparedInputs = append(checks, result.preparedInputs...)
				if _, err = p.EnsurePersist(ctx, key, result); err != nil {
					return err
				}
				if spec.LogicalPath == "/decks" {
					if !bytes.Equal(result.Body, native.Body.Bytes()) {
						return fmt.Errorf("actual native parent bytes changed")
					}
					parent = SharedHostedUnit{Spec: spec, Result: result}
				}
				if parent.Spec.Kind == "" {
					return nil
				}
				units, _, _, err := runtime.deliveryUnits(ctx, parent.Spec, parent.Result)
				if errors.Is(err, ErrSurfaceNotCompleted) {
					return nil
				}
				if err != nil {
					return err
				}
				children := []SharedHostedUnit{}
				packages := map[string]bool{}
				for _, unit := range units {
					if unit.Result.Asset != nil && unit.Result.MediaType == "image/svg+xml" && strings.HasPrefix(unit.Result.Asset.ResourceURL, "/f/") {
						children = append(children, unit)
						packages[unit.Result.Asset.Selection.Package] = true
					}
				}
				if len(children) != 9 || len(packages) != 3 {
					return fmt.Errorf("fixture lacks actual3packagesx3schemes: children=%d packages=%d", len(children), len(packages))
				}
				sort.Slice(children, func(i, j int) bool { return children[i].Spec.canonicalRequest < children[j].Spec.canonicalRequest })
				if inspected {
					return stop
				}
				inspected = true
				t.Logf("actual native parent cached: bytes=%d children=%d distinctPackages=%d", len(parent.Result.Body), len(children), len(packages))
				for _, order := range []string{"parent-first", "children-first"} {
					t.Run(order, func(t *testing.T) {
						client := &subsetDiagnosticClient{hostedPublishClient: newHostedPublishClient()}
						rt, err := newSharedHostedRuntime(ctx, selected.View, n, p, fragmentcache.SharedOptions{UploadBucket: "test-bucket"}, client)
						if err != nil {
							t.Fatal(err)
						}
						project := func(unit SharedHostedUnit) (StaticPackageProjection, error) {
							_, inventory, assets, err := rt.deliveryUnits(ctx, unit.Spec, unit.Result)
							if err != nil {
								return StaticPackageProjection{}, err
							}
							base := rt.projection.Requests.Config.BasePath
							fonts, err := prepareStaticExportFonts(ctx, p, assets, base, n.assets.FontPackages)
							if err != nil {
								return StaticPackageProjection{}, err
							}
							return p.PrepareStaticPackages(ctx, inventory, assets, StaticPackageOptions{BasePath: base, SchemeVariants: []string{"", "light", "dark"}, Fonts: fonts.Resources})
						}
						parentProjection, err := project(parent)
						if err != nil {
							t.Fatal(err)
						}
						singleProjection, err := project(children[0])
						if err != nil {
							t.Fatal(err)
						}
						var parentPayload, singlePayload staticDocumentPayload
						if err = json.Unmarshal(parentProjection.Documents.Payload.Body, &parentPayload); err != nil {
							t.Fatal(err)
						}
						if err = json.Unmarshal(singleProjection.Documents.Payload.Body, &singlePayload); err != nil {
							t.Fatal(err)
						}
						parentPaths, singlePaths := []string{}, []string{}
						for path := range parentPayload.Documents {
							parentPaths = append(parentPaths, path)
						}
						for path := range singlePayload.Documents {
							singlePaths = append(singlePaths, path)
						}
						sort.Strings(parentPaths)
						sort.Strings(singlePaths)
						if len(parentPaths) != 3 || len(singlePaths) != 1 {
							t.Fatal("actual3-package payload fixture changed")
						}
						parentArtifacts := map[string]StaticPackageArtifact{}
						for _, artifact := range parentProjection.Artifacts {
							parentArtifacts[artifact.Path] = artifact
						}
						for _, artifact := range singleProjection.Artifacts {
							if previous, ok := parentArtifacts[artifact.Path]; ok && previous.Result.OutputDigest != artifact.Result.OutputDigest {
								t.Errorf("fixed wrapper changed across unrelated selections: samePath=%s kind=%s parentInput=%s childInput=%s parentOutput=%s childOutput=%s", artifact.Path, artifact.Kind, previous.Result.descriptor.Input, artifact.Result.descriptor.Input, previous.Result.OutputDigest, artifact.Result.OutputDigest)
							}
						}
						attemptErrors := []error{}
						publish := func(label string, unit SharedHostedUnit) {
							err := rt.unitReady(ctx, selected.View, unit.Spec, unit.Result)
							t.Logf("actual unitReady %s args=%+v err=%v", label, unit.Spec.CanonicalArgs, err)
							if err != nil {
								attemptErrors = append(attemptErrors, err)
							}
						}
						if order == "parent-first" {
							publish("parent", parent)
						}
						for i, child := range children {
							publish(fmt.Sprintf("child-%d", i), child)
						}
						if order == "children-first" {
							publish("parent", parent)
						}
						src := regexp.MustCompile(`src="([^"]+)"`)
						for i, conflict := range client.conflicts {
							prefix := filepath.Join(output, fmt.Sprintf("%s-%02d", order, i))
							if err = os.WriteFile(prefix+"-old.html", conflict.Old, 0600); err != nil {
								t.Fatal(err)
							}
							if err = os.WriteFile(prefix+"-candidate.html", conflict.Candidate, 0600); err != nil {
								t.Fatal(err)
							}
							first := 0
							for first < len(conflict.Old) && first < len(conflict.Candidate) && conflict.Old[first] == conflict.Candidate[first] {
								first++
							}
							t.Logf("EXACT CONFLICT key=%s oldMedia=%s newMedia=%s oldBytes=%d candidateBytes=%d oldDigest=%s candidateDigest=%s firstDifferentByte=%d oldScriptSrc=%q candidateScriptSrc=%q", conflict.Key, conflict.OldMedia, conflict.CandidateMedia, len(conflict.Old), len(conflict.Candidate), fragmentcache.DigestOutput(conflict.Old), fragmentcache.DigestOutput(conflict.Candidate), first, src.FindAllSubmatch(conflict.Old, -1), src.FindAllSubmatch(conflict.Candidate, -1))
						}
						metadata := map[string]any{"order": order, "parent_documents": parentPaths, "standalone_documents": singlePaths, "conditional_conflicts": client.conflicts, "attempt_error_count": len(attemptErrors)}
						encoded, _ := json.MarshalIndent(metadata, "", "  ")
						if err = os.WriteFile(filepath.Join(output, order+".json"), encoded, 0600); err != nil {
							t.Fatal(err)
						}
						if len(attemptErrors) != 0 || len(client.conflicts) != 0 {
							t.Fatalf("native parent/standalone Ready publication is order/subset dependent: attemptErrors=%d exactConditionalConflicts=%d", len(attemptErrors), len(client.conflicts))
						}
						puts := len(client.puts)
						publish("repeat-parent", parent)
						for i, child := range children {
							publish(fmt.Sprintf("repeat-child-%d", i), child)
						}
						if len(attemptErrors) != 0 || len(client.conflicts) != 0 || len(client.puts) != puts {
							t.Fatal("same exact parent/standalone receipts were rewritten or conflicted on reuse")
						}
						// Genuinely edited immutable bytes still refuse, before a new Ready record.
						var protected StaticDocumentArtifact
						for _, a := range parentProjection.Documents.Artifacts {
							if a.Kind == StaticDocumentWrapper {
								protected = a
								break
							}
						}
						bad := newHostedPublishClient()
						protectedKey, err := sharedHostedRuntimeKey(protected.Path)
						if err != nil {
							t.Fatal(err)
						}
						foreign := []byte("genuinely edited existing wrapper bytes")
						bad.objects[protectedKey] = hostedPublishObject{body: bytes.Clone(foreign), media: protected.Result.MediaType}
						refused, err := newSharedHostedRuntime(ctx, selected.View, n, p, fragmentcache.SharedOptions{UploadBucket: "test-bucket"}, bad)
						if err != nil {
							t.Fatal(err)
						}
						if err := refused.unitReady(ctx, selected.View, parent.Spec, parent.Result); !errors.Is(err, fragmentcache.ErrSharedPublishConflict) {
							t.Fatal("edited wrapper did not retain strict conflict refusal", err)
						}
						if !bytes.Equal(bad.objects[protectedKey].body, foreign) {
							t.Fatal("edited immutable wrapper was overwritten")
						}
						declaration, err := refused.declaration(ctx, parent.Spec.SurfaceRequest)
						if err != nil {
							t.Fatal(err)
						}
						receipt, err := sharedHostedRuntimeKey(declaration.Declaration.Route.ReceiptURL)
						if err != nil {
							t.Fatal(err)
						}
						if _, ok := bad.objects[receipt]; ok {
							t.Fatal("conflicting wrapper advertised parent Ready")
						}
						t.Logf("actual3packages x3schemes %s and byte-identical repeat pass: no conflicts/PUT overwrites; edited immutable wrapper still refuses", order)
					})
				}
				return stop
			})
		})
	})
	if !errors.Is(err, stop) {
		t.Fatal(err)
	}
}
