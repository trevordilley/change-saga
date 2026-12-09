package diagram

import (
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

func svgAttributes(t *testing.T, svg []byte) map[string]map[string]string {
	t.Helper()
	out := map[string]map[string]string{}
	decoder := xml.NewDecoder(strings.NewReader(string(svg)))
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if e, ok := token.(xml.StartElement); ok {
			attrs := map[string]string{}
			for _, a := range e.Attr {
				attrs[a.Name.Local] = a.Value
			}
			if attrs["id"] != "" {
				out[attrs["id"]] = attrs
			}
		}
	}
	return out
}
func TestAbstractionPrimitiveRepresentationLayers(t *testing.T) {
	d := expansionDoc()
	d.Abstraction.InitialLevel = "detail"
	d.Elements[0].Abstraction = &ElementAbstraction{Through: "abstract"}
	before, _ := Encode(d)
	svg, err := Render(d, Options{Interactive: true})
	if err != nil {
		t.Fatal(err)
	}
	attrs := svgAttributes(t, svg)
	if attrs["region"]["opacity"] != "0" || attrs["child"]["opacity"] != "1" || attrs["child"]["data-abstraction-representation"] != "region/child" {
		t.Fatal("paint visibility incorrect", attrs)
	}
	// A child may share a geometric parent while the parent's own paint is hidden.
	decoder := xml.NewDecoder(strings.NewReader(string(svg)))
	ids := []string{}
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		switch e := token.(type) {
		case xml.StartElement:
			id := ""
			for _, a := range e.Attr {
				if a.Name.Local == "id" {
					id = a.Value
				}
			}
			if id == "child" {
				for _, ancestor := range ids {
					if ancestor == "region" {
						t.Fatal("child paint remains under hidden parent paint")
					}
				}
			}
			ids = append(ids, id)
		case xml.EndElement:
			ids = ids[:len(ids)-1]
		}
	}
	if !strings.Contains(string(svg), `data-abstraction-transform="region" transform="translate(100 50)"`) {
		t.Fatal("geometric transform lost")
	}
	after, _ := Encode(d)
	if string(before) != string(after) {
		t.Fatal("render changed authored data")
	}
}
func TestAbstractionFixedPrimitiveDetail(t *testing.T) {
	d := abstractionDoc()
	d.Abstraction.Levels = d.Abstraction.Levels[:1]
	d.Elements = []Element{
		{ID: "old-overview", Kind: "text", Label: "Overview", Width: 200, Height: 50, Style: "normal", Visibility: "overview"},
		{ID: "old-detail", Kind: "node", Shape: "entity", Label: "Entity", Width: 300, Height: 200, Style: "normal", Visibility: "detail", Summary: "Legacy summary", Fields: Fields{{Name: "id", Type: "ID"}}},
		{ID: "note", Kind: "sticky", Label: "Note", X: 400, Width: 100, Height: 100, Style: "normal"},
		{ID: "code", Kind: "code", Code: "run()", X: 550, Width: 200, Height: 100, Style: "code"},
	}
	svg, err := Render(d, Options{Interactive: true})
	if err != nil {
		t.Fatal(err)
	}
	attrs := svgAttributes(t, svg)
	if attrs["old-overview"]["opacity"] != "0" || attrs["old-detail"]["opacity"] != "1" || attrs["old-overview"]["aria-hidden"] != "true" {
		t.Fatal("fixed detail precedence lost")
	}
	if strings.Contains(string(svg), `data-diagram-summary="entity"`) || strings.Contains(string(svg), `data-diagram-detail="entity"`) {
		t.Fatal("entity retained a second scale-controlled presentation")
	}
	if !strings.Contains(string(svg), `data-field="id"`) {
		t.Fatal("authored field detail omitted")
	}
	d.Abstraction = nil
	ordinary, err := Render(d, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(ordinary), "data-abstraction-") || !strings.Contains(string(ordinary), `data-diagram-summary="entity"`) {
		t.Fatal("ordinary legacy presentation changed")
	}
}
