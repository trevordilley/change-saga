package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
)

type directoryInlineTestContent struct {
	Raw                  string
	Selection            DirectoryTechnicalInlineSelection
	Fail, WrongSelection bool
	Renders, Reads       *int
}

func (c directoryInlineTestContent) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	raw, err := json.Marshal(struct {
		Raw                  string
		Selection            DirectoryTechnicalInlineSelection
		Fail, WrongSelection bool
	}{c.Raw, c.Selection, c.Fail, c.WrongSelection})
	return []fragmentcache.InputValue{{Name: "native-peer-fixture", Value: raw}}, err
}
func (c directoryInlineTestContent) pageContent(ctx context.Context, _ PageCapability) (*pageData, error) {
	*c.Renders++
	if c.Fail {
		return nil, errors.New("native inline failed")
	}
	model := &technicalDataModelView{}
	if c.Selection.WhiteboardID != "" {
		id := c.Selection.WhiteboardID
		if c.WrongSelection {
			id = "wrong-board"
		}
		model.Whiteboard = &whiteboardView{ID: id, Note: c.Raw}
	}
	if c.Selection.SingleTarget != "" {
		target := c.Selection.SingleTarget
		if c.WrongSelection {
			target = "wrong-erd"
		}
		model.Single = &erdView{Target: target, Revision: c.Selection.SingleRevision, Name: c.Raw}
	}
	return &pageData{Technical: &technicalPageView{DataModel: model}}, ctx.Err()
}
func (c directoryInlineTestContent) discoverPageReads(ctx context.Context, _ []byte) ([]SurfaceRequest, error) {
	*c.Reads++
	// Existing supported request type stands in for the future peer's finite
	// declared reads; this test adds no guessed visual producer kind.
	return []SurfaceRequest{NarrativeSurfaceRequest("urn:change-saga:shop:fragment:inline-asset")}, ctx.Err()
}
func directoryInlineFixture(t *testing.T) (*DirectoryDataset, DirectoryTechnicalInlineSelection) {
	t.Helper()
	s := directoryFixture(t)
	s.WhiteboardMetadata = requirements.WhiteboardMetadata{Roles: map[string]string{"erd": "selected-board"}}
	s.Whiteboards = []DirectoryWhiteboard{{ID: "selected-board", Name: "Selected board"}}
	d := mustDirectoryDataset(t, s)
	selection, err := directoryContent(t, d, "/technical/erd", "").TechnicalInlineSelection()
	if err != nil {
		t.Fatal(err)
	}
	if selection.WhiteboardID != "selected-board" || selection.SingleTarget != s.Inventory.Records[3].Target || selection.SingleRevision != "r1" {
		t.Fatalf("native inline selection lost: %+v", selection)
	}
	return d, selection
}
func TestPreparedDirectoryRefusesMissingNativeInlineContent(t *testing.T) {
	d, _ := directoryInlineFixture(t)
	producer := d.PageProducer(PageShellData{SagaID: appNavSaga, ShellVersion: "owned"})
	for _, request := range PageShellRepresentations(DirectoryPageRequest("/technical/erd", ""), PageStaticReadOnly) {
		if _, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, request); err == nil {
			t.Fatalf("missing required inline content accepted for %s", request.Representation)
		}
	}
	content := directoryContent(t, d, "/technical/erd", "")
	if _, err := content.pageContent(context.Background(), PageStaticReadOnly); err == nil {
		t.Fatal("bypassing producer completed a table-only page")
	}
	if table, err := content.directoryContent(context.Background(), PageStaticReadOnly); err != nil || table.Technical.DataModel.Entities.Total != 1 {
		t.Fatalf("independent table unavailable: %v", err)
	}
	if _, err := content.WithTechnicalInline(nil); err == nil {
		t.Fatal("nil inline content accepted")
	}
}
func TestPreparedDirectoryComposesNativeInlineThroughNormalSpecAndCache(t *testing.T) {
	d, selection := directoryInlineFixture(t)
	renders, reads := 0, 0
	raw := "Native inline reading utility"
	producer := d.PageProducerWithInline(func(context.Context, CapturedViewContext, DirectoryPageArgs) (PageShellData, error) {
		return PageShellData{SagaID: appNavSaga, ShellVersion: "owned"}, nil
	}, func(ctx context.Context, _ CapturedViewContext, args DirectoryPageArgs, chosen DirectoryTechnicalInlineSelection) (PageShellContent, error) {
		if args.Path != "/technical/erd" || chosen != selection {
			t.Fatal("inline capture lost typed selection")
		}
		return directoryInlineTestContent{Raw: raw, Selection: chosen, Renders: &renders, Reads: &reads}, ctx.Err()
	})
	cacheDir, owner := t.TempDir(), fragmentcache.CacheOwner{SagaRoot: t.TempDir()}
	store, err := fragmentcache.Open(cacheDir, owner)
	if err != nil {
		t.Fatal(err)
	}
	p := SurfacePreparer{Producer: producer, Store: store}
	request := PageShellRequest(DirectoryPageRequest("/technical/erd", ""), RepresentationCore, PageStaticReadOnly)
	spec, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	if renders != 0 {
		t.Fatal("inline projected before fingerprint/lookup")
	}
	first, err := p.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if renders != 1 || reads != 1 || len(first.Dependencies) != 1 || !bytes.Contains(first.Body, []byte(raw)) || !bytes.Contains(first.Body, []byte(`data-directory="technical-entities"`)) {
		t.Fatal("native inline utility, complete table, or reads lost")
	}
	key, err := surfaceContext("inline").Key()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.EnsurePersist(context.Background(), key, first); err != nil {
		t.Fatal(err)
	}
	p.Store, err = fragmentcache.Open(cacheDir, owner)
	if err != nil {
		t.Fatal(err)
	}
	second, err := p.PrepareSurface(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if renders != 1 || reads != 2 || len(second.Dependencies) != 1 || !bytes.Equal(first.Body, second.Body) {
		t.Fatal("cache hit rendered inline or skipped declared reads")
	}
	raw = "Changed owned inline input"
	changed, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, request)
	if err != nil {
		t.Fatal(err)
	}
	if changed.InputFingerprint == spec.InputFingerprint || renders != 1 {
		t.Fatal("peer raw inputs not fingerprinted before projection")
	}
}
func TestPreparedDirectoryRejectsWrongOrFailedNativeInlineProjection(t *testing.T) {
	d, selection := directoryInlineFixture(t)
	for _, fail := range []bool{true, false} {
		renders, reads := 0, 0
		content, err := directoryContent(t, d, "/technical/erd", "").WithTechnicalInline(directoryInlineTestContent{Raw: "peer", Selection: selection, Fail: fail, WrongSelection: !fail, Renders: &renders, Reads: &reads})
		if err != nil {
			t.Fatal(err)
		}
		producer := PageShellProducer{Capture: func(context.Context, CapturedViewContext, SurfaceRequest, PageCapability) (PageShellCapture, error) {
			return PageShellCapture{Shell: PageShellData{SagaID: appNavSaga}, Content: content}, nil
		}}
		p := SurfacePreparer{Producer: producer}
		spec, err := p.DescribeSurface(context.Background(), CapturedViewContext{}, PageShellRequest(DirectoryPageRequest("/technical/erd", ""), RepresentationCore, PageStaticReadOnly))
		if err != nil {
			t.Fatal(err)
		}
		result, err := p.PrepareSurface(context.Background(), spec)
		if err == nil || result.descriptor != nil || reads != 0 {
			t.Fatal("failed/mismatched inline content became immutable success")
		}
	}
}

func TestPreparedDirectoryInlineSelectionMatchesNativeOptionalRules(t *testing.T) {
	s := directoryFixture(t)
	if got := captureDirectoryTechnicalInline(s); got.SingleTarget == "" || got.WhiteboardID != "" {
		t.Fatal("one active ERD must select native Single only")
	}
	second := s.Inventory.Records[3]
	second.Identity.ID = "another"
	second.Target = "urn:change-saga:shop:erd:another"
	s.Inventory.Records = append(s.Inventory.Records, second)
	if got := captureDirectoryTechnicalInline(s); got.Required() {
		t.Fatal("multiple ERDs selected an implicit primary")
	}
	s.Inventory.Records = s.Inventory.Records[:len(s.Inventory.Records)-1]
	s.Inventory.Records[3].CurrentLifecycle.State = "retired"
	if got := captureDirectoryTechnicalInline(s); got.Required() {
		t.Fatal("retired ERD selected native Single")
	}
	s.Whiteboards = []DirectoryWhiteboard{{ID: "role-owner"}}
	s.WhiteboardMetadata = requirements.WhiteboardMetadata{Roles: map[string]string{"erd": "role-owner"}}
	if got := captureDirectoryTechnicalInline(s); got.WhiteboardID != "role-owner" || got.SingleTarget != "" {
		t.Fatal("native metadata role assignment not preserved")
	}
}
