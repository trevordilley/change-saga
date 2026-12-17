package docmarkdown

import (
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
	"net/url"
	"strings"
)

const RecordURNPrefix = "urn:change-saga:"
const RecordLinkPrefix = "/records/"

// recordLinkTransformer turns [text](urn:change-saga:...) into a link that opens
// the record. The browser could do nothing with the URN itself.
type recordLinkTransformer struct{}

func (recordLinkTransformer) Transform(document *ast.Document, _ text.Reader, _ parser.Context) {
	_ = ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if link, ok := node.(*ast.Link); ok && entering && strings.HasPrefix(string(link.Destination), RecordURNPrefix) {
			link.Destination = []byte(RecordLinkPrefix + url.PathEscape(string(link.Destination)))
		}
		return ast.WalkContinue, nil
	})
}

func recordLinkTransformerOption() parser.Option {
	return parser.WithASTTransformers(util.Prioritized(recordLinkTransformer{}, 100))
}
