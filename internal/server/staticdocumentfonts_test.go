package server

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"testing"
)

func TestStaticDocumentsComposeBoundFontReceiptsWithoutChangingNativeAssets(t *testing.T) {
	source, nativeFonts := staticNativeDiagram(t)
	completed := append([]PrepareResult{source}, nativeFonts...)
	fontProjection, err := (SurfacePreparer{}).PrepareStaticFonts(context.Background(), completed, staticFontOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(fontProjection.Resources) != 1 {
		t.Fatal("native SVG font projection missing")
	}
	options := StaticDocumentOptions{BasePath: "/org/repo/", Documents: []StaticDocumentSelection{{Asset: source.Asset.Selection, DocumentPath: "/active/native.html"}}, Fonts: fontProjection.Resources}
	projection, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), completed, options)
	if err != nil {
		t.Fatal(err)
	}
	var payload staticDocumentPayload
	if err = json.Unmarshal(projection.Payload.Body, &payload); err != nil {
		t.Fatal(err)
	}
	entry := payload.Documents["/org/repo/active/native.html"]
	if !bytes.Equal(entry.Bytes, fontProjection.Resources[0].Result.Body) || !reflect.DeepEqual(entry.Asset, *source.Asset) || entry.BaseURL != "/org/repo/pkg/diagrams/native.svg" || entry.MediaType != source.MediaType {
		t.Fatal("adaptation lost native source authority or exact bytes")
	}
	if bytes.Equal(source.Body, entry.Bytes) || svgWithoutStyles(t, source.Body) != svgWithoutStyles(t, entry.Bytes) {
		t.Fatal("font composition did not preserve native geometry")
	}
	plain := options
	plain.Fonts = nil
	original, err := (SurfacePreparer{}).PrepareStaticDocuments(context.Background(), completed, plain)
	if err != nil || original.Payload.descriptor.Input == projection.Payload.descriptor.Input {
		t.Fatal("adapted font payload aliased raw native payload", err)
	}
	for _, mutation := range []string{"duplicate", "missing-source", "wrong-prefix", "wrong-resource", "changed-native-input", "changed-body", "pending"} {
		t.Run(mutation, func(t *testing.T) {
			receipt := fontProjection.Resources[0]
			receipt.Result.Body = bytes.Clone(receipt.Result.Body)
			o := options
			o.Fonts = []StaticFontResource{receipt}
			switch mutation {
			case "duplicate":
				o.Fonts = append(o.Fonts, receipt)
			case "missing-source":
				o.Fonts[0].Source.File = "missing.svg"
			case "wrong-prefix":
				o.BasePath = "/other/"
			case "wrong-resource":
				o.Fonts[0].ResourceURL = "/pkg/alias.svg"
			case "changed-native-input":
				o.Fonts[0].sourceInput = "invalid"
			case "changed-body":
				o.Fonts[0].Result.Body = append(o.Fonts[0].Result.Body, 'x')
			case "pending":
				o.Fonts[0].Result.Completion = SurfacePending
			}
			counter := &staticCSSLookupCounter{}
			result, err := (SurfacePreparer{Cache: counter}).PrepareStaticDocuments(context.Background(), completed, o)
			if err == nil || result.Payload.descriptor != nil || counter.calls != 0 {
				t.Fatal("invalid font receipt reached a lookup or successful payload", counter.calls, err)
			}
		})
	}
}
