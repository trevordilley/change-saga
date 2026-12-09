package server

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/prototypes"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/theme"
)

func validAssetRelative(name string) bool {
	return name != "" && name != "." && path.Clean(name) == name && !strings.HasPrefix(name, "/") && name != ".." && !strings.HasPrefix(name, "../") && !strings.ContainsAny(name, "\\\x00") && !hasReservedPart(name)
}
func assetMediaType(name string, data []byte) string {
	if media := mime.TypeByExtension(strings.ToLower(path.Ext(name))); media != "" {
		return media
	}
	// Match http.ServeContent, including files without a registered extension.
	return http.DetectContentType(data)
}
func authoredClass(media string) AssetContentClass {
	if strings.HasPrefix(media, "text/html") || strings.HasPrefix(media, "image/svg+xml") || strings.HasPrefix(media, "application/xhtml+xml") || strings.HasPrefix(media, "text/xml") || strings.HasPrefix(media, "application/xml") {
		return AssetActive
	}
	return AssetPassive
}
func assetRequest(kind SurfaceKind, logical string, args AssetArgs) SurfaceRequest {
	return SurfaceRequest{Kind: kind, Representation: RepresentationAsset, LogicalPath: logical, CanonicalArgs: args}
}

func inventoryVisualPath(visual requirements.InventoryVisualInputs) string {
	return "/technical/visuals/" + visual.Kind + "/" + visual.ID + "/" + visual.Revision + "/" + visual.Visual.Path
}

// InventoryVisualRequest identifies the existing deferred consistency-check
// surface. Its logical identity does not create a live resource route.
func InventoryVisualRequest(visual requirements.InventoryVisualInputs) SurfaceRequest {
	return assetRequest(SurfaceAsset, (&url.URL{Path: inventoryVisualPath(visual)}).EscapedPath(), AssetArgs{Package: visual.Target + ":" + visual.Revision, File: visual.Visual.Path})
}

// CaptureAssetInventory reads a selected tree only during its callback lifetime.
// It performs no Markdown/template/SVG render, cache write or source mutation.
// Native manifests validate exact asset/source digests before bytes are copied.
func CaptureAssetInventory(ctx context.Context, selected SelectedSnapshot) (*AssetInventory, error) {
	document, validation, err := saga.LoadNarrative(selected.SagaRoot)
	if err != nil {
		return nil, err
	}
	if !validation.Valid {
		return nil, fmt.Errorf("asset inventory requires valid selected Saga: %v", validation.Issues)
	}
	return captureAssetInventory(ctx, selected, document)
}

func captureAssetInventory(ctx context.Context, selected SelectedSnapshot, document *saga.Saga) (*AssetInventory, error) {
	prototypeDependencies := map[string][]string{}
	packageEntries := map[string]string{}
	assetKeys := map[string]int{}
	inventory := &AssetInventory{FontPackages: map[string]StaticFontPackage{}, Assets: []CapturedAsset{}, ExternalLinks: []ExternalAssetLink{}}
	sagaTheme, err := theme.Load(selected.SagaRoot)
	if err != nil {
		return nil, fmt.Errorf("required theme %s: %w", theme.FileName, err)
	}
	var themeSource []byte
	if sagaTheme != nil {
		themeSource, err = os.ReadFile(filepath.Join(selected.SagaRoot, theme.FileName))
		if err != nil {
			return nil, err
		}
	}
	add := func(kind SurfaceKind, logical string, args AssetArgs, inputs AssetSurfaceInputs) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if inputs.ThemeStylesheet || inputs.ApplySlideTheme {
			inputs.ThemeSource = append([]byte{}, themeSource...)
		}
		if inputs.Composition != nil || inputs.InventoryVisual != nil && inputs.InventoryVisual.Composition != nil {
			regular, _ := diagram.Font()
			mono, _ := diagram.MonoFont()
			inputs.FontDigests = []string{coderef.DigestBytes(regular), coderef.DigestBytes(mono)}
		}
		escapedPath := (&url.URL{Path: logical}).EscapedPath()
		request := assetRequest(kind, escapedPath, args)
		key, err := request.canonical()
		if err != nil {
			return fmt.Errorf("required asset %s/%s: %w", args.Package, args.File, err)
		}
		resourceURL := escapedPath
		if kind == SurfaceVisual || inputs.InventoryVisual != nil || inputs.Provenance == AssetDiagramSource {
			resourceURL = ""
		}
		inputs.ResourceURL = resourceURL
		if existingIndex, ok := assetKeys[string(key)]; ok {
			existing := inventory.Assets[existingIndex]
			before, err := existing.Inputs.canonicalSurfaceInputs()
			if err != nil {
				return err
			}
			after, err := inputs.canonicalSurfaceInputs()
			if err != nil {
				return err
			}
			if !bytes.Equal(before[0].Value, after[0].Value) {
				return fmt.Errorf("asset identity collision: %s %s", args.Package, args.File)
			}
			return nil
		}
		assetKeys[string(key)] = len(inventory.Assets)
		inventory.Assets = append(inventory.Assets, CapturedAsset{Request: request, Inputs: inputs, ResourceURL: resourceURL})
		return nil
	}
	names := make([]string, 0, len(shellAssets))
	for name := range shellAssets {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		asset := shellAssets[name]
		if err := add(SurfaceAsset, asset.Path(), AssetArgs{Package: "native-shell", File: name}, AssetSurfaceInputs{Bytes: append([]byte{}, asset.body...), MediaType: asset.contentType, Class: AssetNative, Provenance: AssetNativeShell, Headers: []fragmentcache.Header{{Name: fragmentcache.HeaderCacheControl, Value: fragmentcache.CacheImmutable}}}); err != nil {
			return nil, err
		}
	}
	// Legacy unversioned native aliases remain native bytes too.
	for _, alias := range []struct{ path, name string }{{"/app.js", "app.js"}, {"/theme.js", "theme.js"}} {
		asset := shellAssets[alias.name]
		if err := add(SurfaceAsset, alias.path, AssetArgs{Package: "native-shell", File: alias.path[1:]}, AssetSurfaceInputs{Bytes: append([]byte{}, asset.body...), MediaType: asset.contentType, Class: AssetNative, Provenance: AssetNativeShell, Headers: []fragmentcache.Header{{Name: fragmentcache.HeaderCacheControl, Value: fragmentcache.CacheNoStore}}}); err != nil {
			return nil, err
		}
	}
	if err := add(SurfaceAsset, "/theme.css", AssetArgs{Package: "native-theme", File: theme.FileName}, AssetSurfaceInputs{MediaType: "text/css; charset=utf-8", Class: AssetNative, Provenance: AssetNativeTheme, Headers: []fragmentcache.Header{{Name: fragmentcache.HeaderCacheControl, Value: fragmentcache.CacheNoCache}}, Theme: sagaTheme, ThemeStylesheet: true}); err != nil {
		return nil, err
	}
	fontDeps := []SurfaceRequest{}
	for _, font := range []struct {
		path string
		read func() ([]byte, string)
	}{{diagram.FontPath, diagram.Font}, {diagram.MonoFontPath, diagram.MonoFont}} {
		data, _ := font.read()
		args := AssetArgs{Package: "native-font", File: path.Base(font.path)}
		if err := add(SurfaceAsset, font.path, args, AssetSurfaceInputs{Bytes: append([]byte{}, data...), MediaType: "font/ttf", Class: AssetNative, Provenance: AssetNativeFont, Headers: []fragmentcache.Header{{Name: fragmentcache.HeaderAccessControlAllowOrigin, Value: "*"}, {Name: fragmentcache.HeaderCacheControl, Value: fragmentcache.CacheFont}, {Name: fragmentcache.HeaderContentTypeOptions, Value: "nosniff"}}}); err != nil {
			return nil, err
		}
		fontDeps = append(fontDeps, assetRequest(SurfaceAsset, font.path, args))
	}
	addFile := func(pkg, packageRoot, logical, file string, data []byte, media string, styled bool, source AssetSourceIdentity, provenance AssetProvenance) error {
		if !validAssetRelative(file) {
			return fmt.Errorf("required asset %s/%s has reserved or unsafe path", pkg, file)
		}
		if media == "" {
			media = assetMediaType(file, data)
		}
		// The caller declares the native package's containment root when it
		// constructs this URL; entry aliases need not end in their stored file.
		root := (&url.URL{Path: packageRoot}).EscapedPath()
		visualSelection := styled && (strings.HasPrefix(media, "text/html") || strings.HasPrefix(media, "image/svg+xml"))
		// Native fragment/Plan/review file handlers decide style injection from
		// the registered filename MIME before ServeContent sniffs an unknown
		// extension. Sniffed HTML remains active content, but is served unstyled.
		styleMedia := mime.TypeByExtension(strings.ToLower(path.Ext(file)))
		styledVisual := styled && (strings.HasPrefix(styleMedia, "text/html") || strings.HasPrefix(styleMedia, "image/svg+xml"))
		cacheControl := fragmentcache.CacheNoCache
		if provenance == AssetAuthoredSlide && !strings.HasPrefix(logical, "/f/") {
			cacheControl = fragmentcache.CacheNoStore
		}
		inputs := authoredAssetInputs(media, data, source, provenance)
		inputs.ApplySlideTheme = styledVisual
		inputs.Headers[1].Value = cacheControl
		schemes := []string{""}
		if visualSelection {
			// The native visual UI still emits these finite scheme URLs even
			// when unknown-extension ServeContent does not consume the scheme.
			schemes = []string{"", "light", "dark"}
		}
		if styledVisual {
			inputs.Theme = sagaTheme
			inputs.Dependencies = fontDeps
		}
		for _, scheme := range schemes {
			if err := add(SurfaceAsset, logical, AssetArgs{Package: pkg, File: file, Scheme: scheme}, inputs); err != nil {
				return err
			}
			request := assetRequest(SurfaceAsset, (&url.URL{Path: logical}).EscapedPath(), AssetArgs{Package: pkg, File: file, Scheme: scheme})
			selector, err := request.canonical()
			if err != nil {
				return err
			}
			inventory.FontPackages[string(selector)] = StaticFontPackage{Package: pkg, RootURL: root}
		}
		return nil
	}
	var walkSection func(*saga.Section) error
	walkSection = func(section *saga.Section) error {
		if section == nil {
			return nil
		}
		for _, fragment := range section.Fragments {
			packageEntries[fragment.Target] = fragment.Entrypoint
			// Projected flat slides share a directory; their explicit files are captured
			// separately rather than importing adjacent slide records as package assets.
			if fragment.SlideMeta != nil {
				continue
			}
			err := walkAssetTree(ctx, selected.SagaRoot, fragment.Directory, true, func(file string, data []byte) error {
				media := assetMediaType(file, data)
				return addFile(fragment.Target, "/f/"+fragment.ID+"/", "/f/"+fragment.ID+"/"+file, file, data, media, true, AssetSourceIdentity{Path: path.Join(fragment.Path, file)}, AssetAuthoredFragment)
			})
			if err != nil {
				return fmt.Errorf("fragment %s: %w", fragment.Target, err)
			}
		}
		for _, child := range section.Children {
			if err := walkSection(child); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walkSection(document.Section); err != nil {
		return nil, err
	}
	captureDeck := func(deck *saga.Deck, base string) error {
		if deck == nil {
			return nil
		}
		for _, slide := range deck.Slides {
			packageEntries[slide.Target] = slide.Entrypoint
			relativeDirectory, err := filepath.Rel(selected.SagaRoot, slide.Directory)
			if err != nil {
				return err
			}
			// Legacy slides own a whole package. Native flat decks permit only
			// regular content-addressed files, selected explicitly below.
			if strings.HasSuffix(slide.Directory, ".slide") {
				if err := walkAssetTree(ctx, selected.SagaRoot, slide.Directory, true, func(file string, data []byte) error {
					logical := "/f/" + slide.ID + "/" + file
					if file == slide.Entrypoint && base != "/f/" {
						logical = base + slide.ID
					}
					root := "/f/" + slide.ID + "/"
					if file == slide.Entrypoint && base != "/f/" {
						root = base
					}
					return addFile(slide.Target, root, logical, file, data, "", true, AssetSourceIdentity{Path: path.Join(filepath.ToSlash(relativeDirectory), file)}, AssetAuthoredSlide)
				}); err != nil {
					return err
				}
				continue
			}
			data, err := readAssetFile(selected.SagaRoot, slide.Directory, slide.Entrypoint)
			if err != nil {
				return fmt.Errorf("slide %s asset %s: %w", slide.Target, slide.Entrypoint, err)
			}
			logical := base + slide.ID
			if base == "/f/" {
				logical += "/" + slide.Entrypoint
			}
			root := base
			if base == "/f/" {
				root += slide.ID + "/"
			}
			if err := addFile(slide.Target, root, logical, slide.Entrypoint, data, assetMediaType(slide.Entrypoint, data), true, AssetSourceIdentity{Path: path.Join(filepath.ToSlash(relativeDirectory), slide.Entrypoint)}, AssetAuthoredSlide); err != nil {
				return err
			}
			if slide.Diagram != nil {
				source, err := readAssetFile(selected.SagaRoot, slide.Directory, slide.Diagram.Source)
				if err != nil {
					return err
				}
				if coderef.DigestBytes(source) != slide.Diagram.SourceDigest {
					return fmt.Errorf("slide %s diagram %s digest mismatch", slide.Target, slide.Diagram.Source)
				}
				// This is a captured renderer/notes input, not an invented live
				// response for Plan/review sidecars under the fragment route.
				if err := add(SurfaceAsset, "/f/"+slide.ID+"/"+slide.Diagram.Source, AssetArgs{Package: slide.Target, File: slide.Diagram.Source}, AssetSurfaceInputs{Bytes: source, MediaType: "application/json", Class: AssetPassive, Provenance: AssetDiagramSource, Source: AssetSourceIdentity{Digest: slide.Diagram.SourceDigest, Path: path.Join(filepath.ToSlash(relativeDirectory), slide.Diagram.Source)}}); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, deck := range append(append([]*saga.Deck{}, document.Decks...), document.Onboarding...) {
		if err := captureDeck(deck, "/f/"); err != nil {
			return nil, err
		}
	}
	for _, review := range document.Reviews {
		if err := captureDeck(review.Deck, "/reviews/"+review.ID+"/visual/"); err != nil {
			return nil, err
		}
	}
	for _, plan := range document.Plans {
		if err := captureDeck(plan.Deck, "/plans/"+plan.ID+"/visual/"); err != nil {
			return nil, err
		}
	}
	registry, err := prototypes.Load(selected.SagaRoot, document.Manifest.ID)
	if err != nil {
		return nil, fmt.Errorf("prototype registry: %w", err)
	}
	addComposition := func(pkg, logical, file string, composition diagram.CompositionInputs, options diagram.Options) error {
		// Prototype nodes in both the main board and nested native source documents
		// name exact saved revisions. Resolve them against bounded original history.
		docs := []diagram.Document{composition.Document}
		for _, source := range composition.Sources {
			if source.Source.Document != nil {
				docs = append(docs, *source.Source.Document)
			}
		}
		for _, doc := range docs {
			for _, element := range doc.Elements {
				if element.Kind == "prototype" && element.Source != nil {
					_, revision, err := registry.ResolvePinAt(element.Source.Target, element.Source.Revision, selected.View.SagaGitSource)
					if err != nil {
						return fmt.Errorf("visual %s prototype %s: %w", pkg, element.ID, err)
					}
					prototypeDependencies[pkg] = append(prototypeDependencies[pkg], element.Source.Target+":"+revision.ID)
				}
			}
		}
		for _, scheme := range []string{"", "light", "dark"} {
			if err := add(SurfaceVisual, logical, AssetArgs{Package: pkg, File: file, Scheme: scheme}, AssetSurfaceInputs{MediaType: "image/svg+xml", Class: AssetNative, Provenance: AssetNativeRenderer, Theme: sagaTheme, ApplySlideTheme: true, Composition: &composition, Options: options, Dependencies: fontDeps}); err != nil {
				return err
			}
		}
		return nil
	}
	visuals, err := requirements.CaptureInventoryVisuals(selected.SagaRoot, document.Manifest.ID, selected.View.SagaGitSource)
	if err != nil {
		return nil, err
	}
	visualDependencies := []SurfaceRequest{}
	for _, visual := range visuals {
		request := InventoryVisualRequest(visual)
		if err := add(request.Kind, inventoryVisualPath(visual), request.CanonicalArgs.(AssetArgs), AssetSurfaceInputs{MediaType: visual.Visual.MediaType, Class: AssetActive, Provenance: AssetInventoryVisual, Source: AssetSourceIdentity{Digest: visual.Visual.Digest, Path: visual.Visual.Path}, InventoryVisual: &visual}); err != nil {
			return nil, err
		}
		visualDependencies = append(visualDependencies, request)
	}
	ids, err := requirements.ListWhiteboardIDs(selected.SagaRoot)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		revision, composition, err := requirements.LoadWhiteboardCompositionWithOptions(selected.SagaRoot, document.Manifest.ID, id, "", requirements.LoadOptions{GitSource: &selected.View.SagaGitSource})
		if err != nil {
			return nil, fmt.Errorf("whiteboard %s: %w", id, err)
		}
		if revision != nil {
			if err := addComposition("urn:change-saga:"+document.Manifest.ID+":whiteboard:"+id, "/technical/whiteboards/"+id+"/visual", "visual.svg", composition, diagram.Options{Title: revision.Name}); err != nil {
				return nil, err
			}
		}
	}
	for _, plan := range document.Plans {
		if plan.DataModel != nil && plan.DataModel.Diagram != nil {
			composition, err := diagram.ResolveComposition(*plan.DataModel.Diagram, nil)
			if err != nil {
				return nil, err
			}
			inputs, err := composition.CaptureInputs()
			if err != nil {
				return nil, err
			}
			if err := addComposition(plan.Target, "/plans/"+plan.ID+"/data-model/visual", "data-model.svg", inputs, diagram.Options{Title: plan.Title + " — Data Model", Description: plan.DataModel.Summary}); err != nil {
				return nil, err
			}
		}
	}
	for _, prototype := range registry.Prototypes {
		for _, revision := range prototype.Revisions {
			target, _ := prototypes.PrototypeURN(document.Manifest.ID, prototype.Identity.ID)
			pkg := target + ":" + revision.ID
			packageEntries[pkg] = revision.Source.Entrypoint
			if revision.Source.Kind == prototypes.SourceRepo {
				packageEntries[pkg] = revision.Source.RepoEntry()
			}
			external, err := capturePrototypePackageAssets(ctx, selected, document, registry, prototype, revision, func(pkg, logical, file string, data []byte, source AssetSourceIdentity, provenance AssetProvenance) error {
				if !strings.HasSuffix(logical, "/"+file) {
					return fmt.Errorf("prototype package URL lost its native relative path")
				}
				return addFile(pkg, strings.TrimSuffix(logical, file), logical, file, data, "", false, source, provenance)
			})
			if err != nil {
				return nil, err
			}
			if external != nil {
				inventory.ExternalLinks = append(inventory.ExternalLinks, *external)
			}
		}
	}
	// Every package member is a logical dependency of its entry document.
	// This includes unobserved files without making every member depend on
	// every other member. Native in-canvas prototype nodes name whole packages.
	members := map[string][]SurfaceRequest{}
	for _, asset := range inventory.Assets {
		args := asset.Request.CanonicalArgs.(AssetArgs)
		if args.Scheme == "" {
			members[args.Package] = append(members[args.Package], asset.Request)
		}
	}
	for i := range inventory.Assets {
		asset := &inventory.Assets[i]
		args := asset.Request.CanonicalArgs.(AssetArgs)
		if args.File != packageEntries[args.Package] && asset.Inputs.Composition == nil {
			continue
		}
		required := append([]SurfaceRequest{}, members[args.Package]...)
		for _, pkg := range prototypeDependencies[args.Package] {
			required = append(required, members[pkg]...)
		}
		if asset.Inputs.Composition != nil {
			required = append(required, visualDependencies...)
		}
		seen := map[string]bool{}
		own, err := asset.Request.canonical()
		if err != nil {
			return nil, err
		}
		dependencies := []SurfaceRequest{}
		for _, dep := range append(asset.Inputs.Dependencies, required...) {
			key, err := dep.canonical()
			if err != nil {
				return nil, err
			}
			if !seen[string(key)] && string(key) != string(own) {
				dependencies = append(dependencies, dep)
				seen[string(key)] = true
			}
		}
		asset.Inputs.Dependencies = dependencies
	}
	sort.Slice(inventory.Assets, func(i, j int) bool {
		a, _ := inventory.Assets[i].Request.canonical()
		b, _ := inventory.Assets[j].Request.canonical()
		return string(a) < string(b)
	})
	return inventory, ctx.Err()
}

// walkAssetTree rejects symlinks (including directories), special files and
// nested reserved paths. Only known Saga metadata at the package root is skipped.
func walkAssetTree(ctx context.Context, sagaRoot, root string, fragment bool, yield func(string, []byte) error) error {
	if err := checkAssetAncestors(sagaRoot, root); err != nil {
		return err
	}
	count, total := 0, 0
	return filepath.WalkDir(root, func(full string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			return walkErr
		}
		if full == root {
			return nil
		}
		rel, err := filepath.Rel(root, full)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if fragment && !strings.Contains(rel, "/") && (hasReservedPart(rel) || rel == "slide.json") {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !validAssetRelative(rel) {
			return fmt.Errorf("required asset %s has reserved or unsafe path", rel)
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("required asset %s is a symlink", rel)
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("required asset %s is not a regular file", rel)
		}
		count++
		total += int(info.Size())
		if count > 10000 || info.Size() > 64<<20 || total > 128<<20 {
			return fmt.Errorf("asset package exceeds capture limit at %s", rel)
		}
		data, err := os.ReadFile(full)
		if err != nil {
			return fmt.Errorf("required asset %s: %w", rel, err)
		}
		return yield(rel, data)
	})
}
func checkAssetAncestors(root, full string) error {
	root = filepath.Clean(root)
	full = filepath.Clean(full)
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("asset escapes package: %s", rel)
	}
	current := root
	parts := []string{}
	if rel != "." {
		parts = strings.Split(rel, string(filepath.Separator))
	}
	for _, part := range append([]string{""}, parts...) {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if err != nil {
			return err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("unsafe asset directory %s", part)
		}
	}
	return nil
}
func readAssetFile(root, dir, name string) ([]byte, error) {
	if !validAssetRelative(name) {
		return nil, fmt.Errorf("unsafe asset path %s", name)
	}
	full := filepath.Join(dir, filepath.FromSlash(name))
	if err := checkAssetAncestors(root, filepath.Dir(full)); err != nil {
		return nil, err
	}
	info, err := os.Lstat(full)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("asset %s is not a regular file", name)
	}
	return os.ReadFile(full)
}

type repoAssetFile struct {
	Name  string
	Bytes []byte
}

func captureRepoPackage(ctx context.Context, repo string, source prototypes.Source) ([]repoAssetFile, error) {
	if repo == "" {
		return nil, fmt.Errorf("required original source repository is unavailable")
	}
	// Verify the authored package pin; never substitute selected/current bytes.
	object, err := gitexec.Output(ctx, "-C", repo, "rev-parse", "--verify", source.Commit+":"+source.RepoPackage())
	if err != nil || strings.TrimSpace(string(object)) != source.Object {
		return nil, fmt.Errorf("required pinned package %s at %s object %s is unavailable or mismatched", source.RepoPackage(), source.Commit, source.Object)
	}
	if source.Root == "" {
		listed, err := gitexec.Output(ctx, "-C", repo, "ls-tree", "-z", source.Commit, "--", source.Entrypoint)
		if err != nil || !(strings.HasPrefix(string(listed), "100644 blob ") || strings.HasPrefix(string(listed), "100755 blob ")) {
			return nil, fmt.Errorf("required pinned asset %s is a symlink or unsupported object", source.Entrypoint)
		}
	}
	names := []string{source.RepoEntry()}
	if source.Root != "" {
		tree, err := gitexec.Output(ctx, "-C", repo, "ls-tree", "-r", "-z", source.Commit+":"+source.Root)
		if err != nil {
			return nil, err
		}
		names = nil
		for _, record := range strings.Split(string(tree), "\x00") {
			if record == "" {
				continue
			}
			meta, name, ok := strings.Cut(record, "\t")
			fields := strings.Fields(meta)
			if !ok || len(fields) != 3 || fields[1] != "blob" || fields[0] != "100644" && fields[0] != "100755" {
				return nil, fmt.Errorf("required repository asset %s is a symlink, submodule or unsupported object", name)
			}
			names = append(names, name)
		}
	}
	if len(names) > prototypes.MaxHTMLFiles {
		return nil, fmt.Errorf("pinned package %s exceeds file limit", source.RepoPackage())
	}
	result := []repoAssetFile{}
	total := 0
	entry := false
	for _, name := range names {
		if !validAssetRelative(name) {
			return nil, fmt.Errorf("required pinned asset %s has reserved or unsafe path", name)
		}
		data, ok := prototypes.ReadRepoFile(ctx, repo, source, name)
		if !ok {
			return nil, fmt.Errorf("required pinned asset %s at %s:%s is unavailable", name, source.Commit, source.RepoPackage())
		}
		total += len(data)
		if len(data) > prototypes.MaxHTMLFileBytes || total > prototypes.MaxHTMLPackageBytes {
			return nil, fmt.Errorf("pinned package size limit at %s", name)
		}
		entry = entry || name == source.RepoEntry()
		result = append(result, repoAssetFile{name, append([]byte{}, data...)})
	}
	if !entry {
		return nil, fmt.Errorf("required pinned entrypoint %s at %s is missing", source.Entrypoint, source.Commit)
	}
	return result, ctx.Err()
}

// capturePrototypePackageAssets is shared by the complete asset catalog and
// exact saved technical reading compositions. All resource bytes, containment
// checks and provenance remain with the native asset family.
func capturePrototypePackageAssets(ctx context.Context, selected SelectedSnapshot, document *saga.Saga, registry prototypes.Document, prototype prototypes.Prototype, revision prototypes.Revision, add func(string, string, string, []byte, AssetSourceIdentity, AssetProvenance) error) (*ExternalAssetLink, error) {
	target, _ := prototypes.PrototypeURN(document.Manifest.ID, prototype.Identity.ID)
	pkg := target + ":" + revision.ID

	switch revision.Source.Kind {
	case prototypes.SourceExternal, prototypes.SourceEmbed:
		link := ExternalAssetLink{Target: target, Revision: revision.ID, URL: revision.Source.URL, EmbedURL: revision.Source.EmbedURL, Allowlist: revision.Source.Allowlist}
		if link.URL == "" {
			link.URL = revision.Source.FallbackURL
		}
		return &link, nil
	case prototypes.SourceHTML:
		if err := registry.CheckFiles(prototype, revision); err != nil {
			return nil, fmt.Errorf("prototype %s revision %s: %w", target, revision.ID, err)
		}
		dir, err := registry.RevisionDir(prototype, revision.ID)
		if err != nil {
			return nil, err
		}
		if err := walkAssetTree(ctx, selected.SagaRoot, filepath.Join(dir, "html"), false, func(file string, data []byte) error {
			rel := "html/" + file
			return add(pkg, prototypeFileHref(prototype.Identity.ID, revision.ID, rel), rel, data, AssetSourceIdentity{Digest: revision.Source.ContentDigest}, AssetHTMLPrototype)
		}); err != nil {
			return nil, fmt.Errorf("prototype %s revision %s: %w", target, revision.ID, err)
		}
	case prototypes.SourceRepo:
		files, err := captureRepoPackage(ctx, selected.View.OriginalSourceRepository, revision.Source)
		if err != nil {
			return nil, fmt.Errorf("prototype %s revision %s: %w", target, revision.ID, err)
		}
		repository := document.Manifest.Source.Repository
		var repositoryKind fragmentcache.NamespaceKind
		if selected.View.Snapshot.Source != nil {
			repository = selected.View.Snapshot.Source.Repository.ID
			repositoryKind = selected.View.Snapshot.Source.Repository.Kind
		}
		for _, file := range files {
			repositoryPath, _ := revision.Source.RepoFile(file.Name)
			if err := add(pkg, prototypeFileHref(prototype.Identity.ID, revision.ID, file.Name), file.Name, file.Bytes, AssetSourceIdentity{Repository: repository, RepositoryKind: repositoryKind, Commit: revision.Source.Commit, Object: revision.Source.Object, Path: repositoryPath}, AssetRepositoryPrototype); err != nil {
				return nil, err
			}
		}
	default:
		return nil, fmt.Errorf("prototype %s revision %s has unsupported source %s", target, revision.ID, revision.Source.Kind)
	}
	return nil, ctx.Err()
}

func authoredAssetInputs(media string, data []byte, source AssetSourceIdentity, provenance AssetProvenance) AssetSurfaceInputs {
	return AssetSurfaceInputs{Bytes: append([]byte{}, data...), MediaType: media, Class: authoredClass(media), Provenance: provenance, Source: source, Headers: []fragmentcache.Header{{Name: fragmentcache.HeaderContentSecurityPolicy, Value: authoredContentPolicy}, {Name: fragmentcache.HeaderCacheControl, Value: fragmentcache.CacheNoCache}}}
}
