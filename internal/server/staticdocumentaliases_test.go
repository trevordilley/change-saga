package server

import (
	"context"
	"strings"
	"testing"
)

func TestStaticDocumentsNativeAliasesAndExtensionlessHTML(t *testing.T) {
	page, _ := staticDocumentAssetAt(t, "index", "/pkg/index", "text/html; charset=utf-8", []byte("<!doctype html><p>Native extensionless entry</p>"))
	short, _ := staticDocumentAssetAt(t, "app.js", "/app.js", "text/javascript", []byte("globalThis.example=true"))
	hashed, _ := staticDocumentAssetAt(t, "app.js", "/assets/abc/app.js", "text/javascript", short.Body)
	projection, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{page, short, hashed}, staticDocumentOptions(page))
	if err != nil {
		t.Fatal("legitimate passive aliases blocked complete package", err)
	}
	if len(projection.Artifacts) != 3 || projection.Artifacts[2].Path != "/org/repo/pkg/index/index.html" {
		t.Fatal("extensionless HTML did not acquire an ordinary directory index")
	}
	// Active aliases use the exact original HTML path to select their receipt.
	alias, _ := staticDocumentAssetAt(t, "index", "/other/index", "text/html; charset=utf-8", page.Body)
	if _, err = (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{page, alias, short, hashed}, staticDocumentOptions(page)); err != nil {
		t.Fatal("exact active HTML receipt became ambiguous", err)
	}
	if _, err = (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{page, short, short}, staticDocumentOptions(page)); err == nil || !strings.Contains(err.Error(), "duplicate completed native asset request") {
		t.Fatal("duplicate exact request admitted", err)
	}
	svg, _ := staticDocumentAssetAt(t, "shape.svg", "/pkg/shape.svg", "image/svg+xml", []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`))
	otherSVG, _ := staticDocumentAssetAt(t, "shape.svg", "/other/shape.svg", "image/svg+xml", svg.Body)
	options := StaticDocumentOptions{BasePath: "/org/repo/", Documents: []StaticDocumentSelection{{Asset: svg.Asset.Selection, DocumentPath: "/active/shape.html"}}}
	if _, err = (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{svg, otherSVG}, options); err == nil {
		t.Fatal("ambiguous active SVG alias selected a trusted base")
	}
	options.Documents[0].BaseURL = svg.Asset.ResourceURL
	if _, err = (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{svg, otherSVG}, options); err != nil {
		t.Fatal("exact captured SVG base refused", err)
	}
	options.Documents[0].DocumentPath = svg.Asset.ResourceURL
	if _, err = (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), []PrepareResult{svg, otherSVG}, options); err == nil {
		t.Fatal("active raw SVG publication admitted")
	}
}
