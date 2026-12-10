package server

import (
	"bytes"
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func selectedDocumentArtifacts(t *testing.T, p StaticDocumentProjection, wrapperPath string) (StaticDocumentArtifact, StaticDocumentArtifact, staticDocumentPayload) {
	t.Helper()
	var wrapper, initializer StaticDocumentArtifact
	for _, a := range p.Artifacts {
		if a.Kind == StaticDocumentWrapper && a.Path == wrapperPath {
			wrapper = a
		}
	}
	match := regexp.MustCompile(`src="([^"]+\.initializer\.js)"`).FindSubmatch(wrapper.Result.Body)
	if len(match) != 2 {
		t.Fatalf("missing selected wrapper initializer at %s", wrapperPath)
	}
	for _, a := range p.Artifacts {
		if a.Kind == StaticDocumentInitializer && a.Path == string(match[1]) {
			initializer = a
		}
	}
	raw := strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(string(initializer.Result.Body), "globalThis."+staticDocumentField+" = ")), ";")
	var payload staticDocumentPayload
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatal(err)
	}
	return wrapper, initializer, payload
}

func TestStaticDocumentsSelectedInitializerSubsetInvariant(t *testing.T) {
	first, _ := staticDocumentAsset(t, "entry", "text/html; charset=utf-8", []byte(`<a href="other?from=entry#part">Other</a>`))
	other, _ := staticDocumentAsset(t, "other", "text/html; charset=utf-8", []byte(`<a href="entry?from=other#back">Entry</a>`))
	firstBefore, otherBefore := *first.descriptor, *other.descriptor
	options := staticDocumentOptions(first)
	p := SurfacePreparer{}
	alone, err := p.PrepareStaticDocuments(t.Context(), []PrepareResult{first, other}, options)
	if err != nil {
		t.Fatal(err)
	}
	options.Documents = append(options.Documents, staticDocumentOptions(other).Documents[0])
	together, err := p.PrepareStaticDocuments(t.Context(), []PrepareResult{first, other}, options)
	if err != nil {
		t.Fatal(err)
	}
	path := "/org/repo/pkg/entry/index.html"
	a, ai, ap := selectedDocumentArtifacts(t, alone, path)
	b, bi, bp := selectedDocumentArtifacts(t, together, path)
	if !reflect.DeepEqual(a, b) || !reflect.DeepEqual(ai, bi) || !reflect.DeepEqual(ap, bp) {
		t.Fatal("unrelated same-package selected document changed fixed wrapper/initializer bytes, keys or aliases")
	}
	if len(alone.Artifacts) != 3 || len(together.Artifacts) != 5 {
		t.Fatal("expected N initializers, shared bootstrap and N wrappers")
	}
	if len(bp.Documents) != 1 || len(bp.Aliases) != 2 || bp.Aliases["/org/repo/pkg/entry/"] != "/org/repo/pkg/entry" || bp.Aliases[path] != "/org/repo/pkg/entry" {
		t.Fatal("selected initializer omitted native aliases or included unrelated documents")
	}
	var aggregate staticDocumentPayload
	if err = json.Unmarshal(together.Payload.Body, &aggregate); err != nil {
		t.Fatal(err)
	}
	if len(aggregate.Documents) != 2 || len(aggregate.Aliases) != 4 || !bytes.Equal(aggregate.Documents["/org/repo/pkg/entry"].Bytes, first.Body) || !bytes.Equal(aggregate.Documents["/org/repo/pkg/other"].Bytes, other.Body) {
		t.Fatal("private aggregate payload lost complete native document tree")
	}
	if bytes.Equal(alone.Payload.Body, together.Payload.Body) || alone.Payload.OutputDigest == together.Payload.OutputDigest || alone.Payload.descriptor.Input == together.Payload.descriptor.Input {
		t.Fatal("private aggregate payload did not retain actual subset identity")
	}
	for _, artifact := range together.Artifacts {
		if artifact.Result.descriptor.Renderer.FormatVersion != 4 {
			t.Fatal("changed document projection contract did not bump format4")
		}
	}
	changedOther, _ := staticDocumentAsset(t, "other", "text/html; charset=utf-8", []byte("<p>Changed unrelated native bytes</p>"))
	changed, err := p.PrepareStaticDocuments(t.Context(), []PrepareResult{first, changedOther}, options)
	if err != nil {
		t.Fatal(err)
	}
	cw, ci, _ := selectedDocumentArtifacts(t, changed, path)
	ow, _, _ := selectedDocumentArtifacts(t, together, "/org/repo/pkg/other/index.html")
	nw, _, _ := selectedDocumentArtifacts(t, changed, "/org/repo/pkg/other/index.html")
	if !reflect.DeepEqual(a, cw) || !reflect.DeepEqual(ai, ci) || ow.Result.OutputDigest == nw.Result.OutputDigest || together.Payload.OutputDigest == changed.Payload.OutputDigest {
		t.Fatal("unrelated native mutation invalidated selected wrapper or failed to invalidate its own real keys")
	}
	changedFirst, _ := staticDocumentAsset(t, "entry", "text/html; charset=utf-8", []byte("<p>Changed selected native bytes</p>"))
	related, err := p.PrepareStaticDocuments(t.Context(), []PrepareResult{changedFirst, other}, options)
	if err != nil {
		t.Fatal(err)
	}
	rw, ri, _ := selectedDocumentArtifacts(t, related, path)
	if rw.Path != a.Path || rw.Result.OutputDigest == a.Result.OutputDigest || rw.Result.descriptor.Input == a.Result.descriptor.Input || ri.Path == ai.Path {
		t.Fatal("changed selected bytes failed to invalidate actual initializer/wrapper keys")
	}
	plain, _ := staticDocumentAsset(t, "entry.html", "text/html; charset=utf-8", first.Body)
	aliasChanged, err := p.PrepareStaticDocuments(t.Context(), []PrepareResult{plain}, staticDocumentOptions(plain))
	if err != nil {
		t.Fatal(err)
	}
	pw, pi, pp := selectedDocumentArtifacts(t, aliasChanged, "/org/repo/pkg/entry.html")
	if pw.Path == a.Path || pi.Path == ai.Path || len(pp.Aliases) != 0 || pp.Documents["/org/repo/pkg/entry.html"].BaseURL != "/org/repo/pkg/entry.html" {
		t.Fatal("actual native URL/alias/base change did not retain its own identity")
	}
	if !reflect.DeepEqual(firstBefore, *first.descriptor) || !reflect.DeepEqual(otherBefore, *other.descriptor) {
		t.Fatal("packaging modified native raw descriptor identity")
	}
}

func TestStaticDocumentsSelectedInitializerPreservesVariants(t *testing.T) {
	inventory := staticSchemeFixture(t)
	native := prepareStaticPackageNative(t, inventory)
	extra, _ := staticDocumentAsset(t, "extra.html", "text/html", []byte("<p>Other owned document</p>"))
	selection := StaticDocumentSelection{Asset: native[0].Asset.Selection, DocumentPath: "/active/themed.html", BaseURL: native[0].Asset.ResourceURL, Variants: []AssetArgs{native[1].Asset.Selection, native[2].Asset.Selection}}
	options := StaticDocumentOptions{BasePath: "/org/repo/", Documents: []StaticDocumentSelection{selection}}
	p := SurfacePreparer{}
	alone, err := p.PrepareStaticDocuments(t.Context(), native, options)
	if err != nil {
		t.Fatal(err)
	}
	options.Documents = append(options.Documents, StaticDocumentSelection{Asset: extra.Asset.Selection, DocumentPath: extra.Asset.ResourceURL, BaseURL: extra.Asset.ResourceURL})
	together, err := p.PrepareStaticDocuments(t.Context(), append(append([]PrepareResult{}, native...), extra), options)
	if err != nil {
		t.Fatal(err)
	}
	wrapper, initializer, _ := selectedDocumentArtifacts(t, alone, "/org/repo/active/themed.html")
	current, currentInitializer, payload := selectedDocumentArtifacts(t, together, wrapper.Path)
	if !reflect.DeepEqual(wrapper, current) || !reflect.DeepEqual(initializer, currentInitializer) || len(payload.Documents) != 1 {
		t.Fatal("unrelated package document changed native scheme wrapper")
	}
	entry := payload.Documents[wrapper.Path]
	if len(entry.Variants) != 3 || entry.BaseURL != "/org/repo/f/themed/themed.svg" {
		t.Fatal("selected initializer lost exact native base/renditions")
	}
	for _, raw := range native {
		v := entry.Variants[raw.Asset.Selection.Scheme]
		if !bytes.Equal(v.Bytes, raw.Body) || !reflect.DeepEqual(v.Asset, *raw.Asset) || v.MediaType != raw.MediaType {
			t.Fatal("native scheme body/status/ownership changed")
		}
	}
	extraBefore, extraInitializer, _ := selectedDocumentArtifacts(t, together, "/org/repo/pkg/extra.html")
	staticSchemeChangeDarkTheme(t, inventory)
	changed := prepareStaticPackageNative(t, inventory)
	updated, err := p.PrepareStaticDocuments(t.Context(), append(append([]PrepareResult{}, changed...), extra), options)
	if err != nil {
		t.Fatal(err)
	}
	after, afterInitializer, afterPayload := selectedDocumentArtifacts(t, updated, wrapper.Path)
	extraAfter, extraInitializerAfter, _ := selectedDocumentArtifacts(t, updated, extraBefore.Path)
	if after.Result.OutputDigest == wrapper.Result.OutputDigest || afterInitializer.Path == initializer.Path || !bytes.Equal(afterPayload.Documents[wrapper.Path].Variants["dark"].Bytes, changed[2].Body) {
		t.Fatal("actual dark native rendition change failed to invalidate selected real keys")
	}
	if !reflect.DeepEqual(extraBefore, extraAfter) || !reflect.DeepEqual(extraInitializer, extraInitializerAfter) {
		t.Fatal("related rendition mutation changed unrelated wrapper")
	}
}
