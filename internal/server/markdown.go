package server

import (
	"github.com/twentyideas/changesaga/internal/docmarkdown"
	"github.com/yuin/goldmark"
	"html/template"
)

func markdownWithAnchors(source, namespace string) template.HTML {
	return docmarkdown.Render(source, namespace)
}

func markdownEngine(namespace string) goldmark.Markdown { return docmarkdown.Engine(namespace) }
