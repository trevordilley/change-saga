package server

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/requirements"
)

func TestStaticRouteSavedPrototypePagesHaveTypedParentsAndSourceFreeNativeContent(t *testing.T) {
	selection, repo, pin := selectedAssetsFixture(t)
	doc := mustSelectedDocument(t, selection.SagaRoot)
	records, err := requirements.Load(selection.SagaRoot, doc.Manifest.ID)
	if err != nil {
		t.Fatal(err)
	}
	tests, err := quality.Load(selection.SagaRoot)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := (&app{root: selection.SagaRoot, sourceDir: repo}).prototypePage(t.Context(), newAppGraph(doc, records, tests), doc.Manifest.ID, "local", pin)
	if err != nil {
		t.Fatal(err)
	}
	var content ProductPageContent
	var typedParents int
	err = ReadSelectedSnapshot(t.Context(), selection, func(ctx context.Context, selected SelectedSnapshot) error {
		technical, err := CaptureSelectedTechnicalPages(ctx, selected)
		if err != nil {
			return err
		}
		directories, err := CaptureSelectedDirectories(ctx, selected)
		if err != nil {
			return err
		}
		product, err := CaptureSelectedProductPages(ctx, selected, directories, &relatedReviewIndex{})
		if err != nil {
			return err
		}
		request := ProductPageRequest(ProductPageArgs{Kind: ProductPrototype, ID: "local", ContentDigest: pin})
		args := request.CanonicalArgs.(ProductPageArgs)
		if _, ok := product.pages[args]; ok {
			t.Fatal("fixture must expose previously missing saved page")
		}
		if err = captureStaticPrototypePages(ctx, selected, technical, product, &relatedReviewIndex{}); err != nil {
			return err
		}
		content, err = product.Content(request)
		if err != nil {
			return err
		}
		expectedKey, _ := request.canonical()
		for _, page := range append(append([]technicalCapturedPage{}, technical.pages...), technical.inlineBoards...) {
			for _, read := range page.Content.reads {
				key, _ := read.canonical()
				if string(key) == string(expectedKey) {
					typedParents++
				}
			}
		}
		before := len(product.order)
		if err = captureStaticPrototypePages(ctx, selected, technical, product, &relatedReviewIndex{}); err != nil {
			return err
		}
		if len(product.order) != before {
			t.Fatal("repeated typed declaration duplicated a product selection")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if typedParents == 0 {
		t.Fatal("saved page catalog row lacks typed technical parent dependency")
	}
	if err = os.RemoveAll(repo); err != nil {
		t.Fatal(err)
	}
	got, err := content.pageContent(t.Context(), PageStaticReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Prototype, expected) {
		a, _ := json.Marshal(got.Prototype)
		b, _ := json.Marshal(expected)
		t.Fatalf("source-free exact saved native prototype changed\ngot%s\nwant%s", a, b)
	}
	if got.Prototype.FrameURL == "" || content.args.ContentDigest != pin {
		t.Fatal("saved exact source/pin missing", got.Prototype)
	}
}
