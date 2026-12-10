package server

// Dynamic declarations extend discovery, never captured facts or native bodies.
import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

const SharedHostedDynamicAdapter = "shared-hosted-v3"
const SharedHostedSelectionDeclarationAdapter = "shared-hosted-selection-v1"

// An admission rule is derived from the audited native route and owning factory.
// It authorizes a metadata lookup, not a response or an invented input key.
type SharedHostedAdmissionRule struct {
	Pattern    string                       `json:"pattern"`
	QueryNames []string                     `json:"query_names"`
	Owners     []SharedHostedAdmissionOwner `json:"owners"`
}
type SharedHostedAdmissionOwner struct {
	Kind           SurfaceKind            `json:"kind"`
	Representation Representation         `json:"representation"`
	Renderer       fragmentcache.Renderer `json:"renderer"`
}

// Renderer identities come from the normal native identity adapter on typed
// factory requests. These representative selectors are never published needs.
func sharedHostedOwners() (map[SurfaceKind]fragmentcache.Renderer, error) {
	requests := []SurfaceRequest{
		FragmentWrapperRequest("urn:change-saga:admission:feature:sample"),
		DeprecationReadRequest(DeprecationReadArgs{Compact: true}),
		NarrativeSurfaceRequest("urn:change-saga:admission:feature:sample"),
		PageShellRequest(PlanPageRequest(PlanPageArgs{}), RepresentationFull, PageStaticReadOnly),
		PlanPageRequest(PlanPageArgs{}),
		ProductPageRequest(ProductPageArgs{Kind: ProductDesignSystem}),
		TechnicalPageRequest(TechnicalPageArgs{Kind: DirectoryTechnicalEssay, ID: "sample"}),
		DirectoryPageRequest("/", ""),
		ReviewPageRequest(ReviewPageArgs{}),
		ReviewPageRequest(ReviewPageArgs{Review: "sample", Part: "summary"}),
		ProductSectionRequest("urn:change-saga:admission:feature:sample"),
		PinnedCodeSurfaceRequest("/api/reference-code", PinnedCodeArgs{}),
		ComparisonSurfaceRequest("/api/code", ComparisonArgs{}),
		CoverageTotalsSurfaceRequest(), LayersSurfaceRequest(),
		ReviewAnnotationsSurfaceRequest("sample"),
		TechnicalUsagesRequest("urn:change-saga:admission:feature:sample"),
		assetRequest(SurfaceAsset, "/app.js", AssetArgs{Package: "native", File: "app.js"}),
		assetRequest(SurfaceVisual, "/f/sample/image.png", AssetArgs{Package: "sample", File: "image.png"}),
		nativeAnchorRequest("sample"),
	}
	owners := map[SurfaceKind]fragmentcache.Renderer{}
	for _, request := range requests {
		_, renderer, err := staticNativeSurfaceIdentity(request)
		if err != nil {
			return nil, err
		}
		owners[request.Kind] = renderer
	}
	return owners, nil
}

// Keep the route policy closed. NativeStaticRequest and the owning typed
// decoder still validate every concrete selection before it can be announced.
func sharedHostedAdmission() ([]SharedHostedAdmissionRule, error) {
	renderers, err := sharedHostedOwners()
	if err != nil {
		return nil, err
	}
	rules := []SharedHostedAdmissionRule{}
	for _, audit := range StaticNativeRouteAudit() {
		path := strings.TrimPrefix(audit.Pattern, "GET ")
		if audit.Disposition != StaticPrepared && path != "/decks" {
			continue
		}
		owners := []SharedHostedAdmissionOwner{}
		add := func(kind SurfaceKind, rep Representation) {
			owners = append(owners, SharedHostedAdmissionOwner{kind, rep, renderers[kind]})
		}
		switch {
		case path == "/app.js" || path == "/theme.js" || path == "/theme.css" || path == "/assets/{hash}/{name}" || path == "/f/{id}/{path...}" || path == "/p/{prototype}/{revision}/{path...}" || path == "/_diagram/fonts/go-regular.ttf" || path == "/_diagram/fonts/go-mono.ttf":
			add(SurfaceAsset, RepresentationAsset)
			add(SurfaceVisual, RepresentationAsset)
		case path == "/plans/{id}/visual/{slide}" || path == "/reviews/{id}/visual/{slide}":
			add(SurfaceAsset, RepresentationAsset)
			add(SurfaceVisual, RepresentationAsset)
		case path == "/api/code" || path == "/api/file-diff" || path == "/reviews/{id}/code" || path == "/reviews/{id}/file-diff":
			add(SurfaceComparison, RepresentationAsync)
		case path == "/api/coverage" || path == "/api/coverage-file" || path == "/api/coverage-target" || path == "/api/totals" || path == "/api/file-owners" || path == "/reviews/{id}/coverage":
			add(SurfaceCoverage, RepresentationAsync)
		case path == "/api/layers":
			add(SurfaceHistory, RepresentationJSON)
		case path == "/api/change" || path == "/api/history":
			add(SurfaceHistory, RepresentationAsync)
		case path == "/api/deprecations":
			add(SurfaceDeprecationRead, RepresentationAsync)
		case path == "/api/fragment":
			add(SurfaceNarrative, RepresentationCore)
			add(SurfaceFragmentWrapper, RepresentationCore)
		case path == "/api/section":
			add(SurfaceProductSection, RepresentationCore)
		case path == "/api/locate":
			add(surfaceStaticNative, RepresentationJSON)
		case path == "/decks":
			add(surfaceStaticNative, RepresentationAsync)
		case path == "/api/reference-code" || path == "/api/target-code" || path == "/api/task-code":
			add(SurfacePinnedCode, RepresentationInspector)
		case path == "/api/documentation" || path == "/api/diagram-annotation" || path == "/api/whiteboard-element":
			add(SurfaceTechnicalInspector, RepresentationInspector)
			add(SurfacePinnedCode, RepresentationInspector)
		case path == "/api/technical-usages":
			add(SurfaceTechnicalInspector, RepresentationInspector)
		case path == "/reviews/{id}/summary" || path == "/reviews/{id}/item-diffs":
			add(SurfaceReviewRead, RepresentationAsync)
		case path == "/reviews/{id}/annotations" || path == "/reviews/{id}/feedback":
			add(SurfaceFeedback, RepresentationJSON)
		case path == "/reviews/{id}/line-threads":
			add(SurfaceFeedback, RepresentationAsync)
		default:
			// Only the actual page factories below grant page representations. A newly
			// audited GET does not silently acquire a renderer from a path prefix.
			kinds := []SurfaceKind{}
			switch path {
			case "/plans", "/plans/{id}", "/plans/{id}/data-model", "/plans/{id}/assumptions", "/plans/{id}/walkthrough", "/plans/{id}/tasks/{task}", "/plans/{id}/tasks":
				kinds = []SurfaceKind{SurfacePlanPage}
			case "/reviews", "/reviews/{id}":
				kinds = []SurfaceKind{SurfaceReviewPage}
			case "/technical/pages/{essay}", "/technical/whiteboards/{board}", "/technical/{kind}/{id}":
				kinds = []SurfaceKind{SurfaceTechnicalPage}
			case "/technical/{area}":
				kinds = []SurfaceKind{SurfaceTechnicalPage, SurfaceDirectoryPage}
			case "/", "/requirements", "/terms", "/personas", "/flags", "/feature-themes", "/features", "/roadmap", "/deprecations", "/technical":
				kinds = []SurfaceKind{SurfaceDirectoryPage}
			case "/requirements/{story}/criteria/{criterion}", "/requirements/{story}", "/terms/{term}", "/personas/{persona}", "/design-system", "/features/{feature}", "/feature-themes/{theme}", "/tests/{test}", "/prototypes/{prototype}":
				kinds = []SurfaceKind{SurfaceProductPage}
			default:
				continue
			}
			for _, rep := range []Representation{RepresentationFull, RepresentationHXKeptShell, RepresentationHXReplacementShell, RepresentationCore} {
				add(SurfacePageShell, rep)
			}
			for _, kind := range kinds {
				add(kind, RepresentationCore)
			}
		}
		rules = append(rules, SharedHostedAdmissionRule{path, append([]string{}, staticQueryNames(path)...), owners})
	}
	return rules, nil
}
func sharedHostedPattern(pattern, path string) bool {
	expected, actual := strings.Split(pattern, "/"), strings.Split(path, "/")
	for i, part := range expected {
		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "...}") {
			return i < len(actual) && actual[i] != ""
		}
		if i >= len(actual) {
			return false
		}
		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
			if actual[i] == "" {
				return false
			}
		} else if part != actual[i] {
			return false
		}
	}
	return len(expected) == len(actual)
}
func sharedHostedAdmit(config SharedHostedConfig, ref SharedHostedRoute) error {
	owned, err := parseStaticSelector(ref.Selector)
	if err != nil {
		return err
	}
	for _, rule := range config.Admission {
		if !sharedHostedPattern(rule.Pattern, ref.Request.Path) {
			continue
		}
		for _, owner := range rule.Owners {
			if owner.Kind == owned.Kind && owner.Representation == ref.Request.Representation && owner.Renderer == ref.Renderer {
				return validateStaticQueryNames(ref.Request)
			}
		}
	}
	return fmt.Errorf("selection is outside closed native admission contract")
}
func sharedHostedMetadataRoot(config StaticRequestConfig) string {
	return config.BasePath + sharedHostedNamespace + string(config.Hosted.Context)[strings.LastIndex(string(config.Hosted.Context), ":")+1:]
}
func sharedHostedRouteURLs(config StaticRequestConfig, ref SharedHostedRoute) SharedHostedRoute {
	root := sharedHostedMetadataRoot(config)
	hash := staticDocumentHash([]byte(ref.Key))
	ref.ReceiptURL = root + "/routes/" + hash + ".json"
	ref.BindingURL = root + "/bindings/" + hash + ".json"
	return ref
}

// PrepareSharedHostedDynamicSelections freezes context and native admission,
// without claiming the seeds are the whole progressively discovered graph.
func (p SurfacePreparer) PrepareSharedHostedDynamicSelections(ctx context.Context, captured fragmentcache.SnapshotContext, seeds []SharedHostedSelection, options SharedHostedOptions) (SharedHostedProjection, error) {
	key, err := sharedHostedContext(captured)
	if err != nil {
		return SharedHostedProjection{}, err
	}
	if !staticDocumentBasePath(options.BasePath) {
		return SharedHostedProjection{}, fmt.Errorf("hosted delivery requires canonical base path")
	}
	if _, err = staticRequestObjectBase(options.BasePath, options.ObjectBasePath); err != nil {
		return SharedHostedProjection{}, err
	}
	admission, err := sharedHostedAdmission()
	if err != nil {
		return SharedHostedProjection{}, err
	}
	config := StaticRequestConfig{Adapter: StaticRequestAdapter, BasePath: options.BasePath, ObjectBasePath: options.ObjectBasePath, Entries: []StaticRequestEntry{}, QueryNames: map[string][]string{}, NativeAbsences: []StaticNativeAbsence{}, RecordRedirects: []StaticRecordRedirect{}, Hosted: &SharedHostedConfig{Adapter: SharedHostedDynamicAdapter, Context: key, Routes: []SharedHostedRoute{}, Admission: admission}}
	seen := map[string]bool{}
	for _, s := range seeds {
		if err = ctx.Err(); err != nil {
			return SharedHostedProjection{}, err
		}
		ref, e := s.read()
		if e != nil {
			return SharedHostedProjection{}, e
		}
		if e = sharedHostedAdmit(*config.Hosted, ref); e != nil {
			return SharedHostedProjection{}, e
		}
		if seen[ref.Key] {
			return SharedHostedProjection{}, fmt.Errorf("duplicate native selection seed")
		}
		seen[ref.Key] = true
		config.Hosted.Routes = append(config.Hosted.Routes, sharedHostedRouteURLs(config, ref))
		config.QueryNames[ref.Request.Path] = append([]string{}, staticQueryNames(ref.Request.Path)...)
	}
	return p.prepareSharedHostedConfig(ctx, captured, key, config, options)
}

type SharedHostedSelectionDeclaration struct {
	Adapter string                   `json:"adapter"`
	Context fragmentcache.ContextKey `json:"context"`
	Route   SharedHostedRoute        `json:"route"`
}
type SharedHostedSelectionProjection struct {
	Declaration SharedHostedSelectionDeclaration
	Artifact    StaticRequestArtifact
	// Entry launches bootstrap while this exact Full selection is pending.
	Entry        *StaticRequestArtifact
	catalogInput fragmentcache.InputKey
	seal         fragmentcache.OutputDigest
}

// Artifacts includes declaration then the optional immutable Full entry.
func (s SharedHostedSelectionProjection) Artifacts() []StaticRequestArtifact {
	out := []StaticRequestArtifact{s.Artifact}
	if s.Entry != nil {
		out = append(out, *s.Entry)
	}
	return out
}

func sharedHostedSelectionSeal(key fragmentcache.ContextKey, s SharedHostedSelectionProjection) (fragmentcache.OutputDigest, error) {
	return sharedHostedPublicationBinding(key, struct {
		Catalog     fragmentcache.InputKey
		Declaration SharedHostedSelectionDeclaration
	}{s.catalogInput, s.Declaration}, s.Artifacts())
}
func sharedHostedValidateSelection(p SharedHostedProjection, s SharedHostedSelectionProjection) error {
	if err := sharedHostedValidateProjection(p); err != nil {
		return err
	}
	config := p.Requests.Config
	if config.Hosted.Adapter != SharedHostedDynamicAdapter || s.Declaration.Adapter != SharedHostedSelectionDeclarationAdapter || s.Declaration.Context != p.Context || s.catalogInput != p.Requests.Initializer.Result.descriptor.Input {
		return ErrSharedHostedPublication
	}
	seal, err := sharedHostedSelectionSeal(p.Context, s)
	if err != nil || seal == "" || seal != s.seal {
		return ErrSharedHostedPublication
	}
	owned, err := parseStaticSelector(s.Declaration.Route.Selector)
	if err != nil {
		return err
	}
	selection, err := CaptureSharedHostedSelection(owned)
	if err != nil {
		return err
	}
	ref, err := selection.read()
	if err != nil {
		return err
	}
	ref = sharedHostedRouteURLs(config, ref)
	expected, _ := json.Marshal(ref)
	actual, _ := json.Marshal(s.Declaration.Route)
	if !bytes.Equal(expected, actual) || sharedHostedAdmit(*config.Hosted, ref) != nil || s.Artifact.Path != sharedHostedSelectionPath(config, ref.Key) {
		return ErrSharedHostedPublication
	}
	if (s.Entry != nil) != (ref.Request.Representation == RepresentationFull) {
		return ErrSharedHostedPublication
	}
	if s.Entry != nil {
		path, body, e := sharedHostedEntryBytes(p, ref.Request)
		if e != nil || path != s.Entry.Path || !bytes.Equal(body, s.Entry.Result.Body) {
			return ErrSharedHostedPublication
		}
	}
	for _, seed := range config.Hosted.Routes {
		if seed.Key == ref.Key {
			a, _ := json.Marshal(seed)
			if !bytes.Equal(a, expected) {
				return ErrSharedHostedPublication
			}
		}
	}
	return nil
}
func sharedHostedSelectionPath(config StaticRequestConfig, key string) string {
	return sharedHostedMetadataRoot(config) + "/selections/" + staticDocumentHash([]byte(key)) + ".json"
}

// PrepareSharedHostedSelectionDeclaration is called for each native need before
// acquisition/Describe. No owner input or response is needed at this stage.
func (p SurfacePreparer) PrepareSharedHostedSelectionDeclaration(ctx context.Context, captured fragmentcache.SnapshotContext, projection SharedHostedProjection, selection SharedHostedSelection) (SharedHostedSelectionProjection, error) {
	key, err := sharedHostedContext(captured)
	if err != nil || key != projection.Context {
		return SharedHostedSelectionProjection{}, ErrSharedHostedPublication
	}
	if err = ctx.Err(); err != nil {
		return SharedHostedSelectionProjection{}, err
	}
	if err = sharedHostedValidateProjection(projection); err != nil {
		return SharedHostedSelectionProjection{}, err
	}
	config := projection.Requests.Config
	if config.Hosted.Adapter != SharedHostedDynamicAdapter {
		return SharedHostedSelectionProjection{}, fmt.Errorf("selection objects require dynamic mode")
	}
	ref, err := selection.read()
	if err != nil {
		return SharedHostedSelectionProjection{}, err
	}
	if err = sharedHostedAdmit(*config.Hosted, ref); err != nil {
		return SharedHostedSelectionProjection{}, err
	}
	ref = sharedHostedRouteURLs(config, ref)
	declaration := SharedHostedSelectionDeclaration{SharedHostedSelectionDeclarationAdapter, key, ref}
	body, err := json.Marshal(declaration)
	if err != nil {
		return SharedHostedSelectionProjection{}, err
	}
	if int64(len(body)) > fragmentcache.MaxSharedRecordBytes {
		return SharedHostedSelectionProjection{}, fmt.Errorf("selection exceeds metadata record limit")
	}
	artifact, err := p.prepareSharedHostedArtifact(ctx, config.BasePath, "selection", sharedHostedSelectionPath(config, ref.Key), body, "application/json; charset=utf-8")
	if err != nil {
		return SharedHostedSelectionProjection{}, err
	}
	out := SharedHostedSelectionProjection{Declaration: declaration, Artifact: artifact, catalogInput: projection.Requests.Initializer.Result.descriptor.Input}
	if ref.Request.Representation == RepresentationFull {
		out.Entry, err = p.prepareSharedHostedEntry(ctx, projection, ref.Request)
		if err != nil {
			return SharedHostedSelectionProjection{}, err
		}
	}
	out.seal, err = sharedHostedSelectionSeal(key, out)
	if err == nil {
		err = sharedHostedValidateSelection(projection, out)
	}
	return out, err
}
func (p SurfacePreparer) PrepareSharedHostedDynamicInputBinding(ctx context.Context, captured fragmentcache.SnapshotContext, projection SharedHostedProjection, selection SharedHostedSelectionProjection, spec SurfaceSpec) (SharedHostedInputBindingProjection, error) {
	key, err := sharedHostedContext(captured)
	if err != nil || key != projection.Context {
		return SharedHostedInputBindingProjection{}, ErrSharedHostedPublication
	}
	if err = ctx.Err(); err != nil {
		return SharedHostedInputBindingProjection{}, err
	}
	if err = sharedHostedValidateSelection(projection, selection); err != nil {
		return SharedHostedInputBindingProjection{}, err
	}
	logical, err := sharedHostedSpec(spec)
	if err != nil {
		return SharedHostedInputBindingProjection{}, err
	}
	requestKey, _ := logical.Key()
	ref := selection.Declaration.Route
	if ref.Key != requestKey || ref.Selector != spec.canonicalRequest || ref.Surface != spec.Surface || ref.Renderer != spec.Renderer {
		return SharedHostedInputBindingProjection{}, fmt.Errorf("owned spec differs from announced native declaration")
	}
	return p.prepareSharedHostedInputBinding(ctx, projection, spec, ref)
}
