package server

import (
	"bytes"
	"os"
	"testing"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"golang.org/x/net/html"
)

// Optional standalone reopening probe: no capture, native rendering, cache or
// source checkout is involved. Useful when tightening validation of output that
// an earlier exact producer source already emitted.
func TestStaticClosureVerifyPreservedPublication(t *testing.T) {
	output := os.Getenv("STATIC_CLOSURE_VERIFY_OUTPUT")
	if output == "" {
		t.Skip("explicit existing standalone publication required")
	}
	report, err := VerifyStaticExport(t.Context(), output)
	if err != nil || !report.Complete {
		t.Fatalf("unchanged standalone publication rejected: %v %+v", err, report)
	}
	t.Logf("strict standalone Verify output=%s complete=%t artifacts=%d nativeReads=%d parsedReads=%d", output, report.Complete, report.Artifacts, report.NativeReads, report.ParsedReads)
}

// Supplemental parser unit coverage uses the accepted native shell/diagram/font
// fixture. Actual admitted whiteboards strip standalone styles and use app.css;
// the separate standalone export tests exercise that real path end to end.
func TestStaticClosureInlineFontParserReceipts(t *testing.T) {
	f := staticNavigationStylesFixture(t, "/published/")
	navigation, err := (SurfacePreparer{}).PrepareStaticNavigation(t.Context(), f.requests, f.htmx, f.options)
	if err != nil {
		t.Fatal(err)
	}
	p := staticExportPublication{BasePath: "/published/", Native: f.manifest, Navigation: navigation.Config}
	p.Native.Objects = append([]StaticManifestObject{}, f.manifest.Objects...)
	for i := range p.Native.Objects {
		for _, result := range f.native {
			if p.Native.Objects[i].ExpectedInput == result.descriptor.Input {
				p.Native.Objects[i].Asset = result.Asset
			}
		}
	}
	if len(p.Navigation.Styles) != 1 || len(p.Navigation.Styles[0].Fonts) != 2 || len(p.Navigation.Styles[0].Sources) != 3 {
		t.Fatal("actual native shell/style/font evidence missing")
	}
	check := func(p staticExportPublication) StaticClosureReport {
		v := &staticClosureVerifier{ctx: t.Context(), p: p, files: map[string][]byte{}, entries: map[string]StaticRequestEntry{}, external: map[string]bool{}}
		for path, file := range f.files {
			name, ok := staticClosureFile(p.BasePath, path)
			if !ok {
				t.Fatal("fixture nonportable native object", path)
			}
			v.files[name] = file.Body
		}
		for _, artifact := range f.packages.Artifacts {
			name, ok := staticClosureFile(p.BasePath, artifact.Path)
			if !ok {
				t.Fatal("fixture nonportable package", artifact.Path)
			}
			v.files[name] = artifact.Result.Body
		}
		for _, entry := range f.requests.Config.Entries {
			v.entries[entry.Key] = entry
		}
		for _, entry := range f.requests.Config.Entries {
			if entry.Request.Representation == RepresentationAsset {
				continue
			}
			body, ok := v.fileURL(entry.ObjectURL)
			if !ok {
				t.Fatal("fixture native parent body missing")
			}
			// This accepted shell fixture declares style parents/fonts, rather
			// than the entire application URL graph. Exercise only this parser
			// unit here; full admitted exports still check every emitted URL.
			document, err := html.Parse(bytes.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			var visit func(*html.Node)
			visit = func(node *html.Node) {
				if node.Type == html.ElementNode && node.Data == "style" {
					v.consumeInlineStyle(entry.Key, node)
				}
				for child := node.FirstChild; child != nil; child = child.NextSibling {
					visit(child)
				}
			}
			visit(document)
		}
		v.verifyInlineFonts()
		return v.report
	}
	if report := check(p); len(report.Issues) != 0 {
		t.Fatal("exact native consumed inline receipts rejected", report.Issues)
	}
	for _, test := range []struct {
		name string
		edit func(*staticExportPublication)
	}{
		{"missing-map", func(p *staticExportPublication) { p.Navigation.Styles = nil }},
		{"delivery", func(p *staticExportPublication) { p.Navigation.Styles[0].Delivery = p.Navigation.Styles[0].Original }},
		{"font", func(p *staticExportPublication) {
			p.Navigation.Styles[0].Fonts[0].Source.Descriptor.Output = fragmentcache.DigestOutput([]byte("other font"))
		}},
		{"parent", func(p *staticExportPublication) {
			p.Navigation.Styles[0].Sources[0].Descriptor.Output = fragmentcache.DigestOutput([]byte("other parent"))
		}},
		{"missing-parent", func(p *staticExportPublication) { p.Navigation.Styles[0].Sources = p.Navigation.Styles[0].Sources[:1] }},
		{"font-delivery", func(p *staticExportPublication) {
			p.Navigation.Styles[0].Fonts[0].Delivery.Path = "/borrowed/checkout/font.ttf"
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			altered := closureClonePublication(t, p)
			test.edit(&altered)
			report := check(altered)
			for _, issue := range report.Issues {
				if issue.Code == "inline-font-receipt" {
					return
				}
			}
			t.Fatal("missing consumed-inline-font diagnostic", report.Issues)
		})
	}
}
