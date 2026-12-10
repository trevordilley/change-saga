package server

// Opt-in, actual native Onboarding -> existing MinIO/nginx -> Chrome. The
// fixture changes authored source only; no native body or HTTP response is made
// by this test, and no live server is started.
import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

func hostedMinIODeckFixture(t *testing.T) (SnapshotSelection, string) {
	t.Helper()
	repo := t.TempDir()
	root := filepath.Join(repo, "visual.saga")
	oldSVG := writeEmbeddedSlideFixture(t, root)
	old := filepath.Join(serverFeatureDir(root), saga.EmbeddedSlidesDir, "flow"+saga.EmbeddedDeckSuffix)
	bundle := filepath.Join(root, applayout.OnboardingDir, "flow"+saga.EmbeddedDeckSuffix)
	if err := os.MkdirAll(filepath.Dir(bundle), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(old, bundle); err != nil {
		t.Fatal(err)
	}
	deck := saga.DeckTarget("visual", "flow")
	deckFile, _ := saga.FlatDeckFilename(deck, 0)
	writeServerJSON(t, filepath.Join(bundle, deckFile), saga.DeckManifest{Version: saga.DeckRecordVersion, ID: "flow", Title: "Actual Onboarding", Role: saga.DeckRoleOnboarding, Objective: "Read two real authored slide formats."})
	first := saga.SlideTarget("visual", "change")
	// Onboarding Items link existing product records. Moving the ordinary
	// helper's deck requires retaining its real Item and adding that authored
	// relation; it cannot remain the implementation deck's unlinked callout.
	firstItemFile, _ := saga.FlatItemFilename(first, saga.ItemTarget("visual", "change", "premise"), 0)
	firstItemBytes, err := os.ReadFile(filepath.Join(bundle, firstItemFile))
	if err != nil {
		t.Fatal(err)
	}
	var firstItem saga.ItemManifest
	if err := json.Unmarshal(firstItemBytes, &firstItem); err != nil {
		t.Fatal(err)
	}
	firstItem.Record = "urn:change-saga:visual:feature:core"
	writeServerJSON(t, filepath.Join(bundle, firstItemFile), firstItem)
	firstFile, _ := saga.FlatSlideFilename(deck, first, 0)
	html, _ := saga.FlatSlideAssetFilename(firstFile, ".html")
	writeServerJSON(t, filepath.Join(bundle, firstFile), saga.SlideManifest{Version: saga.DeckRecordVersion, ID: "change", DeckID: "flow", Title: "Actual authored HTML", Rank: 0, Intent: "explain", Layout: "diagram", MediaType: "text/html", Entrypoint: html, Takeaway: "An independently pending authored package must recover.", ReadingOrder: []string{"premise"}})
	if err := os.Remove(filepath.Join(bundle, oldSVG)); err != nil {
		t.Fatal(err)
	}
	font, _ := diagram.Font()
	writeServerFile(t, filepath.Join(bundle, html), `<!doctype html><html><head><meta charset="utf-8"><style>@font-face{font-family:ActualFixture;src:url(data:font/ttf;base64,`+base64.StdEncoding.EncodeToString(font)+`)}body{font-family:ActualFixture;color:var(--ink,#123456);background:var(--paper,#fafafa)}</style></head><body><p id="premise">Actual authored HTML slide</p><script>window.deckHTMLLoaded=true;try{void parent.document.body;window.deckParentBlocked=false}catch(error){window.deckParentBlocked=true}</script></body></html>`)
	second := saga.SlideTarget("visual", "diagram")
	secondFile, _ := saga.FlatSlideFilename(deck, second, 1)
	svg, _ := saga.FlatSlideAssetFilename(secondFile, ".svg")
	writeServerJSON(t, filepath.Join(bundle, secondFile), saga.SlideManifest{Version: saga.DeckRecordVersion, ID: "diagram", DeckID: "flow", Title: "Actual native font geometry", Rank: 1, Intent: "explain", Layout: "diagram", MediaType: "image/svg+xml", Entrypoint: svg, Takeaway: "The native SVG retains real measured fonts.", ReadingOrder: []string{"label"}})
	visual, _ := staticNativeDiagram(t)
	writeServerFile(t, filepath.Join(bundle, svg), string(visual.Body))
	itemFile, _ := saga.FlatItemFilename(second, saga.ItemTarget("visual", "diagram", "label"), 0)
	writeServerJSON(t, filepath.Join(bundle, itemFile), saga.ItemManifest{Version: saga.DeckRecordVersion, ID: "label", SlideID: "diagram", Kind: "callout", Label: "Native font geometry", Description: "Real rendered SVG text.", Record: "urn:change-saga:visual:feature:core", Body: "The Core feature uses real measured native SVG font geometry.", Selector: saga.LandmarkSelector{Type: "element", ElementID: "label"}})
	doc, validation, err := saga.LoadNarrative(root)
	if err != nil || !validation.Valid || len(doc.Onboarding) != 1 || len(doc.Onboarding[0].Slides) != 2 {
		t.Fatalf("real onboarding fixture: %v %+v", err, validation)
	}
	serverGit(t, repo, "init", "-q", "-b", "main")
	serverGit(t, repo, "config", "user.name", "Native MinIO deck fixture")
	serverGit(t, repo, "config", "user.email", "native-minio@example.test")
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/acme/app.git")
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "real HTML and fonted SVG onboarding")
	commit := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	return SnapshotSelection{SagaRoot: root, SagaRevision: commit, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}, SourceRepository: repo, SourceRevision: commit}, repo
}

func TestSharedHostedMinIONativeDeckAcceptance(t *testing.T) {
	out := hostedMinIOGuard(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute+30*time.Second)
	defer cancel()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	selection, repo := hostedMinIODeckFixture(t)
	owner := &app{root: selection.SagaRoot, sourceDir: repo, template: serverTemplate(t)}
	liveDeck := httptest.NewRecorder()
	newMux(owner).ServeHTTP(liveDeck, httptest.NewRequest(http.MethodGet, "/decks", nil))
	if liveDeck.Code != 200 || liveDeck.Header().Get("ETag") == "" || liveDeck.Header().Get("Cache-Control") != "no-cache" {
		t.Fatal("actual native live deck policy missing", liveDeck.Code, liveDeck.Header())
	}
	var captured *CapturedStaticRoutes
	var anchors SharedHostedNativeObservation
	var borrowed []string
	err := ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, selected SelectedSnapshot) error {
		borrowed = []string{selected.SagaRoot, selected.SourceRoot}
		var err error
		captured, err = CaptureStaticRoutes(ctx, selected, staticOriginalNativeFacts(t, owner, selected.View))
		if err != nil {
			return err
		}
		document, validation, err := saga.LoadNarrative(selected.SagaRoot)
		if err != nil || !validation.Valid {
			return fmt.Errorf("selected native document: %v %+v", err, validation)
		}
		anchors, err = CaptureSharedHostedAnchorIndex(ctx, selected, document)
		return err
	})
	if err != nil {
		t.Fatal("actual detached native capture", err)
	}
	for _, path := range borrowed {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("borrowed selected tree survived", path, err)
		}
	}
	if captured.Registry.captureMissing != nil {
		t.Fatal("capture retains source fallback")
	}
	store, err := fragmentcache.Open(t.TempDir(), captured.View.Owner)
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Producer: captured.Registry, Store: store}
	inventory := &AssetInventory{FontPackages: captured.FontPackages, ExternalLinks: captured.ExternalLinks}
	var specs []SurfaceSpec
	var home SurfaceSpec
	deck := staticNativeDeckSpec(t, captured)
	for _, entry := range captured.Registry.specs {
		spec := entry.spec
		if inputs, ok := spec.OwnedInputs.(AssetSurfaceInputs); ok {
			inventory.Assets = append(inventory.Assets, CapturedAsset{Request: spec.SurfaceRequest, Inputs: inputs, ResourceURL: inputs.ResourceURL})
			specs = append(specs, spec)
		}
		if spec.Kind == SurfacePageShell && spec.LogicalPath == "/" && spec.Representation == RepresentationFull {
			home = spec
		}
	}
	if home.OwnedInputs == nil {
		t.Fatal("native HOME Full absent")
	}
	// These four exact native reads were observed from the real HOME/deck DOM
	// in the baseline. Complete their actual owners, so the deliberately held
	// deck/body and first authored asset are the only pending prerequisites.
	reads := []SurfaceRequest{CoverageTotalsSurfaceRequest()}
	for _, target := range []string{saga.DeckTarget("visual", "flow"), saga.SlideTarget("visual", "change"), saga.SlideTarget("visual", "diagram")} {
		reads = append(reads, DeprecationReadRequest(DeprecationReadArgs{Target: target, Children: true, Compact: true}))
	}
	for _, request := range reads {
		key, err := request.canonical()
		if err != nil {
			t.Fatal(err)
		}
		entry, ok := captured.Registry.specs[string(key)]
		if !ok {
			t.Fatalf("actual native lazy prerequisite absent from captured registry: %s", key)
		}
		specs = append(specs, entry.spec)
	}
	sort.Slice(specs, func(i, j int) bool { return specs[i].canonicalRequest < specs[j].canonicalRequest })
	specs = append(specs, home, deck)
	// Every body below is rendered from native captured inputs after both borrowed
	// trees AND the original committed checkout are gone.
	if err := os.RemoveAll(repo); err != nil {
		t.Fatal(err)
	}
	var records []hostedMinIONative
	firstAsset := -1
	for _, spec := range specs {
		result, err := p.PrepareSurface(ctx, spec)
		if err == nil {
			var key fragmentcache.ContextKey
			key, err = captured.View.Snapshot.Key()
			if err == nil {
				result, err = p.EnsurePersist(ctx, key, result)
			}
		}
		if err != nil {
			t.Fatalf("actual native prepare %s: %v", spec.LogicalPath, err)
		}
		request, err := NativeStaticRequest(spec.SurfaceRequest)
		if err != nil {
			t.Fatal(err)
		}
		records = append(records, hostedMinIONative{spec, result, request, *result.descriptor, bytes.Clone(result.Body), result.Status, result.MediaType, append([]fragmentcache.Header{}, result.Headers...)})
		if result.Asset != nil && result.Asset.Class != AssetNative && strings.HasPrefix(result.MediaType, "text/html") && spec.SurfaceRequest.CanonicalArgs.(AssetArgs).Scheme == "" {
			firstAsset = len(records) - 1
		}
	}
	if firstAsset < 0 {
		t.Fatal("real captured HTML entry asset absent")
	}
	deckRecord := records[len(records)-1]
	homeRecord := records[len(records)-2]
	for _, nativeAttribute := range []string{`hx-get="/decks"`, `hx-target="this"`, `hx-trigger="saga:open-decks once"`, `hx-preserve`} {
		if !bytes.Contains(homeRecord.Body, []byte(nativeAttribute)) {
			t.Fatalf("original native HOME lacks deck trigger contract %s", nativeAttribute)
		}
	}
	if !bytes.Equal(deckRecord.Body, liveDeck.Body.Bytes()) {
		t.Fatal("detached native deck differs from actual native handler")
	}
	for _, h := range deckRecord.Headers {
		if strings.EqualFold(string(h.Name), "ETag") {
			t.Fatal("static full200 adapter retained live ETag")
		}
	}
	options := fragmentcache.SharedOptions{UploadBucket: "change-saga-local-objects", UploadRegion: "us-east-1"}
	runtime, err := newSharedHostedRuntime(ctx, captured.View, &selectedNativeCatalog{capture: &staticCapture{registry: captured.Registry}, assets: inventory}, p, options, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(runtime.projection.Requests.Config.Entries) != 0 {
		t.Fatal("expected actual empty-seed v3 catalog")
	}
	if err := runtime.outcome(ctx, func() (SharedHostedNativeObservation, error) { return anchors, nil }); err != nil {
		t.Fatal(err)
	}
	publish := func(record hostedMinIONative) {
		t.Helper()
		unit, err := fragmentcache.NewSharedPublishUnit(captured.View.Snapshot, record.Descriptor, record.Body)
		if err == nil {
			err = unit.Publish(ctx, options, nil)
		}
		if err == nil {
			err = runtime.unitReady(ctx, captured.View, record.Spec, record.Result)
		}
		if err != nil {
			t.Fatalf("actual SDK publication %s: %v", record.Request.Path, err)
		}
	}
	// Native assets are locally completed, but the HTML package's shared ready
	// record stays independently absent. Other assets and HOME use real SDK IO.
	firstPackage := records[firstAsset].Spec.SurfaceRequest.CanonicalArgs.(AssetArgs).Package
	for _, record := range records[:len(records)-2] {
		if record.Result.Asset != nil && record.Spec.SurfaceRequest.CanonicalArgs.(AssetArgs).Package == firstPackage {
			continue
		}
		publish(record)
		if record.Result.Asset == nil {
			hostedMinIODeckReceipt(t, ctx, runtime, record, out, "prerequisite-"+staticDocumentHash([]byte(record.Spec.canonicalRequest))+".json")
		}
	}
	publish(records[len(records)-2])
	for _, spec := range []SurfaceSpec{deck, records[firstAsset].Spec} {
		if err := runtime.selectSurface(ctx, captured.View, CatalogSurface{Request: spec.SurfaceRequest, Use: ReadSurfaceUtility}); err != nil {
			t.Fatal(err)
		}
	}
	deckDeclaration, _ := runtime.declaration(ctx, deck.SurfaceRequest)
	assetDeclaration, _ := runtime.declaration(ctx, records[firstAsset].Spec.SurfaceRequest)
	for _, path := range []string{deckDeclaration.Declaration.Route.ReceiptURL, assetDeclaration.Declaration.Route.ReceiptURL} {
		_, _, status, err := hostedMinIOGet(ctx, path)
		if err != nil || status != 404 {
			t.Fatalf("actual declared prerequisite must remain pending: %s HTTP%d %v", path, status, err)
		}
	}
	hostedMinIOWrite(t, out, "native-records.json", records)
	hostedMinIOWrite(t, out, "initial.json", map[string]any{"Base": runtime.projection.Requests.Config.BasePath, "Context": runtime.projection.Context, "Commit": selection.SagaRevision, "HTMLPath": records[firstAsset].Request.Path, "HTMLTarget": saga.SlideTarget("visual", "change"), "SVGTarget": saga.SlideTarget("visual", "diagram"), "sourceRemoved": true, "borrowedTreesRemoved": true, "nilSDK": true, "deckLiveHeaders": liveDeck.Header(), "deckStaticHeaders": deckRecord.Headers, "deckBodyExact": true, "initialRoutes": len(runtime.projection.Requests.Config.Entries)})
	node := exec.CommandContext(ctx, "node", "sharedhostedminio_decks_probe.mjs", out)
	node.Env = os.Environ()
	node.Cancel = func() error { return node.Process.Signal(os.Interrupt) }
	node.WaitDelay = 8 * time.Second
	log, err := os.Create(filepath.Join(out, "browser.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	node.Stdout, node.Stderr = log, log
	if err := node.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- node.Wait() }()
	defer func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("owned deck browser did not reap")
		}
	}()
	for _, phase := range []struct {
		signal, ready string
		record        hostedMinIONative
	}{{"release-decks", "decks-ready.json", deckRecord}, {"release-asset", "asset-ready.json", records[firstAsset]}} {
		if err := hostedMinIOWait(ctx, out, phase.signal); err != nil {
			t.Fatal(err)
		}
		publish(phase.record)
		hostedMinIODeckReceipt(t, ctx, runtime, phase.record, out, phase.ready)
	}
	select {
	case err := <-done:
		done <- err
		if err != nil {
			t.Fatalf("actual native deck/browser red evidence: %v (see %s)", err, out)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

func hostedMinIODeckReceipt(t *testing.T, ctx context.Context, r *sharedHostedRuntime, n hostedMinIONative, out, name string) {
	t.Helper()
	d, err := r.declaration(ctx, n.Spec.SurfaceRequest)
	if err != nil {
		t.Fatal(err)
	}
	b, _, status, err := hostedMinIOGet(ctx, d.Declaration.Route.ReceiptURL)
	if err != nil || status != 200 {
		t.Fatal("actual ready receipt", status, err)
	}
	var receipt SharedHostedReadyReceipt
	if err = json.Unmarshal(b, &receipt); err != nil {
		t.Fatal(err)
	}
	for _, entry := range receipt.Entries {
		if entry.Key != d.Declaration.Route.Key {
			continue
		}
		var raw []byte
		media, status, err := "", 0, error(nil)
		if entry.AssetPayload != nil {
			raw = entry.AssetPayload.Bytes
			media = "inert asset_payload"
			_, _, status, err = hostedMinIOGet(ctx, entry.ObjectURL)
		} else {
			raw, media, status, err = hostedMinIOGet(ctx, entry.ObjectURL)
		}
		envelope, envelopeErr := staticNativeHTTPResponse(n.Spec.canonicalRequest, n.Descriptor)
		checks := map[string]bool{"context": receipt.Context == r.projection.Context, "descriptor": reflect.DeepEqual(entry.Descriptor, n.Descriptor), "body": bytes.Equal(raw, n.Body), "status": entry.Response.Status == envelope.Status, "media": entry.Response.MediaType == envelope.MediaType, "headers": reflect.DeepEqual(entry.Response.Headers, envelope.Headers), "HTTPPolicy": entry.AssetPayload != nil && status == 404 || entry.AssetPayload == nil && status == 200, "safeTransport": media == "application/octet-stream" || entry.AssetPayload != nil && status == 404, "transport": err == nil, "nativeEnvelope": envelopeErr == nil}
		var wrapperEvidence map[string]any
		if entry.AssetPayload != nil {
			checks["isolatedWrapper"] = false
			for _, resource := range receipt.Resources {
				if resource.NativeInput != n.Descriptor.Input || resource.ActiveOpenPath == "" {
					continue
				}
				body, media, status, err := hostedMinIOGet(ctx, resource.ActiveOpenPath)
				checks["isolatedWrapper"] = err == nil && status == 200 && strings.HasPrefix(media, "text/html") && fragmentcache.DigestOutput(body) == resource.Output && !bytes.Equal(body, n.Body)
				wrapperEvidence = map[string]any{"path": resource.ActiveOpenPath, "status": status, "media": media, "expectedOutput": resource.Output, "actualOutput": fragmentcache.DigestOutput(body), "differsFromNativeAuthoredBytes": !bytes.Equal(body, n.Body), "transportError": fmt.Sprint(err)}
				break
			}
		}
		hostedMinIOWrite(t, out, name, map[string]any{"request": n.Request, "receipt": receipt, "checks": checks, "sourceRemoved": true, "wrapper": wrapperEvidence})
		for key, ok := range checks {
			if !ok {
				t.Fatalf("actual native %s receipt %s mismatch", n.Request.Path, key)
			}
		}
		return
	}
	t.Fatal("actual native receipt omitted original selection")
}
