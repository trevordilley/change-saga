package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"

	"golang.org/x/net/html"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/theme"
)

const SurfacePageShell SurfaceKind = "page-shell"

// pageRepresentation reduces the live header protocol to a closed semantic
// selection. Header spelling is never a cache identity. Empty shell versions
// always replace the kept shell, even when the browser also supplies empty.
func pageRepresentation(r *http.Request, shellVersion string) Representation {
	if !partialPageRequest(r) {
		return RepresentationFull
	}
	if shellVersion == "" || r.Header.Get("X-Saga-Shell") != shellVersion {
		return RepresentationHXReplacementShell
	}
	return RepresentationHXKeptShell
}

// composePage is the single native compositor for live and prepared pages.
// Selection does not mutate a producer's projection or execute any template.
func composePage(representation Representation, data *pageData) (*pageData, string, error) {
	if data == nil {
		return nil, "", fmt.Errorf("page requires native view data")
	}
	page := *data
	page.StaleShell = false
	switch representation {
	case RepresentationFull:
		return &page, "page", nil
	case RepresentationHXKeptShell:
		return &page, "page-partial", nil
	case RepresentationHXReplacementShell:
		page.StaleShell = true
		return &page, "page-partial", nil
	case RepresentationCore:
		return &page, "page-content", nil
	default:
		return nil, "", fmt.Errorf("unsupported page representation %q", representation)
	}
}

type PageCapability string

const (
	PageStaticReadOnly PageCapability = "static-read-only"
	PageLiveReadOnly   PageCapability = "live-read-only"
)

type PageShellArgs struct {
	Page       SurfaceRequest
	Capability PageCapability
}

func (a PageShellArgs) canonicalSurfaceArgs() ([]byte, error) {
	if a.Capability != PageStaticReadOnly && a.Capability != PageLiveReadOnly {
		return nil, fmt.Errorf("immutable page requires a read-only capability")
	}
	if a.Page.Kind == SurfacePageShell {
		return nil, fmt.Errorf("page shell cannot contain another shell")
	}
	page, err := a.Page.canonical()
	if err != nil {
		return nil, err
	}
	return json.Marshal(struct {
		Page       json.RawMessage
		Capability PageCapability
	}{page, a.Capability})
}
func PageShellRequest(page SurfaceRequest, representation Representation, capability PageCapability) SurfaceRequest {
	return SurfaceRequest{Kind: SurfacePageShell, Representation: representation, LogicalPath: page.LogicalPath, CanonicalArgs: PageShellArgs{Page: page, Capability: capability}}
}

// PageShellData contains exactly the native shell/view selectors, with no file
// roots, request/header bags, resolver handles, rendered prose or live tokens.
// Theme is the validated native theme value, not a path to load after lookup.
// Links remain native logical URLs. Later transport owns prefix remapping.
type PageShellData struct {
	SagaID, SagaTitle                                          string
	Opening                                                    string
	Comparing, EmbeddedDecks, ReviewDeck, ReviewSide, PlanSide bool
	DeckLabel, ReviewCodeHref, ReviewCoverageHref              string
	ShellVersion, PageTitle                                    string
	Nav                                                        []*navNodeView
	Theme                                                      *theme.File
	Response                                                   *PageShellResponseMetadata `json:",omitempty"`
}

// Response policy is explicit native family metadata, never a request/header
// bag. Nil preserves existing family bytes/keys and the common HTML defaults.
// It is serialized with the shell before lookup, so corrected metadata cannot
// alias a descriptor captured without that policy.
type PageShellResponseMetadata struct {
	Status                  int
	MediaType, CacheControl string
}

func (s PageShellData) response(body []byte) (SurfaceResponse, error) {
	metadata := PageShellResponseMetadata{Status: http.StatusOK, MediaType: "text/html; charset=utf-8"}
	if s.Response != nil {
		metadata = *s.Response
		if metadata.Status == 0 {
			metadata.Status = http.StatusOK
		}
		if metadata.MediaType == "" {
			metadata.MediaType = "text/html; charset=utf-8"
		}
	}
	mediaType, _, err := mime.ParseMediaType(metadata.MediaType)
	if err != nil || mediaType != "text/html" {
		return SurfaceResponse{}, fmt.Errorf("page shell requires native HTML response metadata")
	}
	headers := []fragmentcache.Header{{Name: fragmentcache.HeaderVary, Value: pageVary}}
	if metadata.CacheControl != "" {
		headers = append(headers, fragmentcache.Header{Name: fragmentcache.HeaderCacheControl, Value: metadata.CacheControl})
	}
	if err := fragmentcache.ValidateResponseMetadata(metadata.Status, headers, true); err != nil {
		return SurfaceResponse{}, err
	}
	return SurfaceResponse{Completion: SurfaceCompleted, Body: body, MediaType: metadata.MediaType, Status: metadata.Status, Headers: headers}, nil
}

// CapturePageShell copies only shell fields from an existing native projection.
// It never reads content, starts comparisons or executes Markdown/templates.
func CapturePageShell(data *pageData, themeFile *theme.File) (PageShellData, error) {
	if data == nil || data.Saga == nil {
		return PageShellData{}, fmt.Errorf("shell requires Saga identity")
	}
	shell := PageShellData{
		SagaID: data.Saga.Manifest.ID, SagaTitle: data.Saga.Manifest.Title,
		Opening: data.Opening, Comparing: data.Comparing, EmbeddedDecks: data.EmbeddedDecks,
		ReviewDeck: data.ReviewDeck, ReviewSide: data.ReviewSide, PlanSide: data.PlanSide,
		DeckLabel: data.DeckLabel, ReviewCodeHref: data.ReviewCodeHref, ReviewCoverageHref: data.ReviewCoverageHref,
		ShellVersion: data.ShellVersion, PageTitle: data.PageTitle, Nav: data.Nav, Theme: themeFile,
	}
	// Detach every nested navigation/theme slice and pointer. Native nav's
	// private dormant flag is a builder hint, not read by the template helpers.
	encoded, err := json.Marshal(shell)
	if err != nil {
		return PageShellData{}, err
	}
	var owned PageShellData
	err = json.Unmarshal(encoded, &owned)
	return owned, err
}
func (s PageShellData) apply(data *pageData) {
	if data.Saga == nil {
		data.Saga = &saga.Saga{}
	} else {
		copy := *data.Saga
		data.Saga = &copy
	}
	data.Saga.Manifest.ID, data.Saga.Manifest.Title = s.SagaID, s.SagaTitle
	data.Opening, data.Comparing, data.EmbeddedDecks = s.Opening, s.Comparing, s.EmbeddedDecks
	data.ReviewDeck, data.ReviewSide, data.PlanSide = s.ReviewDeck, s.ReviewSide, s.PlanSide
	data.DeckLabel, data.ReviewCodeHref, data.ReviewCoverageHref = s.DeckLabel, s.ReviewCodeHref, s.ReviewCoverageHref
	data.ShellVersion, data.PageTitle, data.Nav = s.ShellVersion, s.PageTitle, s.Nav
}

// PageShellContent is implemented by each native page family with its fixed
// owned input schema. Capture raw inputs before any Markdown/visual/template
// execution. Construct the native read-only projection only on a cache miss.
// No mutable controls, tokens, file reads or borrowed capture roots may be
// hidden in the projection builder. Expensive lazy surfaces stay lazy.
type PageShellContent interface {
	SurfaceInputs
	pageContent(context.Context, PageCapability) (*pageData, error)
	discoverPageReads(context.Context, []byte) ([]SurfaceRequest, error)
}
type PageShellCapture struct {
	Shell        PageShellData
	Content      PageShellContent
	Dependencies []SurfaceRequest
}
type PageShellProducer struct {
	Capture func(context.Context, CapturedViewContext, SurfaceRequest, PageCapability) (PageShellCapture, error)
}

var _ SurfaceProducer = PageShellProducer{}

// PageShellCatalog wraps a family's finite page selections, not its lazy
// endpoint catalog. It performs no capture, rendering or source comparison.
// The same caller-selected normal store owns all resulting representations.
type PageShellCatalog struct {
	Pages      ReadSurfaceCatalog
	Capability PageCapability
}

var _ ReadSurfaceCatalog = PageShellCatalog{}

func (c PageShellCatalog) EnumerateReadSurfaces(ctx context.Context, view CapturedViewContext, yield func(CatalogSurface) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if c.Pages == nil {
		return fmt.Errorf("shell catalog requires native page selections")
	}
	return c.Pages.EnumerateReadSurfaces(ctx, view, func(page CatalogSurface) error {
		for _, request := range PageShellRepresentations(page.Request, c.Capability) {
			if err := ctx.Err(); err != nil {
				return err
			}
			if _, err := request.canonical(); err != nil {
				return err
			}
			if err := yield(CatalogSurface{Request: request, Use: page.Use}); err != nil {
				return err
			}
		}
		return nil
	})
}

type pageShellInputs struct {
	shell   []byte
	content PageShellContent
}

func (i pageShellInputs) preparesSurfaceInputs() bool {
	composition, ok := i.content.(surfaceInputComposer)
	return ok && composition.preparesSurfaceInputs()
}

func (i pageShellInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	values := []fragmentcache.InputValue{{Name: "page-shell", Value: i.shell}}
	content, err := i.content.canonicalSurfaceInputs()
	if err != nil {
		return nil, err
	}
	for _, value := range content {
		values = append(values, fragmentcache.InputValue{Name: "page-content/" + value.Name, Value: value.Value})
	}
	return values, nil
}
func (p PageShellProducer) DescribeSurface(ctx context.Context, view CapturedViewContext, request SurfaceRequest) (SurfaceSpec, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceSpec{}, err
	}
	args, ok := request.CanonicalArgs.(PageShellArgs)
	if !ok || request.Kind != SurfacePageShell || request.LogicalPath != args.Page.LogicalPath {
		return SurfaceSpec{}, fmt.Errorf("unsupported page shell selection")
	}
	if _, _, err := composePage(request.Representation, &pageData{}); err != nil {
		return SurfaceSpec{}, err
	}
	if _, err := request.canonical(); err != nil {
		return SurfaceSpec{}, err
	}
	if p.Capture == nil {
		return SurfaceSpec{}, fmt.Errorf("page shell requires native capture")
	}
	capture, err := p.Capture(ctx, view, args.Page, args.Capability)
	if err != nil {
		return SurfaceSpec{}, err
	}
	if capture.Content == nil {
		return SurfaceSpec{}, fmt.Errorf("page shell requires owned content inputs")
	}
	if _, err := capture.Shell.response(nil); err != nil {
		return SurfaceSpec{}, err
	}
	if request.Representation == RepresentationHXKeptShell && capture.Shell.ShellVersion == "" {
		return SurfaceSpec{}, fmt.Errorf("an unknown shell version cannot be kept")
	}
	shell, err := json.Marshal(capture.Shell)
	if err != nil {
		return SurfaceSpec{}, err
	}
	if err := ctx.Err(); err != nil {
		return SurfaceSpec{}, err
	}
	return NewSurfaceSpec(request, pageShellInputs{shell: shell, content: capture.Content}, narrativeRenderer(), capture.Dependencies)
}
func (p PageShellProducer) RenderSurface(ctx context.Context, spec SurfaceSpec) (SurfaceResponse, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	inputs, ok := spec.OwnedInputs.(pageShellInputs)
	args, valid := spec.CanonicalArgs.(PageShellArgs)
	if !ok || !valid || spec.Kind != SurfacePageShell {
		return SurfaceResponse{}, fmt.Errorf("invalid page shell inputs")
	}
	data, err := inputs.content.pageContent(ctx, args.Capability)
	if err != nil {
		return SurfaceResponse{}, err
	}
	if data != nil && data.Error != "" {
		return SurfaceResponse{}, fmt.Errorf("native page failed: %s", data.Error)
	}
	page, name, err := composePage(spec.Representation, data)
	if err != nil {
		return SurfaceResponse{}, err
	}
	var shell PageShellData
	if err := json.Unmarshal(inputs.shell, &shell); err != nil {
		return SurfaceResponse{}, err
	}
	shell.apply(page)
	var body bytes.Buffer
	rng := gitdiff.Range{}
	if shell.Comparing {
		rng.Against = "HEAD"
	}
	tmpl, err := newPageTemplateFor(rng)
	if err != nil {
		return SurfaceResponse{}, err
	}
	if err := tmpl.ExecuteTemplate(&body, name, page); err != nil {
		return SurfaceResponse{}, err
	}
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	// Catch accidental live native review projections. This is an invariant
	// check, not an HTML sanitizer: families own read-only view construction.
	if err := validateImmutablePage(ctx, body.Bytes()); err != nil {
		return SurfaceResponse{}, err
	}
	return shell.response(body.Bytes())
}

func validateImmutablePage(ctx context.Context, body []byte) error {
	tokens := html.NewTokenizer(bytes.NewReader(body))
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		switch tokens.Next() {
		case html.ErrorToken:
			if err := tokens.Err(); err != io.EOF {
				return err
			}
			return nil
		case html.StartTagToken, html.SelfClosingTagToken:
			tag := tokens.Token()
			for _, attribute := range tag.Attr {
				mutation := false
				switch attribute.Key {
				case "hx-post", "hx-put", "hx-patch", "hx-delete",
					"data-hx-post", "data-hx-put", "data-hx-patch", "data-hx-delete",
					"data-review-token", "data-review-annotation-toggle", "data-review-annotation-toolbox",
					"data-review-decision-form", "data-review-comment-form", "data-review-reply-form":
					mutation = true
				case "method":
					mutation = tag.Data == "form" && strings.EqualFold(attribute.Val, "post")
				case "formmethod":
					mutation = (tag.Data == "button" || tag.Data == "input") && strings.EqualFold(attribute.Val, "post")
				case "name":
					mutation = tag.Data == "input" && strings.EqualFold(attribute.Val, "token")
				}
				if mutation {
					return fmt.Errorf("immutable page contains native mutation controls or tokens")
				}
			}
		}
	}
}

func (p PageShellProducer) DiscoverReadDependencies(ctx context.Context, spec SurfaceSpec, body []byte) ([]SurfaceRequest, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	inputs, ok := spec.OwnedInputs.(pageShellInputs)
	if !ok {
		return nil, fmt.Errorf("invalid page shell inputs")
	}
	return inputs.content.discoverPageReads(ctx, body)
}

// PageShellRepresentations includes both HX answers independently of a browser's
// current shell. Family catalogs wrap their semantic selections with this set;
// complete graph closure and transport packaging belong to later peers.
func PageShellRepresentations(page SurfaceRequest, capability PageCapability) []SurfaceRequest {
	requests := make([]SurfaceRequest, 0, 4)
	for _, representation := range []Representation{RepresentationFull, RepresentationHXKeptShell, RepresentationHXReplacementShell, RepresentationCore} {
		requests = append(requests, PageShellRequest(page, representation, capability))
	}
	return requests
}
