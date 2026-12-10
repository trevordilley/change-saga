package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

const SharedHostedDeclarationsAdapter = "shared-hosted-v2"
const SharedHostedInputBindingAdapter = "shared-hosted-input-binding-v1"

// SharedHostedSelection owns only a closed native declaration, before inputs
// exist. A declaration is neither a described native spec nor readiness.
type SharedHostedSelection struct {
	record []byte
	seal   fragmentcache.OutputDigest
}

// CaptureSharedHostedSelection uses the normal typed native request decoder
// and identity before calling an owner. It cannot invent inputs or authorize an
// unknown URL/schema. Retain the native need even if later Describe fails.
func CaptureSharedHostedSelection(request SurfaceRequest) (SharedHostedSelection, error) {
	canonical, err := request.canonical()
	if err != nil {
		return SharedHostedSelection{}, err
	}
	owned, err := parseStaticSelector(string(canonical))
	if err != nil {
		return SharedHostedSelection{}, err
	}
	if args, ok := owned.CanonicalArgs.(PageShellArgs); ok && args.Capability != PageStaticReadOnly {
		return SharedHostedSelection{}, fmt.Errorf("hosted declaration requires static read-only shell")
	}
	if args, ok := owned.CanonicalArgs.(PinnedCodeArgs); ok && owned.LogicalPath == "/api/documentation" && args.Interaction == "" {
		return SharedHostedSelection{}, fmt.Errorf("internal code input is not a public declared selection")
	}
	logical, err := NativeStaticRequest(owned)
	if err != nil {
		return SharedHostedSelection{}, err
	}
	if !staticPreparedGET(logical.Path) || logical.Path != owned.LogicalPath {
		return SharedHostedSelection{}, fmt.Errorf("declaration is not an audited native reading GET")
	}
	if err = validateStaticQueryNames(logical); err != nil {
		return SharedHostedSelection{}, err
	}
	key, err := logical.Key()
	if err != nil {
		return SharedHostedSelection{}, err
	}
	_, raw, _ := strings.Cut(key, " ")
	u, err := url.Parse(raw)
	if err != nil {
		return SharedHostedSelection{}, err
	}
	logical = StaticRequest{Path: u.EscapedPath(), Query: u.Query(), Representation: logical.Representation}
	surface, renderer, err := staticNativeSurfaceIdentity(owned)
	if err != nil {
		return SharedHostedSelection{}, err
	}
	ref := SharedHostedRoute{Key: key, Request: logical, Selector: string(canonical), Surface: surface, Renderer: renderer}
	body, err := json.Marshal(ref)
	if err != nil {
		return SharedHostedSelection{}, err
	}
	return SharedHostedSelection{bytes.Clone(body), fragmentcache.DigestOutput(body)}, nil
}
func (s SharedHostedSelection) read() (SharedHostedRoute, error) {
	if len(s.record) == 0 || fragmentcache.DigestOutput(s.record) != s.seal {
		return SharedHostedRoute{}, fmt.Errorf("edited or missing native selection declaration")
	}
	var ref SharedHostedRoute
	if err := json.Unmarshal(s.record, &ref); err != nil {
		return ref, err
	}
	return ref, nil
}
func (s SharedHostedSelection) Request() (SurfaceRequest, error) {
	ref, err := s.read()
	if err != nil {
		return SurfaceRequest{}, err
	}
	return parseStaticSelector(ref.Selector)
}
func (s SharedHostedSelection) NativeRequest() (StaticRequest, error) {
	ref, err := s.read()
	return ref.Request, err
}

// PrepareSharedHostedSelections freezes the declared set even when an owner
// cannot Describe yet. Only explicit normal native needs are accepted. Context
// and consumed facts must already be established; no later facts are guessed.
func (p SurfacePreparer) PrepareSharedHostedSelections(ctx context.Context, captured fragmentcache.SnapshotContext, selections []SharedHostedSelection, options SharedHostedOptions) (SharedHostedProjection, error) {
	key, err := sharedHostedContext(captured)
	if err != nil {
		return SharedHostedProjection{}, err
	}
	if _, err = staticRequestObjectBase(options.BasePath, options.ObjectBasePath); err != nil {
		return SharedHostedProjection{}, err
	}
	config := StaticRequestConfig{Adapter: StaticRequestAdapter, BasePath: options.BasePath, ObjectBasePath: options.ObjectBasePath, Entries: []StaticRequestEntry{}, QueryNames: map[string][]string{}, NativeAbsences: []StaticNativeAbsence{}, RecordRedirects: []StaticRecordRedirect{}, Hosted: &SharedHostedConfig{Adapter: SharedHostedDeclarationsAdapter, Context: key, Routes: []SharedHostedRoute{}}}
	seen := map[string]bool{}
	for _, selection := range selections {
		if err := ctx.Err(); err != nil {
			return SharedHostedProjection{}, err
		}
		ref, err := selection.read()
		if err != nil {
			return SharedHostedProjection{}, err
		}
		if seen[ref.Key] {
			return SharedHostedProjection{}, fmt.Errorf("duplicate native selection declaration")
		}
		seen[ref.Key] = true
		root := options.BasePath + sharedHostedNamespace + string(key)[strings.LastIndex(string(key), ":")+1:]
		ref.ReceiptURL = root + "/routes/" + staticDocumentHash([]byte(ref.Key)) + ".json"
		ref.BindingURL = root + "/bindings/" + staticDocumentHash([]byte(ref.Key)) + ".json"
		config.Hosted.Routes = append(config.Hosted.Routes, ref)
		config.QueryNames[ref.Request.Path] = append([]string{}, staticQueryNames(ref.Request.Path)...)
	}
	return p.prepareSharedHostedConfig(ctx, captured, key, config, options)
}

type SharedHostedInputBinding struct {
	Adapter       string                   `json:"adapter"`
	Context       fragmentcache.ContextKey `json:"context"`
	Key           string                   `json:"key"`
	Selector      string                   `json:"selector"`
	Surface       fragmentcache.Surface    `json:"surface"`
	Renderer      fragmentcache.Renderer   `json:"renderer"`
	ExpectedInput fragmentcache.InputKey   `json:"expected_input"`
}
type SharedHostedInputBindingProjection struct {
	Binding      SharedHostedInputBinding
	Artifact     StaticRequestArtifact
	catalogInput fragmentcache.InputKey
	seal         fragmentcache.OutputDigest
}

func sharedHostedInputBindingSeal(key fragmentcache.ContextKey, b SharedHostedInputBindingProjection) (fragmentcache.OutputDigest, error) {
	return sharedHostedPublicationBinding(key, struct {
		Catalog fragmentcache.InputKey
		Binding SharedHostedInputBinding
	}{b.catalogInput, b.Binding}, []StaticRequestArtifact{b.Artifact})
}
func sharedHostedValidateProjection(p SharedHostedProjection) error {
	if p.Requests.Config.Hosted == nil || p.Requests.Config.Hosted.Context != p.Context {
		return ErrSharedHostedPublication
	}
	seal, err := sharedHostedPublicationBinding(p.Context, p.Requests.Config, p.Artifacts())
	if err != nil || seal != p.binding || p.binding == "" {
		return ErrSharedHostedPublication
	}
	return nil
}
func sharedHostedValidateInputBinding(p SharedHostedProjection, b SharedHostedInputBindingProjection) error {
	if err := sharedHostedValidateProjection(p); err != nil {
		return err
	}
	refs := map[string]SharedHostedRoute{}
	for _, ref := range p.Requests.Config.Hosted.Routes {
		refs[ref.Key] = ref
	}
	return sharedHostedValidateInputBindingWithRefs(p, b, refs)
}
func sharedHostedValidateInputBindingWithRefs(p SharedHostedProjection, b SharedHostedInputBindingProjection, refs map[string]SharedHostedRoute) error {
	if err := sharedHostedValidateProjection(p); err != nil {
		return err
	}
	if (p.Requests.Config.Hosted.Adapter != SharedHostedDeclarationsAdapter && p.Requests.Config.Hosted.Adapter != SharedHostedDynamicAdapter) || b.Binding.Adapter != SharedHostedInputBindingAdapter || b.Binding.Context != p.Context || b.Binding.ExpectedInput.Validate() != nil || p.Requests.Initializer.Result.descriptor == nil || b.catalogInput != p.Requests.Initializer.Result.descriptor.Input {
		return fmt.Errorf("input binding differs from captured declaration catalog")
	}
	seal, err := sharedHostedInputBindingSeal(p.Context, b)
	if err != nil || seal != b.seal || b.seal == "" {
		return fmt.Errorf("edited owned input binding")
	}
	for _, ref := range refs {
		if ref.Key == b.Binding.Key {
			if ref.Selector != b.Binding.Selector || ref.Surface != b.Binding.Surface || ref.Renderer != b.Binding.Renderer || ref.BindingURL != b.Artifact.Path {
				return fmt.Errorf("input binding differs from native selector/renderer")
			}
			return nil
		}
	}
	return fmt.Errorf("input binding is outside declared selections")
}

// PrepareSharedHostedInputBinding accepts only a successfully described owned
// native spec for the original declaration/context. It renders no content and
// creates no native descriptor fiction. Persist/publish Artifact normally.
func (p SurfacePreparer) PrepareSharedHostedInputBinding(ctx context.Context, captured fragmentcache.SnapshotContext, projection SharedHostedProjection, spec SurfaceSpec) (SharedHostedInputBindingProjection, error) {
	key, err := sharedHostedContext(captured)
	if err != nil || key != projection.Context {
		return SharedHostedInputBindingProjection{}, fmt.Errorf("input binding context differs")
	}
	if err = ctx.Err(); err != nil {
		return SharedHostedInputBindingProjection{}, err
	}
	if err = sharedHostedValidateProjection(projection); err != nil {
		return SharedHostedInputBindingProjection{}, err
	}
	if projection.Requests.Config.Hosted.Adapter != SharedHostedDeclarationsAdapter {
		return SharedHostedInputBindingProjection{}, fmt.Errorf("input binding requires declared-selection mode")
	}
	request, err := sharedHostedSpec(spec)
	if err != nil {
		return SharedHostedInputBindingProjection{}, err
	}
	requestKey, _ := request.Key()
	for _, ref := range projection.Requests.Config.Hosted.Routes {
		if ref.Key == requestKey {
			if ref.Selector != spec.canonicalRequest || ref.Surface != spec.Surface || ref.Renderer != spec.Renderer {
				return SharedHostedInputBindingProjection{}, fmt.Errorf("owned spec differs from frozen native declaration")
			}
			return p.prepareSharedHostedInputBinding(ctx, projection, spec, ref)
		}
	}
	return SharedHostedInputBindingProjection{}, fmt.Errorf("owned spec is outside declared selections")
}

func (p SurfacePreparer) prepareSharedHostedInputBinding(ctx context.Context, projection SharedHostedProjection, spec SurfaceSpec, ref SharedHostedRoute) (SharedHostedInputBindingProjection, error) {
	binding := SharedHostedInputBinding{SharedHostedInputBindingAdapter, projection.Context, ref.Key, ref.Selector, ref.Surface, ref.Renderer, spec.InputFingerprint}
	body, err := json.Marshal(binding)
	if err != nil {
		return SharedHostedInputBindingProjection{}, err
	}
	if int64(len(body)) > fragmentcache.MaxSharedRecordBytes {
		return SharedHostedInputBindingProjection{}, fmt.Errorf("input binding exceeds metadata record limit")
	}
	artifact, err := p.prepareSharedHostedArtifact(ctx, projection.Requests.Config.BasePath, "input-binding", ref.BindingURL, body, "application/json; charset=utf-8")
	if err != nil {
		return SharedHostedInputBindingProjection{}, err
	}
	out := SharedHostedInputBindingProjection{Binding: binding, Artifact: artifact, catalogInput: projection.Requests.Initializer.Result.descriptor.Input}
	out.seal, err = sharedHostedInputBindingSeal(projection.Context, out)
	return out, err
}
