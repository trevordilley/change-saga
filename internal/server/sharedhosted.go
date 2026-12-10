package server

// Hosted delivery is an explicit derived contract. It never changes a native
// descriptor, claims complete export closure, or captures sources on the host.
import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"golang.org/x/net/html"
)

const SharedHostedAdapter = "shared-hosted-v1"
const sharedHostedNamespace = "_saga/shared-hosted/"

//go:embed sharedhosted_provider.js
var sharedHostedProvider []byte

// html/template rewrites its parse tree on first execution; freeze the source
// identity during initialization so cache keys never depend on render order.
var sharedHostedEntryTemplateIdentity = staticEntryTemplate.Tree.Root.String()

type SharedHostedRoute struct {
	Key           string                 `json:"key"`
	Request       StaticRequest          `json:"request"`
	Selector      string                 `json:"selector"`
	ExpectedInput fragmentcache.InputKey `json:"expected_input,omitempty"`
	Surface       fragmentcache.Surface  `json:"surface"`
	Renderer      fragmentcache.Renderer `json:"renderer"`
	ReceiptURL    string                 `json:"receipt_url"`
	BindingURL    string                 `json:"binding_url,omitempty"`
}
type SharedHostedConfig struct {
	Adapter   string                      `json:"adapter"`
	Context   fragmentcache.ContextKey    `json:"context"`
	Routes    []SharedHostedRoute         `json:"routes"`
	Admission []SharedHostedAdmissionRule `json:"admission,omitempty"`
}
type SharedHostedOptions struct {
	BasePath string
	// Optional immutable same-origin raw-object root shared across view prefixes.
	ObjectBasePath  string
	NativeAbsences  []StaticNativeAbsence
	RecordRedirects []StaticRecordRedirect
	AnchorIndex     *StaticAnchorIndex
}

type SharedHostedProjection struct {
	Context    fragmentcache.ContextKey
	Requests   StaticRequestProjection
	HTMX       StaticHTMXProjection
	Navigation StaticNavigationProjection
	Provider   StaticRequestArtifact
	binding    fragmentcache.OutputDigest
}

// Artifacts returns the common bootstrap in dependency order, launcher last.
// Persist with the original owner's EnsurePersist, then publish exact Path,
// MediaType and bytes conditionally. No complete manifest is produced.
func (p SharedHostedProjection) Artifacts() []StaticRequestArtifact {
	return []StaticRequestArtifact{p.Provider, p.Requests.Initializer, p.Requests.Bootstrap, p.HTMX.Initializer, p.HTMX.Bootstrap, p.Navigation.Initializer, p.Navigation.Bootstrap, p.Navigation.Launcher}
}

func sharedHostedContext(c fragmentcache.SnapshotContext) (fragmentcache.ContextKey, error) {
	if c.Validate() != nil || c.Snapshot.Kind != fragmentcache.CommittedSnapshot || c.Source != nil && c.Source.Snapshot.Kind != fragmentcache.CommittedSnapshot {
		return "", fmt.Errorf("hosted delivery requires captured committed context")
	}
	return c.Key()
}
func sharedHostedSpec(spec SurfaceSpec) (StaticRequest, error) {
	r := NewStaticRouteRegistry()
	if err := r.Register(spec, sharedHostedProducer{}); err != nil {
		return StaticRequest{}, err
	}
	request, err := NativeStaticRequest(spec.SurfaceRequest)
	if err != nil {
		return request, err
	}
	if err = r.Bind(request, spec.SurfaceRequest); err != nil {
		return request, err
	}
	key, _ := request.Key()
	return r.requests[key], nil
}

// PrepareSharedHosted freezes explicit owned native selectors and input keys
// before rendering. Lazy outputs may be absent. The catalog is finite, but its
// readiness is resolved on demand; this does not call ExportStatic/Prepare.
func (p SurfacePreparer) PrepareSharedHosted(ctx context.Context, captured fragmentcache.SnapshotContext, specs []SurfaceSpec, base string) (SharedHostedProjection, error) {
	return p.PrepareSharedHostedWithOptions(ctx, captured, specs, SharedHostedOptions{BasePath: base})
}

// PrepareSharedHostedWithOptions preserves explicit native absence, record
// redirect and anchor receipts from the same captured view without inferring
// those contracts from surface DTO strings.
func (p SurfacePreparer) PrepareSharedHostedWithOptions(ctx context.Context, captured fragmentcache.SnapshotContext, specs []SurfaceSpec, options SharedHostedOptions) (SharedHostedProjection, error) {
	base := options.BasePath
	key, err := sharedHostedContext(captured)
	if err != nil {
		return SharedHostedProjection{}, err
	}
	if !staticDocumentBasePath(base) {
		return SharedHostedProjection{}, fmt.Errorf("hosted delivery requires canonical base path")
	}
	if _, err = staticRequestObjectBase(base, options.ObjectBasePath); err != nil {
		return SharedHostedProjection{}, err
	}
	config := StaticRequestConfig{Adapter: StaticRequestAdapter, BasePath: base, ObjectBasePath: options.ObjectBasePath, Entries: []StaticRequestEntry{}, QueryNames: map[string][]string{}, NativeAbsences: []StaticNativeAbsence{}, RecordRedirects: []StaticRecordRedirect{}, Hosted: &SharedHostedConfig{Adapter: SharedHostedAdapter, Context: key, Routes: []SharedHostedRoute{}}}
	seen := map[string]bool{}
	for _, spec := range specs {
		if err := ctx.Err(); err != nil {
			return SharedHostedProjection{}, err
		}
		request, e := sharedHostedSpec(spec)
		if e != nil {
			return SharedHostedProjection{}, e
		}
		k, _ := request.Key()
		if seen[k] {
			return SharedHostedProjection{}, fmt.Errorf("duplicate hosted request %s", k)
		}
		seen[k] = true
		config.QueryNames[request.Path] = append([]string{}, staticQueryNames(request.Path)...)
		path := base + sharedHostedNamespace + string(key)[strings.LastIndex(string(key), ":")+1:] + "/routes/" + staticDocumentHash([]byte(k)) + ".json"
		config.Hosted.Routes = append(config.Hosted.Routes, SharedHostedRoute{Key: k, Request: request, Selector: spec.canonicalRequest, ExpectedInput: spec.InputFingerprint, Surface: spec.Surface, Renderer: spec.Renderer, ReceiptURL: path})
	}
	return p.prepareSharedHostedConfig(ctx, captured, key, config, options)
}

func (p SurfacePreparer) prepareSharedHostedConfig(ctx context.Context, captured fragmentcache.SnapshotContext, key fragmentcache.ContextKey, config StaticRequestConfig, options SharedHostedOptions) (SharedHostedProjection, error) {
	base := config.BasePath
	var err error
	seen, selectors := map[string]bool{}, map[string]bool{}
	for _, ref := range config.Hosted.Routes {
		seen[ref.Key] = true
		selectors[ref.Selector] = true
	}
	for _, absence := range options.NativeAbsences {
		if err := absence.Validate(); err != nil {
			return SharedHostedProjection{}, err
		}
		k, _ := absence.Request.Key()
		if seen[k] {
			return SharedHostedProjection{}, fmt.Errorf("native absence collides with body route")
		}
		seen[k] = true
		config.NativeAbsences = append(config.NativeAbsences, absence)
		config.QueryNames[absence.Request.Path] = append([]string{}, staticQueryNames(absence.Request.Path)...)
	}
	redirectPaths := map[string]bool{}
	for _, redirect := range options.RecordRedirects {
		if redirectPaths[redirect.Path] {
			return SharedHostedProjection{}, fmt.Errorf("duplicate native redirect")
		}
		redirectPaths[redirect.Path] = true
		if err := redirect.Validate(); err != nil {
			return SharedHostedProjection{}, err
		}
		config.RecordRedirects = append(config.RecordRedirects, redirect)
	}
	if options.AnchorIndex != nil {
		if options.AnchorIndex.SagaID != captured.SagaID {
			return SharedHostedProjection{}, fmt.Errorf("anchor index differs from captured Saga")
		}
		if err := options.AnchorIndex.Validate(); err != nil {
			return SharedHostedProjection{}, err
		}
		for _, anchor := range options.AnchorIndex.Entries {
			if !selectors[anchor.Selector] {
				return SharedHostedProjection{}, fmt.Errorf("anchor lacks captured native route")
			}
		}
		config.AnchorIndex, err = cloneStaticAnchorIndex(options.AnchorIndex)
		if err != nil {
			return SharedHostedProjection{}, err
		}
		config.QueryNames["/api/locate"] = staticQueryNames("/api/locate")
	}
	sort.Slice(config.Hosted.Routes, func(i, j int) bool { return config.Hosted.Routes[i].Key < config.Hosted.Routes[j].Key })
	if config.Hosted.Adapter == SharedHostedDynamicAdapter {
		metadata, e := json.Marshal(config)
		if e != nil {
			return SharedHostedProjection{}, e
		}
		if int64(len(metadata)) > fragmentcache.MaxSharedRecordBytes {
			return SharedHostedProjection{}, fmt.Errorf("dynamic bootstrap exceeds metadata record limit")
		}
	}
	requests, err := p.prepareStaticRequestConfig(ctx, config)
	if err != nil {
		return SharedHostedProjection{}, err
	}
	htmx, err := p.PrepareStaticHTMX(ctx, requests, nil)
	if err != nil {
		return SharedHostedProjection{}, err
	}
	provider, err := p.prepareSharedHostedArtifact(ctx, base, "provider", "", sharedHostedProvider, staticRequestMediaType)
	if err != nil {
		return SharedHostedProjection{}, err
	}
	launcher := base + staticNavigationNamespace + string(key)[strings.LastIndex(string(key), ":")+1:] + "/index.html"
	navigation, err := p.PrepareStaticNavigation(ctx, requests, htmx, StaticNavigationOptions{LauncherPath: launcher, HostedProvider: &provider})
	if err != nil {
		return SharedHostedProjection{}, err
	}
	projection := SharedHostedProjection{Context: key, Requests: requests, HTMX: htmx, Navigation: navigation, Provider: provider}
	projection.binding, err = sharedHostedPublicationBinding(key, requests.Config, projection.Artifacts())
	return projection, err
}

type SharedHostedUnit struct {
	Spec   SurfaceSpec
	Result PrepareResult
}
type SharedHostedReadyOptions struct {
	// Units include the requested object and its mandatory delivery prerequisites.
	// Lazy panels need not be included. Package projections retain existing
	// active-document isolation, stylesheet rewriting and font contracts.
	Units []SharedHostedUnit
	// Required exact input bindings for included units in declaration mode.
	Declarations []SharedHostedSelectionProjection
	Bindings     []SharedHostedInputBindingProjection
	Packages     *StaticPackageProjection
	NativeFonts  []PrepareResult
}
type SharedHostedReadyReceipt struct {
	Adapter   string                     `json:"adapter"`
	Context   fragmentcache.ContextKey   `json:"context"`
	Key       string                     `json:"key"`
	Entries   []StaticRequestEntry       `json:"entries"`
	Shells    []StaticHTMXShellEntry     `json:"shells"`
	Resources []StaticNavigationResource `json:"resources"`
	Styles    []StaticNavigationStyle    `json:"styles"`
}
type SharedHostedReady struct {
	// Entry is advertised only after the ready receipt. It reuses entry-v3.
	Entry *StaticRequestArtifact
	// Objects must be durably published before Receipt. Active originals are
	// inert asset_payload data only and never appear among HTTP object files.
	Selections    []StaticRequestArtifact
	InputBindings []StaticRequestArtifact
	Objects       []StaticRequestArtifact
	Receipt       StaticRequestArtifact
	catalogInput  fragmentcache.InputKey
	binding       fragmentcache.OutputDigest
}

// Artifacts returns prerequisites, ready receipt and finally the public entry.
func (r SharedHostedReady) Artifacts() []StaticRequestArtifact {
	artifacts := append([]StaticRequestArtifact{}, r.Selections...)
	artifacts = append(artifacts, r.InputBindings...)
	artifacts = append(artifacts, r.Objects...)
	artifacts = append(artifacts, r.Receipt)
	if r.Entry != nil {
		artifacts = append(artifacts, *r.Entry)
	}
	return artifacts
}

// PrepareSharedHostedReady consumes existing native specs/results and sealed
// package projections, without rendering pages or touching a source checkout.
// A returned receipt is an advertisement: publish it only after every Objects
// prerequisite and the common bootstrap are durable at their exact MIME/path.
func (p SurfacePreparer) PrepareSharedHostedReady(ctx context.Context, captured fragmentcache.SnapshotContext, projection SharedHostedProjection, request StaticRequest, options SharedHostedReadyOptions) (SharedHostedReady, error) {
	contextKey, err := sharedHostedContext(captured)
	if err != nil {
		return SharedHostedReady{}, err
	}
	config := projection.Requests.Config
	if config.Hosted == nil || (config.Hosted.Adapter != SharedHostedAdapter && config.Hosted.Adapter != SharedHostedDeclarationsAdapter && config.Hosted.Adapter != SharedHostedDynamicAdapter) || contextKey != projection.Context || config.Hosted.Context != contextKey {
		return SharedHostedReady{}, fmt.Errorf("hosted ready context differs")
	}
	encoded, _ := json.Marshal(config)
	catalogBody := []byte(fmt.Sprintf(staticRequestInitializer, encoded))
	catalogSpec, e := NewSurfaceSpec(SurfaceRequest{Kind: "static-request-projection", Representation: RepresentationAsset, LogicalPath: projection.Requests.Initializer.Path, CanonicalArgs: staticRequestArgs{Kind: "initializer"}}, staticRequestInputs{Adapter: StaticRequestAdapter, BasePath: config.BasePath, Kind: "initializer", Body: bytes.Clone(catalogBody)}, staticRequestRenderer(), nil)
	if e != nil || !staticNavigationReceipt(projection.Requests.Initializer.Result, catalogSpec, catalogBody) {
		return SharedHostedReady{}, fmt.Errorf("edited hosted catalog")
	}
	key, err := request.Key()
	if err != nil {
		return SharedHostedReady{}, err
	}
	refs := map[string]SharedHostedRoute{}
	for _, ref := range config.Hosted.Routes {
		refs[ref.Key] = ref
	}
	if config.Hosted.Adapter == SharedHostedDynamicAdapter {
		seenDeclarations := map[string]bool{}
		for _, declaration := range options.Declarations {
			if err := sharedHostedValidateSelection(projection, declaration); err != nil {
				return SharedHostedReady{}, err
			}
			ref := declaration.Declaration.Route
			if seenDeclarations[ref.Key] {
				return SharedHostedReady{}, fmt.Errorf("duplicate native selection declaration")
			}
			seenDeclarations[ref.Key] = true
			if old, exists := refs[ref.Key]; exists && old.Selector != ref.Selector {
				return SharedHostedReady{}, fmt.Errorf("conflicting native declaration")
			}
			refs[ref.Key] = ref
		}
	} else if len(options.Declarations) > 0 {
		return SharedHostedReady{}, fmt.Errorf("selection objects require dynamic mode")
	}
	target, ok := refs[key]
	if !ok {
		return SharedHostedReady{}, fmt.Errorf("request is outside captured hosted catalog")
	}
	receipt := SharedHostedReadyReceipt{Adapter: config.Hosted.Adapter, Context: contextKey, Key: key, Entries: []StaticRequestEntry{}, Shells: []StaticHTMXShellEntry{}, Resources: []StaticNavigationResource{}, Styles: []StaticNavigationStyle{}}
	ready := SharedHostedReady{Objects: []StaticRequestArtifact{}}
	bound := map[string]SharedHostedInputBindingProjection{}
	if config.Hosted.Adapter == SharedHostedDeclarationsAdapter || config.Hosted.Adapter == SharedHostedDynamicAdapter {
		for _, binding := range options.Bindings {
			if err := sharedHostedValidateInputBindingWithRefs(projection, binding, refs); err != nil {
				return ready, err
			}
			k := binding.Binding.Key
			if _, exists := bound[k]; exists {
				return ready, fmt.Errorf("duplicate declared input binding")
			}
			bound[k] = binding
		}
	} else if len(options.Bindings) > 0 {
		return ready, fmt.Errorf("input bindings require declared-selection mode")
	}
	usedBindings := map[string]bool{}
	seen := map[string]bool{}
	for _, unit := range options.Units {
		if err := ctx.Err(); err != nil {
			return SharedHostedReady{}, err
		}
		logical, e := sharedHostedSpec(unit.Spec)
		if e != nil {
			return ready, e
		}
		k, _ := logical.Key()
		ref, ok := refs[k]
		if ok && (config.Hosted.Adapter == SharedHostedDeclarationsAdapter || config.Hosted.Adapter == SharedHostedDynamicAdapter) {
			binding, exists := bound[k]
			if !exists {
				return ready, fmt.Errorf("missing exact declared input binding for %s", k)
			}
			ref.ExpectedInput = binding.Binding.ExpectedInput
			usedBindings[k] = true
		}
		result := unit.Result
		if !ok || seen[k] || ref.Selector != unit.Spec.canonicalRequest || ref.ExpectedInput != unit.Spec.InputFingerprint || !staticHTMXCompletedReceipt(result) || result.descriptor.Input != ref.ExpectedInput || result.descriptor.Surface != ref.Surface || result.descriptor.Renderer != ref.Renderer {
			return SharedHostedReady{}, fmt.Errorf("hosted unit differs from captured native input/body receipt")
		}
		seen[k] = true
		response, e := staticNativeHTTPResponse(ref.Selector, *result.descriptor)
		if e != nil {
			return ready, e
		}
		if response.Status >= 300 || response.Status == 202 {
			return ready, fmt.Errorf("hosted ready requires successful completed native object")
		}
		objectRoot := config.ObjectBasePath
		if objectRoot == "" {
			objectRoot = config.BasePath + sharedHostedNamespace + "objects/"
		}
		deliveryMedia := result.MediaType
		if result.Asset == nil {
			deliveryMedia = "application/octet-stream"
		}
		path := objectRoot + strings.TrimPrefix(string(result.OutputDigest), "sha256:") + "/" + staticDocumentHash([]byte(deliveryMedia)) + ".bin"
		entry := StaticRequestEntry{Key: k, Request: logical, Selector: ref.Selector, ExpectedInput: ref.ExpectedInput, Descriptor: *result.descriptor, Response: response, ObjectURL: path}
		if result.Asset != nil && authoredClass(result.MediaType) == AssetActive {
			if err := validateStaticDocumentAsset(result); err != nil {
				return ready, err
			}
			entry.AssetPayload = &StaticRequestAssetPayload{Bytes: bytes.Clone(result.Body)}
		} else {
			object := StaticRequestArtifact{Path: path, Result: result}
			if result.Asset == nil {
				object, e = p.prepareSharedHostedArtifact(ctx, config.BasePath, "native-container", path, result.Body, deliveryMedia)
				if e != nil {
					return ready, e
				}
			}
			ready.Objects = append(ready.Objects, object)
		}
		receipt.Entries = append(receipt.Entries, entry)
		if logical.Representation == RepresentationHXKeptShell || logical.Representation == RepresentationHXReplacementShell {
			shell, e := CaptureStaticHTMXShell(unit.Spec, result)
			if e != nil {
				return ready, e
			}
			var fact staticHTMXShellReceipt
			if e = json.Unmarshal(shell.receipt, &fact); e != nil {
				return ready, e
			}
			receipt.Shells = append(receipt.Shells, StaticHTMXShellEntry{Key: k, Input: ref.ExpectedInput, Output: result.OutputDigest, Version: fact.Version})
		}
	}
	bindingKeys := []string{}
	for k := range usedBindings {
		bindingKeys = append(bindingKeys, k)
	}
	sort.Strings(bindingKeys)
	for _, k := range bindingKeys {
		if config.Hosted.Adapter == SharedHostedDynamicAdapter {
			found := false
			for _, declaration := range options.Declarations {
				if declaration.Declaration.Route.Key == k {
					ready.Selections = append(ready.Selections, declaration.Artifact)
					found = true
					break
				}
			}
			if !found {
				return SharedHostedReady{}, fmt.Errorf("missing native selection declaration for %s", k)
			}
		}
		ready.InputBindings = append(ready.InputBindings, bound[k].Artifact)
	}
	if !seen[key] {
		return SharedHostedReady{}, fmt.Errorf("requested route is not completed")
	}
	partial := config
	partial.Entries = receipt.Entries
	sources := []PrepareResult{}
	for _, unit := range options.Units {
		if unit.Result.Asset == nil && strings.HasPrefix(unit.Result.MediaType, "text/html;") {
			sources = append(sources, unit.Result)
		}
	}
	if err = sharedHostedMandatoryAssets(partial, sources); err != nil {
		return ready, err
	}
	receipt.Resources, err = staticNavigationPackageResources(partial, options.Packages)
	if err != nil {
		return ready, err
	}
	if receipt.Resources == nil {
		receipt.Resources = []StaticNavigationResource{}
	}
	receipt.Styles, err = staticNavigationStyles(partial, receipt.Resources, options.Packages, sources, options.NativeFonts)
	if err != nil {
		return ready, err
	}
	if receipt.Styles == nil {
		receipt.Styles = []StaticNavigationStyle{}
	}
	for _, entry := range receipt.Entries {
		if entry.AssetPayload != nil {
			found := false
			for _, resource := range receipt.Resources {
				if resource.NativeInput == entry.ExpectedInput {
					found = true
					break
				}
			}
			if !found {
				return ready, fmt.Errorf("active native asset requires completed isolated package delivery")
			}
		}
	}
	if options.Packages != nil {
		for _, a := range options.Packages.Artifacts {
			ready.Objects = append(ready.Objects, StaticRequestArtifact{Path: a.Path, Result: a.Result})
		}
	}
	sort.Slice(receipt.Entries, func(i, j int) bool { return receipt.Entries[i].Key < receipt.Entries[j].Key })
	body, err := json.Marshal(receipt)
	if err != nil {
		return ready, err
	}
	if config.Hosted.Adapter == SharedHostedDynamicAdapter && int64(len(body)) > fragmentcache.MaxSharedRecordBytes {
		return SharedHostedReady{}, fmt.Errorf("dynamic ready receipt exceeds metadata record limit")
	}
	ready.Receipt, err = p.prepareSharedHostedArtifact(ctx, config.BasePath, "ready", target.ReceiptURL, body, "application/json; charset=utf-8")
	if err != nil {
		return ready, err
	}
	if request.Representation == RepresentationFull {
		file, e := staticEntryFile(request.Path)
		if e != nil {
			return ready, e
		}
		launcher := config.BasePath + staticNavigationNamespace + string(contextKey)[strings.LastIndex(string(contextKey), ":")+1:] + "/index.html"
		if projection.Navigation.Launcher.Path != launcher {
			return ready, fmt.Errorf("hosted launcher differs from captured context")
		}
		fallback := url.URL{Path: launcher}
		q := fallback.Query()
		q.Set(StaticEntryRequestParameter, request.Path)
		fallback.RawQuery = q.Encode()
		entry := StaticEntry{LogicalURL: request.Path, Target: launcher, Prefix: strings.TrimSuffix(config.BasePath, "/")}
		var rendered bytes.Buffer
		if e = staticEntryTemplate.Execute(&rendered, struct {
			StaticEntry
			Fallback string
		}{entry, fallback.String()}); e != nil {
			return ready, e
		}
		a, e := p.prepareSharedHostedArtifact(ctx, config.BasePath, "entry", config.BasePath+file, rendered.Bytes(), "text/html; charset=utf-8")
		if e != nil {
			return ready, e
		}
		ready.Entry = &a
	}
	ready.catalogInput = projection.Requests.Initializer.Result.descriptor.Input
	ready.binding, err = sharedHostedPublicationBinding(contextKey, ready.catalogInput, ready.Artifacts())
	return ready, err
}

// Only immediate resource attributes gate a page. Lazy data/hx requests remain
// independent native routes, allowing a ready page before graph completion.
func sharedHostedMandatoryAssets(config StaticRequestConfig, sources []PrepareResult) error {
	entries := map[string]bool{}
	for _, entry := range config.Entries {
		entries[entry.Key] = true
	}
	return sharedHostedVisitMandatoryAssets(sources, func(request StaticRequest) error {
		key, err := request.Key()
		if err != nil {
			return err
		}
		if !entries[key] {
			return fmt.Errorf("mandatory native resource is not ready: %s", key)
		}
		return nil
	})
}

// This delivery-only scan is shared by readiness validation and runtime
// assembly. Lazy href/hx/data reads are still owned by native Discover methods.
func sharedHostedVisitMandatoryAssets(sources []PrepareResult, resource func(StaticRequest) error) error {
	for _, source := range sources {
		tree, err := html.Parse(bytes.NewReader(source.Body))
		if err != nil {
			return err
		}
		var visit func(*html.Node) error
		visit = func(node *html.Node) error {
			if node.Type == html.ElementNode {
				attr := ""
				switch node.Data {
				case "script", "img", "iframe", "source", "video", "audio", "input":
					attr = "src"
				case "object":
					attr = "data"
				case "link":
					attr = "href"
				}
				for _, a := range node.Attr {
					if a.Key == attr && a.Val != "" && !strings.HasPrefix(a.Val, "#") {
						u, e := url.Parse(a.Val)
						if e != nil {
							return e
						}
						if u.IsAbs() || strings.HasPrefix(a.Val, "//") {
							continue
						}
						if !strings.HasPrefix(a.Val, "/") {
							return fmt.Errorf("mandatory native resource must have explicit absolute URL: %s", a.Val)
						}
						logical := *u
						logical.Fragment = ""
						request, e := ParseStaticRequest(logical.String(), RepresentationAsset)
						if e != nil {
							return e
						}
						if e = resource(request); e != nil {
							return e
						}
					}
				}
			}
			if node.Type == html.ElementNode && node.Data == "template" {
				return nil
			}
			for child := node.FirstChild; child != nil; child = child.NextSibling {
				if err := visit(child); err != nil {
					return err
				}
			}
			return nil
		}
		if err := visit(tree); err != nil {
			return err
		}
	}
	return nil
}

type sharedHostedInputs struct {
	Adapter, Base, Kind, Media string
	Body                       []byte
}

func (i sharedHostedInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	b, e := json.Marshal(i)
	return []fragmentcache.InputValue{{Name: "shared-hosted-delivery", Value: b}}, e
}
func sharedHostedRenderer() fragmentcache.Renderer {
	return fragmentcache.Renderer{ID: SharedHostedAdapter + "/" + staticDocumentHash(append(bytes.Clone(sharedHostedProvider), []byte("\x00owned-delivery-v3-container\x00"+SharedHostedDynamicAdapter+"\x00"+SharedHostedSelectionDeclarationAdapter+"\x00"+SharedHostedInputBindingAdapter+"\x00"+StaticEntryAdapter+"\x00"+sharedHostedEntryTemplateIdentity)...)), FormatVersion: 1}
}
func (p SurfacePreparer) prepareSharedHostedArtifact(ctx context.Context, base, kind, path string, body []byte, media string) (StaticRequestArtifact, error) {
	if path == "" {
		path = base + sharedHostedNamespace + staticDocumentHash(body) + "." + kind + ".js"
	}
	inputs := sharedHostedInputs{SharedHostedAdapter, base, kind, media, bytes.Clone(body)}
	spec, err := NewSurfaceSpec(SurfaceRequest{Kind: "shared-hosted-delivery", LogicalPath: path, Representation: RepresentationAsset, CanonicalArgs: staticRequestArgs{Kind: kind}}, inputs, sharedHostedRenderer(), nil)
	if err != nil {
		return StaticRequestArtifact{}, err
	}
	p.Producer = sharedHostedProducer{}
	result, err := p.PrepareSurface(ctx, spec)
	return StaticRequestArtifact{Path: path, Result: result}, err
}
func sharedHostedProviderReceipt(base string, a StaticRequestArtifact) bool {
	inputs := sharedHostedInputs{SharedHostedAdapter, base, "provider", staticRequestMediaType, bytes.Clone(sharedHostedProvider)}
	spec, err := NewSurfaceSpec(SurfaceRequest{Kind: "shared-hosted-delivery", LogicalPath: a.Path, Representation: RepresentationAsset, CanonicalArgs: staticRequestArgs{Kind: "provider"}}, inputs, sharedHostedRenderer(), nil)
	return err == nil && a.Path == base+sharedHostedNamespace+staticDocumentHash(sharedHostedProvider)+".provider.js" && staticNavigationReceipt(a.Result, spec, sharedHostedProvider)
}

type sharedHostedProducer struct{}

func (sharedHostedProducer) DescribeSurface(context.Context, CapturedViewContext, SurfaceRequest) (SurfaceSpec, error) {
	return SurfaceSpec{}, fmt.Errorf("hosted delivery requires captured owned inputs")
}
func (sharedHostedProducer) DiscoverReadDependencies(ctx context.Context, _ SurfaceSpec, _ []byte) ([]SurfaceRequest, error) {
	return nil, ctx.Err()
}
func (sharedHostedProducer) RenderSurface(ctx context.Context, s SurfaceSpec) (SurfaceResponse, error) {
	if err := ctx.Err(); err != nil {
		return SurfaceResponse{}, err
	}
	i, ok := s.OwnedInputs.(sharedHostedInputs)
	if !ok || i.Adapter != SharedHostedAdapter || !staticDocumentBasePath(i.Base) || i.Kind != "provider" && i.Kind != "ready" && i.Kind != "entry" && i.Kind != "input-binding" && i.Kind != "selection" && i.Kind != "native-container" {
		return SurfaceResponse{}, fmt.Errorf("hosted delivery requires typed inputs")
	}
	return SurfaceResponse{Completion: SurfaceCompleted, Status: 200, MediaType: i.Media, Body: bytes.Clone(i.Body)}, nil
}
