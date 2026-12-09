package server

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestFragmentWrapperVisualCaptureWithoutSourceContext(t *testing.T) {
	document, _, dir := narrativeInputFixture(t)
	target := saga.FragmentTarget("capture", "story")
	writeServerFile(t, filepath.Join(dir, "fragment.json"), `{"version":2,"id":"story","title":"No source visual","media_type":"image/svg+xml","entrypoint":"drawing.svg"}`)
	writeServerFile(t, filepath.Join(dir, "drawing.svg"), `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 200"><rect width="40" height="40"/></svg>`)
	writeServerFile(t, filepath.Join(dir, "___landmarks/mark.landmark/landmark.json"), `{"version":2,"id":"mark","label":"Visual region","selector":{"type":"region","x":0.1,"y":0.1,"width":0.2,"height":0.2}}`)
	// HasCode remains a lazy native selector. This marker neither needs source
	// checkout/attributes nor starts a comparison to render the fragment wrapper.
	if e := os.MkdirAll(filepath.Join(dir, saga.CodeDirName), 0700); e != nil {
		t.Fatal(e)
	}
	native := nativeWrapper(t, document.Root, target)
	if native.Code != 200 {
		t.Fatalf("native visual boundary failed: %d %s", native.Code, native.Body.String())
	}
	selected := SelectedSnapshot{SagaRoot: document.Root}
	assets, e := CaptureAssetInventory(context.Background(), selected)
	if e != nil {
		t.Fatal(e)
	}
	dataset, e := CaptureSelectedFragmentWrappers(context.Background(), selected, assets)
	if e != nil {
		t.Fatal("pure visual capture required unconsumed source context", e)
	}
	producer := dataset.Producer()
	spec, e := producer.DescribeSurface(context.Background(), CapturedViewContext{}, FragmentWrapperRequest(target))
	if e != nil {
		t.Fatal(e)
	}
	codeRead := false
	for _, read := range spec.Dependencies {
		if read.Kind == SurfacePinnedCode && read.LogicalPath == "/api/target-code" {
			codeRead = true
		}
	}
	if !codeRead {
		t.Fatal("native lazy code selection was dropped")
	}
	poisoned := selected
	poisoned.SourceRoot = filepath.Join(t.TempDir(), "absent-source")
	poisoned.View.SourceCommit = "unconsumed source commit"
	poisoned.View.AttributesIdentity = "unconsumed source attributes"
	other, e := CaptureSelectedFragmentWrappers(context.Background(), poisoned, assets)
	if e != nil {
		t.Fatal("unconsumed source state coupled to visual capture", e)
	}
	same, e := other.Producer().DescribeSurface(context.Background(), poisoned.View, FragmentWrapperRequest(target))
	if e != nil || same.InputFingerprint != spec.InputFingerprint {
		t.Fatal("unconsumed source state changed native wrapper key", e)
	}
	bad := selected
	bad.View.Snapshot.SagaID = "different"
	if _, e = CaptureSelectedFragmentWrappers(context.Background(), bad, assets); e == nil {
		t.Fatal("selected Saga identity was not bound")
	}
	wrong := &AssetInventory{Assets: append([]CapturedAsset{}, assets.Assets...)}
	noDefault := &AssetInventory{}
	for n, asset := range wrong.Assets {
		args := asset.Request.CanonicalArgs.(AssetArgs)
		if args.Package == target && args.File == "drawing.svg" {
			wrong.Assets[n].Inputs.Source.Path = "different-package/drawing.svg"
			if args.Scheme == "" {
				continue
			}
		}
		noDefault.Assets = append(noDefault.Assets, asset)
	}
	if _, e = CaptureSelectedFragmentWrappers(context.Background(), selected, wrong); e == nil {
		t.Fatal("mismatched Saga-relative resource receipt accepted")
	}
	if _, e = CaptureSelectedFragmentWrappers(context.Background(), selected, noDefault); e == nil {
		t.Fatal("missing default native resource selection accepted")
	}
	if e = os.RemoveAll(document.Root); e != nil {
		t.Fatal(e)
	}
	ready, e := (SurfacePreparer{Producer: producer}).PrepareSurface(context.Background(), spec)
	if e != nil {
		t.Fatal(e)
	}
	if ready.Status != native.Code || ready.MediaType != native.Header().Get("Content-Type") || !bytes.Equal(ready.Body, native.Body.Bytes()) || ready.Headers[0].Value != native.Header().Get("Cache-Control") {
		t.Fatal("source-free native visual/lazy-code wrapper differs")
	}
}

func TestFragmentWrapperStoryCaptureWithoutSourceContextKeepsSagaHistoryBinding(t *testing.T) {
	selection, repo, target := fragmentSlideFixture(t)
	source := currentrecord.GitSource{Repository: repo, SagaPath: filepath.Base(selection.SagaRoot), Commit: selection.SagaRevision}
	selected := SelectedSnapshot{SagaRoot: selection.SagaRoot, View: CapturedViewContext{OriginalSagaRepository: repo, SagaGitSource: source, Snapshot: fragmentcache.SnapshotContext{SagaID: "visual", SagaPath: source.SagaPath, Snapshot: fragmentcache.SnapshotIdentity{Kind: fragmentcache.CommittedSnapshot, Commit: selection.SagaRevision}}}}
	assets, e := CaptureAssetInventory(context.Background(), selected)
	if e != nil {
		t.Fatal(e)
	}
	captured, e := CaptureSelectedFragmentWrappers(context.Background(), selected, assets)
	if e != nil {
		t.Fatal("native Saga history capture required source attributes", e)
	}
	spec, e := captured.Producer().DescribeSurface(context.Background(), selected.View, FragmentWrapperRequest(target))
	if e != nil {
		t.Fatal(e)
	}
	// A local native observation resolves its Saga history at capture using the
	// ordinary loader default; it still has no source-comparison context.
	local, e := CaptureSelectedFragmentWrappers(context.Background(), SelectedSnapshot{SagaRoot: selection.SagaRoot}, assets)
	if e != nil {
		t.Fatal(e)
	}
	localSpec, e := local.Producer().DescribeSurface(context.Background(), CapturedViewContext{}, FragmentWrapperRequest(target))
	if e != nil || localSpec.InputFingerprint != spec.InputFingerprint {
		t.Fatal("native local Saga-history default changed output identity", e)
	}
	for _, change := range []func(*SelectedSnapshot){
		func(s *SelectedSnapshot) { s.View.SagaGitSource.Commit = strings.Repeat("f", 40) },
		func(s *SelectedSnapshot) { s.View.SagaGitSource.SagaPath = "different.saga" },
		func(s *SelectedSnapshot) { s.View.SagaGitSource.Repository = "different-repository" },
	} {
		bad := selected
		change(&bad)
		if _, e = CaptureSelectedFragmentWrappers(context.Background(), bad, assets); e == nil {
			t.Fatal("mismatched original Saga-history selection accepted")
		}
	}
	native := nativeWrapper(t, selection.SagaRoot, target)
	if native.Code != 200 {
		t.Fatal(native.Code, native.Body.String())
	}
	if e = os.RemoveAll(repo); e != nil {
		t.Fatal(e)
	}
	ready, e := (SurfacePreparer{Producer: captured.Producer()}).PrepareSurface(context.Background(), spec)
	if e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(ready.Body, native.Body.Bytes()) {
		t.Fatal("native story receipt changed after Saga/source-free capture cleanup")
	}
}
