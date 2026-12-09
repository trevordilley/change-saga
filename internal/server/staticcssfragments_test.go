package server

import (
	"context"
	"net/url"
	"strings"
	"testing"
)

func TestStaticCSSFontFragmentsRemainValidURLTokens(t *testing.T) {
	for _, test := range []struct{ source, fragment string }{
		{`url(../fonts/caf%C3%A9%20%23%25.ttf#close\)paren)`, "close)paren"},
		{`url('../fonts/caf%C3%A9%20%23%25.ttf#single\'quote')`, "single'quote"},
		{`url("../fonts/caf%C3%A9%20%23%25.ttf#double\"quote")`, `double"quote`},
	} {
		t.Run(test.fragment, func(t *testing.T) {
			source, font := staticFontFixture(t, "@font-face{src:"+test.source+"}p{color:red}")
			projection, err := (SurfacePreparer{}).PrepareStaticFonts(context.Background(), []PrepareResult{source, font}, staticFontOptions())
			if err != nil {
				t.Fatal(err)
			}
			if len(projection.Resources) != 1 {
				t.Fatal("font projection missing")
			}
			text := string(projection.Resources[0].Result.Body)
			tokens := staticCSSFontURLs(text)
			if len(tokens) != 1 {
				t.Fatal("replacement broke CSS URL token", text)
			}
			value, err := url.Parse(tokens[0].value)
			if err != nil || value.Scheme != "data" || value.Fragment != test.fragment || !strings.HasSuffix(text, "}p{color:red}") {
				t.Fatalf("replacement changed font fragment/CSS grammar: %s (%v)", text, err)
			}
		})
	}
}
