package server

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"mime"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/html/charset"
	"golang.org/x/text/encoding"
	"golang.org/x/text/transform"
)

type staticFontEncoding struct {
	codec encoding.Encoding
	bom   []byte
	name  string
}

func decodeStaticFontText(data []byte, media string, svg bool) (string, staticFontEncoding, error) {
	_, params, err := mime.ParseMediaType(media)
	if err != nil {
		return "", staticFontEncoding{}, err
	}
	label := params["charset"]
	bom := []byte(nil)
	payload := data
	switch {
	case bytes.HasPrefix(data, []byte{0, 0, 0xfe, 0xff}) || bytes.HasPrefix(data, []byte{0xff, 0xfe, 0, 0}):
		return "", staticFontEncoding{}, fmt.Errorf("unsupported UTF-32 font stylesheet")
	case bytes.HasPrefix(data, []byte{0xef, 0xbb, 0xbf}):
		label = "utf-8"
		bom = data[:3]
		payload = data[3:]
	case bytes.HasPrefix(data, []byte{0xff, 0xfe}):
		label = "utf-16le"
		bom = data[:2]
		payload = data[2:]
	case bytes.HasPrefix(data, []byte{0xfe, 0xff}):
		label = "utf-16be"
		bom = data[:2]
		payload = data[2:]
	}
	if svg && len(bom) == 0 {
		label, err = staticDocumentEncoding(PrepareResult{SurfaceResponse: SurfaceResponse{Body: data, MediaType: media}, Asset: &AssetMetadata{Class: AssetActive}})
		if err != nil {
			return "", staticFontEncoding{}, err
		}
	}
	if label == "" && !svg && bytes.HasPrefix(data, []byte(`@charset "`)) {
		if end := bytes.Index(data[10:], []byte(`";`)); end >= 0 {
			label = string(data[10 : 10+end])
		}
	}
	if label == "" {
		label = "utf-8"
	}
	codec, name := charset.Lookup(label)
	if name == "" || name == "replacement" || name == "x-user-defined" {
		return "", staticFontEncoding{}, fmt.Errorf("unsupported stylesheet encoding %q", label)
	}
	e := staticFontEncoding{codec: codec, bom: bytes.Clone(bom), name: name}
	if name == "utf-8" {
		if !utf8.Valid(payload) {
			return "", e, fmt.Errorf("invalid UTF-8 font stylesheet")
		}
		return string(payload), e, nil
	}
	decoded, _, err := transform.Bytes(codec.NewDecoder(), payload)
	if err != nil {
		return "", e, err
	}
	// Refuse a lossy decoder/encoder round trip: embedding a font must never
	// repair or change unrelated original stylesheet/XML bytes.
	roundtrip, err := e.encode(string(decoded))
	if err != nil || !bytes.Equal(roundtrip, data) {
		return "", e, fmt.Errorf("stylesheet encoding %s cannot preserve original bytes", name)
	}
	return string(decoded), e, nil
}
func (e staticFontEncoding) encode(text string) ([]byte, error) {
	var data []byte
	var err error
	if e.name == "utf-8" {
		data = []byte(text)
	} else {
		data, _, err = transform.Bytes(e.codec.NewEncoder(), []byte(text))
	}
	if err != nil {
		return nil, err
	}
	return append(bytes.Clone(e.bom), data...), nil
}

// Only style element character data is adapted; geometry, attributes, scripts,
// image references and every other native SVG byte retain their original form.
func staticSVGFonts(text string, replace func(string) (string, error)) (string, error) {
	decoder := xml.NewDecoder(strings.NewReader(text))
	decoder.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) { return input, nil }
	var out strings.Builder
	last := 0
	styleStart := -1
	depth := 0
	styleDepth := 0
	var css strings.Builder
	for {
		before := int(decoder.InputOffset())
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("SVG font style: %w", err)
		}
		after := int(decoder.InputOffset())
		switch t := token.(type) {
		case xml.StartElement:
			depth++
			if t.Name.Local == "style" && (t.Name.Space == "" || t.Name.Space == "http://www.w3.org/2000/svg") {
				if styleStart >= 0 {
					return "", fmt.Errorf("nested SVG style")
				}
				styleStart = after
				styleDepth = depth
				css.Reset()
			}
		case xml.CharData:
			if styleStart >= 0 {
				css.Write([]byte(t))
			}
		case xml.EndElement:
			if styleStart >= 0 && depth == styleDepth {
				adapted, err := staticCSSReplace(css.String(), replace)
				if err != nil {
					return "", err
				}
				if adapted != css.String() {
					out.WriteString(text[last:styleStart])
					if err := xml.EscapeText(&out, []byte(adapted)); err != nil {
						return "", err
					}
					last = before
				}
				styleStart = -1
			}
			depth--
		}
	}
	if last == 0 {
		return text, nil
	}
	out.WriteString(text[last:])
	return out.String(), nil
}
