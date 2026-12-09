package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

// StaticExportOptions configures a single explicit publication. Existing output
// is never replaced. CacheRoot follows fragmentcache.Open's normal convention;
// empty uses the ordinary user cache, with the original Saga as owner.
type StaticExportOptions struct {
	Output, BasePath, CacheRoot string
}

type StaticExportReport struct {
	Closure     StaticClosureReport           `json:"closure"`
	ShellPolicy string                        `json:"shell_policy"`
	Context     fragmentcache.SnapshotContext `json:"context"`
	Output      string                        `json:"output"`
	BasePath    string                        `json:"base_path"`
	Prepared    int                           `json:"prepared"`
	Reused      int                           `json:"reused"`
}

// ExportStatic captures through the original native owners, warms their normal
// store, and publishes only the closed, verified standalone file table.
func ExportStatic(ctx context.Context, selection SnapshotSelection, options StaticExportOptions) (StaticExportReport, error) {
	fail := func(err error) (StaticExportReport, error) { return StaticExportReport{}, err }
	prefix, err := staticPrefix(options.BasePath)
	if err != nil {
		return fail(err)
	}
	base := prefix + "/"
	output, err := staticExportOutput(ctx, options.Output, selection)
	if err != nil {
		return fail(err)
	}
	cacheRoot := options.CacheRoot
	if cacheRoot == "" {
		cacheRoot = os.Getenv(fragmentcache.DirEnv)
	}
	if cacheRoot == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return fail(err)
		}
		cacheRoot = filepath.Join(cache, "change-saga")
	}
	cacheRoot, err = staticExportResolvedPath(cacheRoot)
	if err != nil {
		return fail(err)
	}
	if staticExportOverlap(output, cacheRoot) {
		return fail(fmt.Errorf("output overlaps the normal cache root"))
	}
	if err = staticExportOutsideGit(ctx, cacheRoot); err != nil {
		return fail(fmt.Errorf("fragment cache placement: %w", err))
	}
	selection, err = staticExportSelection(ctx, selection)
	if err != nil {
		return fail(err)
	}
	var captured *CapturedStaticRoutes
	var fontPackages map[string]StaticFontPackage
	err = ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, selected SelectedSnapshot) error {
		facts, err := captureStaticExportNativeFacts(ctx, selected)
		if err != nil {
			return err
		}
		captured, err = CaptureStaticRoutes(ctx, selected, facts)
		if err != nil {
			return err
		}
		fontPackages = captured.FontPackages
		return selected.ValidateSourceInputs(ctx)
	})
	if err != nil {
		return fail(err)
	}
	var store *fragmentcache.Store
	store, err = fragmentcache.Open(cacheRoot, captured.View.Owner)
	if err != nil {
		return fail(err)
	}
	if staticExportOverlap(output, store.Root()) {
		return fail(fmt.Errorf("output overlaps the normal fragment cache"))
	}
	p := SurfacePreparer{Store: store, Producer: captured.Registry}
	ready, counts, err := prepareStaticExportBatch(ctx, captured, p)
	if err != nil {
		return fail(err)
	}
	// The existing closure assembler rechecks native discoveries/response policy
	// from the warmed descriptors. No alternate route extractor is introduced.
	manifest, err := captured.Prepare(ctx, p)
	if err != nil {
		return fail(err)
	}
	key := manifest.Context
	if err = verifyStaticClosureNative(ctx, captured, manifest, ready); err != nil {
		return fail(err)
	}
	files := staticExportFiles{}
	var projections []staticClosureProjection
	objectURL := func(d fragmentcache.Descriptor) (string, error) {
		if err := d.Validate(); err != nil {
			return "", err
		}
		return base + "_saga/objects/" + strings.TrimPrefix(string(d.Output), "sha256:") + ".bin", nil
	}
	// Raw active assets stay private in the normal cache. Package artifacts
	// below are the only public authority for authored resources.
	inventory := &AssetInventory{ExternalLinks: append([]ExternalAssetLink{}, captured.ExternalLinks...)}
	var assets []PrepareResult
	var shells []StaticHTMXShell
	selectors := append([]string{}, captured.Registry.registered...)
	sort.Strings(selectors)
	for _, selector := range selectors {
		spec, result := captured.Registry.specs[selector].spec, ready[selector]
		if input, ok := spec.OwnedInputs.(AssetSurfaceInputs); ok {
			inventory.Assets = append(inventory.Assets, CapturedAsset{Request: spec.SurfaceRequest, Inputs: input, ResourceURL: input.ResourceURL})
			assets = append(assets, result)
		}
		if spec.Kind == SurfacePageShell {
			shell, err := CaptureStaticHTMXShell(spec, result)
			if err != nil {
				return fail(err)
			}
			shells = append(shells, shell)
		}
	}
	fonts, err := prepareStaticExportFonts(ctx, p, assets, base, fontPackages)
	if err != nil {
		return fail(err)
	}
	packages, err := p.PrepareStaticPackages(ctx, inventory, assets, StaticPackageOptions{BasePath: base, SchemeVariants: []string{"", "light", "dark"}, Fonts: fonts.Resources})
	if err != nil {
		return fail(err)
	}
	var activeAssets []PrepareResult
	for _, object := range manifest.Objects {
		if object.Use == StaticPublicRead && object.Asset != nil && authoredClass(object.Descriptor.ContentType) == AssetActive {
			activeAssets = append(activeAssets, ready[object.Selector])
		}
	}
	requests, err := p.PrepareStaticRequests(ctx, manifest, StaticRequestOptions{BasePath: base, ObjectURL: objectURL, ActiveAssets: activeAssets})
	if err != nil {
		return fail(err)
	}
	directories, err := p.PrepareStaticDirectories(ctx, manifest, base)
	if err != nil {
		return fail(err)
	}
	htmx, err := p.PrepareStaticHTMX(ctx, requests, shells)
	if err != nil {
		return fail(err)
	}
	var nativeHTML, nativeFonts []PrepareResult
	for _, entry := range requests.Config.Entries {
		result := ready[entry.Selector]
		if result.Asset == nil && strings.HasPrefix(result.MediaType, "text/html") {
			nativeHTML = append(nativeHTML, result)
		}
		if result.Asset != nil && result.Asset.Class == AssetNative && result.Asset.Provenance == AssetNativeFont {
			nativeFonts = append(nativeFonts, result)
		}
	}
	navigation, err := p.PrepareStaticNavigation(ctx, requests, htmx, StaticNavigationOptions{
		Directory: &directories, Packages: &packages, NativeHTML: nativeHTML, NativeFonts: nativeFonts,
	})
	if err != nil {
		return fail(err)
	}
	entries, err := StaticEntries(manifest, prefix, nil, func(fragmentcache.Descriptor) (string, error) { return navigation.Launcher.Path, nil })
	if err != nil {
		return fail(err)
	}
	// Keep every projection in the ordinary store, including the inert document
	// payload. Only the explicitly public artifacts enter the file table.
	counted := map[fragmentcache.InputKey]bool{}
	for _, result := range ready {
		counted[result.descriptor.Input] = true
	}
	persist := func(result PrepareResult) error {
		if !staticHTMXCompletedReceipt(result) {
			return fmt.Errorf("incomplete export projection")
		}
		if !counted[result.descriptor.Input] {
			_, hit := store.Lookup(result.descriptor.Input, result.descriptor.Surface, result.descriptor.Renderer)
			if hit {
				counts.Reused++
			} else {
				counts.Prepared++
			}
			counted[result.descriptor.Input] = true
		}
		_, err := p.EnsurePersist(ctx, key, result)
		return err
	}
	for _, font := range fonts.Resources {
		if err = persist(font.Result); err != nil {
			return fail(err)
		}
	}
	if err = persist(packages.Manifest); err != nil {
		return fail(err)
	}
	if packages.Documents.Payload.descriptor != nil {
		if err = persist(packages.Documents.Payload); err != nil {
			return fail(err)
		}
	}
	add := func(logical string, result PrepareResult) error {
		if err := persist(result); err != nil {
			return err
		}
		projections = append(projections, staticClosureProjection{Path: logical, Descriptor: *result.descriptor})
		return files.addURL(base, logical, result.Body, result.OutputDigest)
	}
	for _, artifact := range packages.Artifacts {
		if err = add(artifact.Path, artifact.Result); err != nil {
			return fail(err)
		}
	}
	for _, artifact := range []StaticRequestArtifact{requests.Initializer, requests.Bootstrap, htmx.Initializer, htmx.Bootstrap, navigation.Initializer, navigation.Bootstrap, navigation.Launcher, {Path: directories.Path, Result: directories.Result}} {
		if err = add(artifact.Path, artifact.Result); err != nil {
			return fail(err)
		}
	}
	for _, object := range manifest.Objects {
		// Request transport needs concrete bytes for every public native read,
		// but raw active resources are served only through isolated packages.
		if object.Use != StaticPublicRead || object.Asset != nil && authoredClass(object.Descriptor.ContentType) == AssetActive {
			continue
		}
		result := ready[object.Selector]
		url, err := objectURL(object.Descriptor)
		if err != nil {
			return fail(err)
		}
		if err = files.addURL(base, url, result.Body, object.Descriptor.Output); err != nil {
			return fail(err)
		}
	}
	for _, entry := range entries {
		if err = files.add(entry.File, entry.Body, entry.Output); err != nil {
			return fail(err)
		}
	}
	if err = files.verifyRequests(base, requests.Config); err != nil {
		return fail(err)
	}
	publication := staticExportPublication{Complete: true, Native: manifest, BasePath: base, ShellPolicy: selectedShellReceiptPolicy,
		PackageResources: append(append([]StaticPackageResource{}, packages.Resources...), packages.SchemeVariants...),
		NativeLimits:     staticClosureNativeLimits(captured, ready), Artifacts: files.artifacts(), Requests: requests.Config, HTMX: htmx.Config, Navigation: navigation.Config,
		Projections: projections, Capabilities: StaticNativeRouteAudit(),
		RequestInitializer: requests.Initializer.Path, HTMXInitializer: htmx.Initializer.Path, NavigationInitializer: navigation.Initializer.Path}
	closure, err := verifyStaticClosure(ctx, publication, func(name string) ([]byte, error) {
		file, ok := files[name]
		if !ok {
			return nil, fs.ErrNotExist
		}
		return file.body, nil
	})
	if err != nil {
		return fail(err)
	}
	publication.Closure = closure
	data, err := json.MarshalIndent(publication, "", "  ")
	if err != nil {
		return fail(err)
	}
	if err = files.add("manifest.json", append(data, '\n'), fragmentcache.DigestOutput(append(data, '\n'))); err != nil {
		return fail(err)
	}
	if err = files.publish(ctx, output); err != nil {
		return fail(err)
	}
	return StaticExportReport{Closure: closure, ShellPolicy: selectedShellReceiptPolicy, Context: captured.View.Snapshot, Output: output, BasePath: base, Prepared: counts.Prepared, Reused: counts.Reused}, nil
}

type staticExportCounts struct{ Prepared, Reused int }

// Fixed batch work only: all native DTOs and explicit read closure already
// exist. No foreground caller uses this pool, and no worker discovers jobs.
func prepareStaticExportBatch(ctx context.Context, c *CapturedStaticRoutes, p SurfacePreparer) (map[string]PrepareResult, staticExportCounts, error) {
	if c == nil || c.Registry == nil || c.Registry.captureMissing != nil {
		return nil, staticExportCounts{}, fmt.Errorf("batch requires closed captured routes")
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	key, err := c.View.Snapshot.Key()
	if err != nil {
		return nil, staticExportCounts{}, err
	}
	workers := max(1, min(runtime.GOMAXPROCS(0), 4))
	jobs := make(chan string)
	type completed struct {
		selector string
		result   PrepareResult
		hit      bool
	}
	results := make(chan completed, workers)
	var wait sync.WaitGroup
	for range workers {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for selector := range jobs {
				if ctx.Err() != nil {
					return
				}
				spec := c.Registry.specs[selector].spec
				cache := p.Cache
				if cache == nil {
					cache = p.Store
				}
				hit := false
				if cache != nil {
					_, hit = cache.Lookup(spec.InputFingerprint, spec.Surface, spec.Renderer)
				}
				result, err := p.PrepareSurface(ctx, spec)
				if err == nil {
					if result.Completion == SurfacePending && result.Readiness != nil {
						result.Readiness = staticExportReadiness{native: result.Readiness, expected: spec}
					}
					result, err = p.EnsurePersist(ctx, key, result)
				}
				if err == nil && (!staticHTMXCompletedReceipt(result) || result.Status != 200) {
					err = ErrSurfaceNotCompleted
				}
				if err == nil && (result.descriptor.Input != spec.InputFingerprint || result.descriptor.Surface != spec.Surface || result.descriptor.Renderer != spec.Renderer) {
					err = fmt.Errorf("native readiness changed frozen export expectation")
				}
				if err != nil {
					cancel(fmt.Errorf("prepare %s: %w", selector, err))
					return
				}
				select {
				case results <- completed{selector, result, hit}:
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	wait.Add(1)
	go func() {
		defer wait.Done()
		defer close(jobs)
		for _, selector := range c.Registry.registered {
			select {
			case jobs <- selector:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() { wait.Wait(); close(results) }()
	ready := map[string]PrepareResult{}
	counts := staticExportCounts{}
	for item := range results {
		ready[item.selector] = item.result
		if item.hit {
			counts.Reused++
		} else {
			counts.Prepared++
		}
	}
	if err := context.Cause(ctx); err != nil {
		return nil, counts, err
	}
	return ready, counts, nil
}

// Native readiness remains authoritative. The normal EnsurePersist path waits
// and prepares once; this export guard only refuses a settled selection whose
// identity escaped the already captured closure, before it can be published.
type staticExportReadiness struct {
	native   SurfaceReadiness
	expected SurfaceSpec
}

func (r staticExportReadiness) AwaitSurface(ctx context.Context) (SurfaceSpec, error) {
	settled, err := r.native.AwaitSurface(ctx)
	if err != nil {
		return SurfaceSpec{}, err
	}
	if err = ctx.Err(); err != nil {
		return SurfaceSpec{}, err
	}
	canonical, err := settled.SurfaceRequest.canonical()
	if err != nil {
		return SurfaceSpec{}, fmt.Errorf("invalid native readiness selector: %w", err)
	}
	if string(canonical) != r.expected.canonicalRequest || settled.InputFingerprint != r.expected.InputFingerprint || settled.Surface != r.expected.Surface || settled.Renderer != r.expected.Renderer || settled.canonicalRequest != r.expected.canonicalRequest {
		return SurfaceSpec{}, fmt.Errorf("native readiness changed frozen export expectation")
	}
	return settled, nil
}

type staticExportFile struct {
	body   []byte
	digest fragmentcache.OutputDigest
}
type staticExportFiles map[string]staticExportFile

type staticExportArtifact struct {
	File   string                     `json:"file"`
	Digest fragmentcache.OutputDigest `json:"digest"`
}

func (files staticExportFiles) artifacts() []staticExportArtifact {
	result := make([]staticExportArtifact, 0, len(files))
	for name, file := range files {
		result = append(result, staticExportArtifact{File: name, Digest: file.digest})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].File < result[j].File })
	return result
}

// Every public native request needs a verified physical file or the accepted
// exact active-asset inert payload. Package wrappers cannot substitute for the
// original body read used by native annotation/visual consumers.
func (files staticExportFiles) verifyRequests(base string, config StaticRequestConfig) error {
	for _, entry := range config.Entries {
		if entry.AssetPayload != nil {
			if fragmentcache.DigestOutput(entry.AssetPayload.Bytes) != entry.Descriptor.Output {
				return fmt.Errorf("inert native request body mismatch: %s", entry.Key)
			}
			continue
		}
		if !strings.HasPrefix(entry.ObjectURL, base) {
			return fmt.Errorf("native request object outside prefix")
		}
		u, err := url.Parse(strings.TrimPrefix(entry.ObjectURL, base))
		if err != nil {
			return err
		}
		file, ok := files[u.Path]
		if !ok || file.digest != entry.Descriptor.Output || fragmentcache.DigestOutput(file.body) != entry.Descriptor.Output {
			return fmt.Errorf("native request lacks verified concrete body: %s", entry.Key)
		}
	}
	return nil
}

func (files staticExportFiles) addURL(base, logical string, body []byte, digest fragmentcache.OutputDigest) error {
	if !strings.HasPrefix(logical, base) {
		return fmt.Errorf("artifact outside base path: %s", logical)
	}
	u, err := url.Parse(strings.TrimPrefix(logical, base))
	if err != nil || u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("invalid artifact URL")
	}
	for _, segment := range strings.Split(u.EscapedPath(), "/") {
		value, err := url.PathUnescape(segment)
		if err != nil || strings.Contains(value, "/") {
			return fmt.Errorf("unsafe artifact segment")
		}
	}
	return files.add(u.Path, body, digest)
}
func (files staticExportFiles) add(name string, body []byte, digest fragmentcache.OutputDigest) error {
	if !fs.ValidPath(name) || strings.Contains(name, "\\") || fragmentcache.DigestOutput(body) != digest {
		return fmt.Errorf("invalid export artifact %q", name)
	}
	if old, ok := files[name]; ok {
		if old.digest != digest || !bytes.Equal(old.body, body) {
			return fmt.Errorf("export file collision: %s", name)
		}
		return nil
	}
	for other := range files {
		if strings.HasPrefix(name, other+"/") || strings.HasPrefix(other, name+"/") {
			return fmt.Errorf("export file/directory collision: %s and %s", name, other)
		}
	}
	files[name] = staticExportFile{bytes.Clone(body), digest}
	return nil
}
func (files staticExportFiles) publish(ctx context.Context, output string) error {
	parent := filepath.Dir(output)
	stage, err := os.MkdirTemp(parent, "."+filepath.Base(output)+".staging-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	names := make([]string, 0, len(files))
	for name := range files {
		if name != "manifest.json" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	names = append(names, "manifest.json")
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return err
		}
		file, ok := files[name]
		if !ok {
			return fmt.Errorf("missing completed manifest")
		}
		target := filepath.Join(stage, filepath.FromSlash(name))
		if err = os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		writer, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err != nil {
			return err
		}
		_, writeErr := writer.Write(file.body)
		// Publication files have an explicit host-readable policy, independent
		// of the invoking user's umask. The staging root remains private here.
		if writeErr == nil {
			writeErr = writer.Chmod(0644)
		}
		closeErr := writer.Close()
		if writeErr != nil {
			return writeErr
		}
		if closeErr != nil {
			return closeErr
		}
		body, err := os.ReadFile(target)
		if err != nil {
			return err
		}
		if fragmentcache.DigestOutput(body) != file.digest {
			return fmt.Errorf("export write verification failed: %s", name)
		}
	}
	// MkdirTemp deliberately starts at 0700. Publish a traversable tree while
	// preserving the caller's parent and the normal cache's private modes.
	// Change the stage root last, after all child permissions are complete.
	if err = filepath.WalkDir(stage, func(name string, entry fs.DirEntry, readErr error) error {
		if readErr != nil {
			return readErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() && name != stage {
			return os.Chmod(name, 0755)
		}
		return nil
	}); err != nil {
		return err
	}
	if err = os.Chmod(stage, 0755); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err = os.Lstat(output); !os.IsNotExist(err) {
		return fmt.Errorf("output already exists or cannot be inspected: %s", output)
	}
	return staticExportRename(stage, output)
}

func staticExportOverlap(a, b string) bool {
	inside := func(root, child string) bool {
		rel, e := filepath.Rel(root, child)
		return e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	return inside(a, b) || inside(b, a)
}

func staticExportOutput(ctx context.Context, requested string, selection SnapshotSelection) (string, error) {
	if strings.TrimSpace(requested) == "" {
		return "", fmt.Errorf("export requires --output")
	}
	abs, err := filepath.Abs(requested)
	if err != nil {
		return "", err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(abs))
	if err != nil {
		return "", fmt.Errorf("output parent must exist: %w", err)
	}
	abs = filepath.Join(parent, filepath.Base(abs))
	if abs == filepath.VolumeName(abs)+string(filepath.Separator) || path.Base(filepath.ToSlash(abs)) == "." {
		return "", fmt.Errorf("unsafe output")
	}
	if _, err = os.Lstat(abs); !os.IsNotExist(err) {
		return "", fmt.Errorf("refusing existing output %s", abs)
	}
	// git worktrees and authored repositories are never publication locations.
	if err := staticExportOutsideGit(ctx, parent); err != nil {
		return "", err
	}
	for _, root := range []string{selection.SagaRoot, selection.SourceRepository} {
		if root == "" {
			continue
		}
		resolved, err := filepath.Abs(root)
		if err != nil {
			return "", err
		}
		resolved, err = filepath.EvalSymlinks(resolved)
		if err != nil {
			return "", err
		}
		if staticExportOverlap(abs, resolved) {
			return "", fmt.Errorf("export output overlaps an authored source")
		}
	}
	return abs, ctx.Err()
}

func staticExportResolvedPath(name string) (string, error) {
	abs, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	var suffix []string
	for {
		resolved, err := filepath.EvalSymlinks(abs)
		if err == nil {
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, suffix[i])
			}
			return resolved, nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return "", err
		}
		suffix = append(suffix, filepath.Base(abs))
		abs = parent
	}
}

func staticExportOutsideGit(ctx context.Context, name string) error {
	for {
		info, err := os.Stat(name)
		if err == nil {
			if !info.IsDir() {
				return fmt.Errorf("expected directory ancestor at %s", name)
			}
			if data, err := selectedGit(ctx, name, "rev-parse", "--git-dir"); err == nil && len(bytes.TrimSpace(data)) > 0 {
				return fmt.Errorf("export and cache must be outside Git repositories")
			}
			return ctx.Err()
		}
		if !os.IsNotExist(err) {
			return err
		}
		parent := filepath.Dir(name)
		if parent == name {
			return err
		}
		name = parent
	}
}
