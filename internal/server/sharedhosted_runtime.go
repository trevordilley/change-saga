package server

// Runtime assembly borrows the current native catalog only for its selected
// callback. It retains neither producers nor completed body queues across runs.
import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/fragmentcache"

	"github.com/twentyideas/changesaga/internal/prepdiag"
)

type sharedHostedRuntime struct {
	view       CapturedViewContext
	native     *selectedNativeCatalog
	preparer   SurfacePreparer
	projection SharedHostedProjection
	options    fragmentcache.SharedOptions
	client     fragmentcache.SharedPublishS3Client
	validate   func(context.Context) error
}

// A view's delivery identity includes the actual native admission and derived
// adapters, separately from native context/body identities. Updating delivery
// code cannot collide with an older immutable launcher for the same commits.
func sharedHostedRuntimePaths(snapshot fragmentcache.SnapshotContext) (string, string, error) {
	key, err := sharedHostedContext(snapshot)
	if err != nil {
		return "", "", err
	}
	admission, err := sharedHostedAdmission()
	if err != nil {
		return "", "", err
	}
	body, err := json.Marshal(struct {
		Context   fragmentcache.ContextKey
		Admission []SharedHostedAdmissionRule
		Renderers []fragmentcache.Renderer
	}{key, admission, []fragmentcache.Renderer{sharedHostedRenderer(), staticRequestRenderer(), staticHTMXRenderer(), staticNavigationRenderer(), staticDocumentRenderer(), staticFontRenderer(), staticPackageRenderer("resource-manifest"), staticPackageRenderer("svg")}})
	if err != nil {
		return "", "", err
	}
	project, err := json.Marshal(struct {
		Repository       fragmentcache.Namespace
		SagaPath, SagaID string
	}{snapshot.Repository, snapshot.SagaPath, snapshot.SagaID})
	if err != nil {
		return "", "", err
	}
	root := "/hosted/" + staticDocumentHash(project) + "/"
	return root + "views/" + staticDocumentHash(body) + "/", root + "objects/", nil
}

// Public paths are origin-relative. UploadPrefix is the independent S3 mount
// configured by the operator (for example a CloudFront origin path). No public
// origin is inferred from the independently configured native read authority.
func sharedHostedRuntimeKey(path string) (string, error) {
	u, err := url.Parse(path)
	if err != nil || u.IsAbs() || u.Host != "" || u.RawQuery != "" || u.Fragment != "" || !strings.HasPrefix(u.EscapedPath(), "/hosted/") {
		return "", fmt.Errorf("hosted runtime requires explicit same-origin delivery path")
	}
	return strings.TrimPrefix(u.Path, "/"), nil
}

func newSharedHostedRuntime(ctx context.Context, view CapturedViewContext, native *selectedNativeCatalog, p SurfacePreparer, options fragmentcache.SharedOptions, client fragmentcache.SharedPublishS3Client) (*sharedHostedRuntime, error) {
	if native == nil || p.Store == nil {
		return nil, fmt.Errorf("hosted runtime requires the current native owner and normal store")
	}
	options, err := fragmentcache.NormalizeSharedOptions(options)
	if err != nil || options.UploadBucket == "" {
		return nil, fmt.Errorf("hosted runtime requires explicit background upload configuration")
	}
	base, objects, err := sharedHostedRuntimePaths(view.Snapshot)
	if err != nil {
		return nil, err
	}
	// Derived adapters consume only detached captured bytes/receipts. Do not
	// re-read native source history for each local bootstrap/package artifact.
	// Native preparation keeps its original guard; this sequence checks it once
	// immediately before advertising any derived records at the origin.
	validate := p.ValidateContext
	p.ValidateContext = nil
	projection, err := p.PrepareSharedHostedDynamicSelections(ctx, view.Snapshot, nil, SharedHostedOptions{BasePath: base, ObjectBasePath: objects})
	if err != nil {
		return nil, err
	}
	r := &sharedHostedRuntime{view: view, native: native, preparer: p, projection: projection, options: options, client: client, validate: validate}
	if err = r.persist(ctx, projection.Artifacts()); err != nil {
		return nil, err
	}
	publication, err := NewSharedHostedBootstrapPublication(view.Snapshot, projection, sharedHostedRuntimeKey)
	if err != nil {
		return nil, err
	}
	if err = r.publish(ctx, publication); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *sharedHostedRuntime) persist(ctx context.Context, artifacts []StaticRequestArtifact) error {
	results := make([]PrepareResult, len(artifacts))
	for i, artifact := range artifacts {
		results[i] = artifact.Result
	}
	return r.preparer.persistCompletedBatch(ctx, r.projection.Context, results)
}

func (r *sharedHostedRuntime) publish(ctx context.Context, publication *SharedHostedPublication) error {
	if r.validate != nil {
		if err := r.validate(ctx); err != nil {
			return err
		}
	}
	return publication.Publish(ctx, r.options, r.client)
}

// Native implementation units remain eligible for the native shared cache,
// but do not gain competing public URLs merely because they were composed.
func sharedHostedRuntimePublic(request SurfaceRequest) bool {
	switch request.Kind {
	case SurfaceDirectoryPage, SurfaceProductPage, SurfaceTechnicalPage, SurfaceReviewPage, SurfacePlanPage, SurfaceVisual, surfacePlanTaskEssay:
		return false
	case SurfacePinnedCode:
		args, ok := request.CanonicalArgs.(PinnedCodeArgs)
		return ok && !(request.LogicalPath == "/api/documentation" && args.Interaction == "")
	case SurfaceAsset:
		return !strings.HasPrefix(request.LogicalPath, "/technical/visuals/")
	}
	return staticPreparedGET(request.LogicalPath)
}

func (r *sharedHostedRuntime) declaration(ctx context.Context, request SurfaceRequest) (SharedHostedSelectionProjection, error) {
	selection, err := CaptureSharedHostedSelection(request)
	if err != nil {
		return SharedHostedSelectionProjection{}, err
	}
	return r.preparer.PrepareSharedHostedSelectionDeclaration(ctx, r.view.Snapshot, r.projection, selection)
}

func (r *sharedHostedRuntime) selectSurface(ctx context.Context, _ CapturedViewContext, surface CatalogSurface) error {
	ctx, diagEnd := prepdiag.Span(ctx, "declaration", "")
	defer diagEnd()
	if !sharedHostedRuntimePublic(surface.Request) {
		return ctx.Err()
	}
	declaration, err := r.declaration(ctx, surface.Request)
	if err != nil {
		return err
	}
	if err = r.persist(ctx, declaration.Artifacts()); err != nil {
		return err
	}
	publication, err := NewSharedHostedSelectionPublication(r.view.Snapshot, r.projection, declaration, sharedHostedRuntimeKey)
	if err != nil {
		return err
	}
	return r.publish(ctx, publication)
}

// completed reads only verified normal-store bytes for an already admitted
// expected native input. A missing/GC'd prerequisite is pending; it cannot
// trigger another renderer or bypass competing-owner acquisition here.
func (r *sharedHostedRuntime) completed(ctx context.Context, spec SurfaceSpec) (PrepareResult, error) {
	if err := ctx.Err(); err != nil {
		return PrepareResult{}, err
	}
	values, err := spec.OwnedInputs.canonicalSurfaceInputs()
	if err != nil {
		return PrepareResult{}, err
	}
	key, err := (fragmentcache.CapturedInputs{Version: fragmentcache.IdentityVersion, Surface: spec.Surface, Renderer: spec.Renderer, Values: values}).Fingerprint()
	if err != nil || key != spec.InputFingerprint {
		return PrepareResult{}, fmt.Errorf("native delivery inputs changed after description")
	}
	fragment, ok := r.preparer.Store.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer)
	if !ok {
		prepdiag.Block(ctx, spec.canonicalRequest, string(spec.InputFingerprint), "known_owner_normal_store_miss")
		return PrepareResult{}, ErrSurfaceNotCompleted
	}
	descriptor := fragment.Descriptor
	status := descriptor.Status
	if status == 0 {
		status = 200
	}
	result := PrepareResult{SurfaceResponse: SurfaceResponse{Completion: SurfaceCompleted, Status: status, MediaType: descriptor.ContentType, Headers: descriptor.Headers, Body: fragment.Body}, OutputDigest: descriptor.Output, descriptor: &descriptor}
	if provider, ok := spec.OwnedInputs.(assetMetadataProvider); ok {
		result.Asset = provider.assetSurfaceMetadata(spec.SurfaceRequest)
	}
	return result, nil
}

func (r *sharedHostedRuntime) unitReady(ctx context.Context, _ CapturedViewContext, spec SurfaceSpec, result PrepareResult) error {
	ctx, diagEnd := prepdiag.Span(ctx, "hosted_ready", "")
	defer diagEnd()
	if !sharedHostedRuntimePublic(spec.SurfaceRequest) {
		return ctx.Err()
	}
	if result.Asset != nil && result.Asset.ResourceURL == "" {
		return ctx.Err()
	}
	units, inventory, assets, err := r.deliveryUnits(ctx, spec, result)
	if err != nil {
		return err
	}
	base := r.projection.Requests.Config.BasePath
	boundaries := map[string]StaticFontPackage{}
	if r.native.assets != nil {
		boundaries = r.native.assets.FontPackages
	}
	fonts, err := prepareStaticExportFonts(ctx, r.preparer, assets, base, boundaries)
	if err != nil {
		return err
	}
	packages, err := r.preparer.PrepareStaticPackages(ctx, inventory, assets, StaticPackageOptions{BasePath: base, SchemeVariants: []string{"", "light", "dark"}, Fonts: fonts.Resources})
	if err != nil {
		return err
	}
	options := SharedHostedReadyOptions{Units: units, Packages: &packages}
	for _, unit := range units {
		declaration, err := r.declaration(ctx, unit.Spec.SurfaceRequest)
		if err != nil {
			return err
		}
		binding, err := r.preparer.PrepareSharedHostedDynamicInputBinding(ctx, r.view.Snapshot, r.projection, declaration, unit.Spec)
		if err != nil {
			return err
		}
		options.Declarations = append(options.Declarations, declaration)
		options.Bindings = append(options.Bindings, binding)
		if unit.Result.Asset != nil && unit.Result.Asset.Class == AssetNative && unit.Result.Asset.Provenance == AssetNativeFont {
			options.NativeFonts = append(options.NativeFonts, unit.Result)
		}
	}
	request, err := NativeStaticRequest(spec.SurfaceRequest)
	if err != nil {
		return err
	}
	targets := map[string]StaticRequest{}
	key, _ := request.Key()
	targets[key] = request
	if result.Asset != nil {
		// Completing the last required rendition also makes earlier renditions
		// usable. They share this already verified package, not another native
		// acquisition/render or a second retry queue.
		for _, unit := range units {
			asset := unit.Result.Asset
			if asset == nil || asset.ResourceURL != result.Asset.ResourceURL || asset.Selection.Package != result.Asset.Selection.Package || asset.Selection.File != result.Asset.Selection.File {
				continue
			}
			logical, err := NativeStaticRequest(unit.Spec.SurfaceRequest)
			if err != nil {
				return err
			}
			key, err := logical.Key()
			if err != nil {
				return err
			}
			targets[key] = logical
		}
		if len(targets) > 3 {
			return fmt.Errorf("hosted rendition group exceeds native finite schemes")
		}
	}
	for _, font := range fonts.Resources {
		if _, err = r.preparer.EnsurePersist(ctx, r.projection.Context, font.Result); err != nil {
			return err
		}
	}
	for _, derived := range []PrepareResult{packages.Manifest, packages.Documents.Payload} {
		if derived.descriptor != nil {
			if _, err = r.preparer.EnsurePersist(ctx, r.projection.Context, derived); err != nil {
				return err
			}
		}
	}
	keys := make([]string, 0, len(targets))
	for key := range targets {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		ready, err := r.preparer.PrepareSharedHostedReady(ctx, r.view.Snapshot, r.projection, targets[key], options)
		if err != nil {
			return err
		}
		if err = r.persist(ctx, ready.Artifacts()); err != nil {
			return err
		}
		publication, err := NewSharedHostedPublication(r.view.Snapshot, r.projection, ready, sharedHostedRuntimeKey)
		if err != nil {
			return err
		}
		if err = r.publish(ctx, publication); err != nil {
			return err
		}
	}
	return r.aliases(ctx, result)
}

func (r *sharedHostedRuntime) deliveryUnits(ctx context.Context, spec SurfaceSpec, result PrepareResult) ([]SharedHostedUnit, *AssetInventory, []PrepareResult, error) {
	ctx, diagEnd := prepdiag.Span(ctx, "delivery_closure", "")
	defer diagEnd()
	units := []SharedHostedUnit{{Spec: spec, Result: result}}
	inventory := &AssetInventory{Assets: []CapturedAsset{}}
	assets := []PrepareResult{}
	if r.native.assets == nil {
		return nil, nil, nil, ErrSurfaceNotCompleted
	}
	// Immediate native resource URLs select captured owners. Expand their exact
	// package/dependency and scheme receipts, never unrelated HTML/page bodies.
	needed := map[string]bool{}
	add := func(request StaticRequest) error {
		key, err := request.Key()
		if err == nil {
			needed[key] = true
		}
		return err
	}
	if result.Asset != nil {
		request, err := NativeStaticRequest(spec.SurfaceRequest)
		if err != nil {
			return nil, nil, nil, err
		}
		if err = add(request); err != nil {
			return nil, nil, nil, err
		}
	} else if strings.HasPrefix(result.MediaType, "text/html") {
		if err := sharedHostedVisitMandatoryAssets([]PrepareResult{result}, add); err != nil {
			return nil, nil, nil, err
		}
	}
	// Native script aliases are independent resources, not an authored bundle.
	// Only the two actual native fonts accompany HTML/style/SVG adaptation.
	needsFonts := strings.HasPrefix(result.MediaType, "text/html") || strings.HasPrefix(result.MediaType, "text/css") || strings.HasPrefix(result.MediaType, "image/svg+xml")
	for _, asset := range r.native.assets.Assets {
		if needsFonts && asset.Inputs.Class == AssetNative && asset.Inputs.Provenance == AssetNativeFont {
			request, err := NativeStaticRequest(asset.Request)
			if err != nil {
				return nil, nil, nil, err
			}
			if err = add(request); err != nil {
				return nil, nil, nil, err
			}
		}
	}
	// A fresh catalog must refresh all competing asset expectations before
	// expanding this closure; baseline capture alone is not owner admission.
	seeds := needed
	var selected map[string]CapturedAsset
	for pass := 0; ; pass++ {
		needed = make(map[string]bool, len(seeds))
		for key := range seeds {
			needed[key] = true
		}
		if err := r.native.acquireDeliveryAssetInputs(ctx, needed); err != nil {
			return nil, nil, nil, err
		}
		inventory.ExternalLinks = append([]ExternalAssetLink{}, r.native.assets.ExternalLinks...)
		selected = map[string]CapturedAsset{}
		for changed := true; changed; {
			changed = false
			for _, asset := range r.native.assets.Assets {
				internal := asset.ResourceURL == "" && (asset.Request.Kind == SurfaceVisual || asset.Inputs.InventoryVisual != nil || asset.Inputs.Provenance == AssetDiagramSource)
				if asset.ResourceURL == "" && !internal {
					continue
				}
				logical, err := NativeStaticRequest(asset.Request)
				if err != nil {
					return nil, nil, nil, err
				}
				key, err := logical.Key()
				if err != nil || !needed[key] {
					continue
				}
				id, err := asset.Request.canonical()
				if err != nil {
					return nil, nil, nil, err
				}
				if _, exists := selected[string(id)]; exists {
					continue
				}
				selected[string(id)] = asset
				changed = true
				for _, sibling := range r.native.assets.Assets {
					if !internal && asset.Inputs.Class != AssetNative && sibling.ResourceURL != "" && sibling.Request.CanonicalArgs.(AssetArgs).Package == asset.Request.CanonicalArgs.(AssetArgs).Package {
						request, err := NativeStaticRequest(sibling.Request)
						if err != nil {
							return nil, nil, nil, err
						}
						if err = add(request); err != nil {
							return nil, nil, nil, err
						}
					}
				}
				if strings.HasPrefix(asset.Inputs.MediaType, "text/css") || strings.HasPrefix(asset.Inputs.MediaType, "image/svg+xml") || asset.Inputs.Composition != nil {
					for _, font := range r.native.assets.Assets {
						if font.Inputs.Class == AssetNative && font.Inputs.Provenance == AssetNativeFont {
							request, err := NativeStaticRequest(font.Request)
							if err != nil {
								return nil, nil, nil, err
							}
							if err = add(request); err != nil {
								return nil, nil, nil, err
							}
						}
					}
				}
				for _, dependency := range asset.Inputs.Dependencies {
					request, err := NativeStaticRequest(dependency)
					if err != nil {
						return nil, nil, nil, err
					}
					if err = add(request); err != nil {
						return nil, nil, nil, err
					}
				}
			}
		}
		// A dependency of reserved infrastructure can itself need the full
		// owner gate. If that gate refreshes inventory, expand from the original
		// seeds again, using this same closure logic and current dependencies.
		before := r.native.assets
		if err := r.native.acquireDeliveryAssetInputs(ctx, needed); err != nil {
			return nil, nil, nil, err
		}
		if r.native.assets == before {
			break
		}
		if pass != 0 {
			return nil, nil, nil, fmt.Errorf("native delivery inventory changed after owner acquisition")
		}
	}
	// The already prepared parent identifies its immediate delivery closure.
	// Retain only those request keys for catalog ordering, before missing native
	// cache entries return pending. This neither creates requests nor bypasses
	// their ordinary competing-owner/check/render/persistence path.
	if result.Asset == nil && strings.HasPrefix(result.MediaType, "text/html") {
		if r.native.priorityAssets == nil {
			r.native.priorityAssets = map[string]bool{}
		}
		for key := range needed {
			if !r.native.priorityAssets[key] && len(r.native.priorityAssets) >= 100000 {
				return nil, nil, nil, fmt.Errorf("native immediate asset priorities exceed finite bound")
			}
			r.native.priorityAssets[key] = true
		}
	}
	keys := make([]string, 0, len(selected))
	for key := range selected {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var missingRequests []SurfaceRequest
	for _, key := range keys {
		asset := selected[key]
		owned, err := r.native.describeDeliveryAsset(ctx, asset.Request)
		if err != nil {
			return nil, nil, nil, err
		}
		completed, err := r.completed(ctx, owned)
		if errors.Is(err, ErrSurfaceNotCompleted) {
			missingRequests = append(missingRequests, asset.Request)
			continue
		}
		if err != nil {
			return nil, nil, nil, err
		}
		inventory.Assets = append(inventory.Assets, asset)
		assets = append(assets, completed)
		// Source/check DTOs must be verified in the normal store and retained
		// in package ownership, without acquiring a public route or object URL.
		if asset.ResourceURL != "" && key != spec.canonicalRequest {
			units = append(units, SharedHostedUnit{Spec: owned, Result: completed})
		}
		logical, _ := NativeStaticRequest(asset.Request)
		logicalKey, _ := logical.Key()
		delete(needed, logicalKey)
	}
	if len(missingRequests) != 0 {
		if r.native.frontier != nil {
			if err := r.native.frontier.awaitDelivery(spec.canonicalRequest, missingRequests); err != nil {
				return nil, nil, nil, err
			}
		}
		return nil, nil, nil, ErrSurfaceNotCompleted
	}
	if len(needed) != 0 {
		for key := range needed {
			prepdiag.Block(ctx, key, "", "delivery_inventory_key_unresolved")
		}
		return nil, nil, nil, ErrSurfaceNotCompleted
	}
	return units, inventory, assets, nil
}
