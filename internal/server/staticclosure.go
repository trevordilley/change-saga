package server

// This verifier consumes the published native receipts and actual emitted bytes.
// Parsing can discover a missing read, but can never assign it an owner, create
// a descriptor, or invoke a renderer. Producer declarations remain authority.
import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

type staticClosureProjection struct {
	Path       string                   `json:"path"`
	Descriptor fragmentcache.Descriptor `json:"descriptor"`
}
type staticExportPublication struct {
	Closure               StaticClosureReport        `json:"closure"`
	NativeLimits          []StaticClosureNativeLimit `json:"native_limits"`
	Complete              bool                       `json:"complete"`
	Native                StaticManifest             `json:"native"`
	BasePath              string                     `json:"base_path"`
	ShellPolicy           string                     `json:"shell_policy"`
	Artifacts             []staticExportArtifact     `json:"artifacts"`
	Requests              StaticRequestConfig        `json:"requests"`
	HTMX                  StaticHTMXConfig           `json:"htmx"`
	Navigation            StaticNavigationConfig     `json:"navigation"`
	PackageResources      []StaticPackageResource    `json:"package_resources"`
	Projections           []staticClosureProjection  `json:"projections"`
	Capabilities          []StaticRouteAudit         `json:"capabilities"`
	RequestInitializer    string                     `json:"request_initializer"`
	HTMXInitializer       string                     `json:"htmx_initializer"`
	NavigationInitializer string                     `json:"navigation_initializer"`
}

// StaticClosureIssue names the exact referring surface and missing/invalid
// coordinate. Native prose is never scanned for generic error/loading words.
type StaticClosureIssue struct {
	Code      string `json:"code"`
	Source    string `json:"source"`
	Reference string `json:"reference"`
	Detail    string `json:"detail"`
}
type StaticClosureReport struct {
	Complete      bool                       `json:"complete"`
	Artifacts     int                        `json:"artifacts"`
	NativeReads   int                        `json:"native_reads"`
	ParsedReads   int                        `json:"parsed_reads"`
	ExternalLinks []string                   `json:"external_links"`
	NativeLimits  []StaticClosureNativeLimit `json:"native_limits"`
	Issues        []StaticClosureIssue       `json:"issues"`
}
type StaticClosureError struct{ Report StaticClosureReport }

func (e *StaticClosureError) Error() string {
	if len(e.Report.Issues) == 0 {
		return "incomplete static closure"
	}
	i := e.Report.Issues[0]
	return fmt.Sprintf("incomplete static closure: %s: %s -> %s: %s", i.Code, i.Source, i.Reference, i.Detail)
}

// VerifyStaticExport verifies a standalone publication without a Saga/source
// checkout or cache. It never fetches external links. Publication metadata is a
// consistency receipt, not an authenticity signature against a hostile writer.
func VerifyStaticExport(ctx context.Context, output string) (StaticClosureReport, error) {
	read := func(name string) ([]byte, error) {
		if !fs.ValidPath(name) || strings.Contains(name, "\\") {
			return nil, fmt.Errorf("unsafe artifact path")
		}
		// A replaced file or parent symlink must not borrow bytes outside the bundle.
		current := output
		for _, part := range strings.Split(name, "/") {
			current = filepath.Join(current, part)
			info, err := os.Lstat(current)
			if err != nil {
				return nil, err
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return nil, fmt.Errorf("artifact traverses symlink")
			}
		}
		return os.ReadFile(current)
	}
	body, err := read("manifest.json")
	if err != nil {
		return StaticClosureReport{}, err
	}
	var publication staticExportPublication
	if err = json.Unmarshal(body, &publication); err != nil {
		return StaticClosureReport{}, err
	}
	report, err := verifyStaticClosure(ctx, publication, read)
	if err == nil && !reflect.DeepEqual(report, publication.Closure) {
		report.Complete = false
		report.Issues = append(report.Issues, StaticClosureIssue{Code: "closure-report", Source: "manifest.json", Reference: "closure", Detail: "published closure disclosure differs from verified standalone report"})
		return report, &StaticClosureError{report}
	}
	return report, err
}

func verifyStaticClosureNative(ctx context.Context, c *CapturedStaticRoutes, m StaticManifest, ready map[string]PrepareResult) error {
	objects := map[string]StaticManifestObject{}
	for _, o := range m.Objects {
		objects[o.Selector] = o
	}
	for _, selector := range c.Registry.registered {
		if err := ctx.Err(); err != nil {
			return err
		}
		registration := c.Registry.specs[selector]
		r, ok := ready[selector]
		o, owned := objects[selector]
		if !ok || !owned || !staticHTMXCompletedReceipt(r) || r.Status != 200 || !reflect.DeepEqual(*r.descriptor, o.Descriptor) || o.ExpectedInput != registration.spec.InputFingerprint {
			return fmt.Errorf("incomplete native completed receipt: %s", selector)
		}
		var dependencies []string
		for _, d := range r.Dependencies {
			key, err := d.canonical()
			if err != nil {
				return err
			}
			dependencies = append(dependencies, string(key))
		}
		sort.Strings(dependencies)
		dependencies = compactStaticStrings(dependencies)
		if !reflect.DeepEqual(append([]string{}, dependencies...), append([]string{}, o.Dependencies...)) {
			return fmt.Errorf("native declared/discovered closure differs: %s", selector)
		}
	}
	return nil
}

func verifyStaticClosure(ctx context.Context, p staticExportPublication, read func(string) ([]byte, error)) (StaticClosureReport, error) {
	v := &staticClosureVerifier{ctx: ctx, p: p, read: read, files: map[string][]byte{}, entries: map[string]StaticRequestEntry{}, external: map[string]bool{}, report: StaticClosureReport{ExternalLinks: []string{}, Issues: []StaticClosureIssue{}}}
	v.verify()
	if err := ctx.Err(); err != nil {
		return v.report, err
	}
	sort.Slice(v.report.Issues, func(i, j int) bool {
		a, b := v.report.Issues[i], v.report.Issues[j]
		return a.Source+"\x00"+a.Reference+"\x00"+a.Code+"\x00"+a.Detail < b.Source+"\x00"+b.Reference+"\x00"+b.Code+"\x00"+b.Detail
	})
	for link := range v.external {
		v.report.ExternalLinks = append(v.report.ExternalLinks, link)
	}
	sort.Strings(v.report.ExternalLinks)
	v.report.Complete = len(v.report.Issues) == 0
	if !v.report.Complete {
		return v.report, &StaticClosureError{v.report}
	}
	return v.report, nil
}

type staticClosureVerifier struct {
	ctx          context.Context
	p            staticExportPublication
	read         func(string) ([]byte, error)
	files        map[string][]byte
	entries      map[string]StaticRequestEntry
	external     map[string]bool
	report       StaticClosureReport
	inlineStyles map[string]*StaticNavigationStyle
}

func (v *staticClosureVerifier) issue(code, source, ref, detail string) {
	v.report.Issues = append(v.report.Issues, StaticClosureIssue{code, source, ref, detail})
}
func (v *staticClosureVerifier) verify() {
	p := v.p
	if !p.Complete || !staticDocumentBasePath(p.BasePath) || p.ShellPolicy != selectedShellReceiptPolicy {
		v.issue("publication", "manifest.json", "", "missing completed publication policy")
		return
	}
	if err := p.Native.Validate(); err != nil {
		v.issue("native-manifest", "manifest.json", "", err.Error())
		return
	}
	if !reflect.DeepEqual(p.Capabilities, StaticNativeRouteAudit()) || !reflect.DeepEqual(p.Native.Unavailable, StaticUnavailableRoutes()) {
		v.issue("capabilities", "manifest.json", "", "route-family capability inventory differs from audited native GET contracts")
	}
	for _, a := range p.Artifacts {
		if v.ctx.Err() != nil {
			return
		}
		if !fs.ValidPath(a.File) || a.File == "manifest.json" || strings.Contains(a.File, "\\") {
			v.issue("artifact-path", "manifest.json", a.File, "invalid physical artifact coordinate")
			continue
		}
		if _, ok := v.files[a.File]; ok {
			v.issue("duplicate-artifact", "manifest.json", a.File, "duplicate file")
			continue
		}
		body, err := v.read(a.File)
		if err != nil {
			v.issue("missing-artifact", "manifest.json", a.File, err.Error())
			continue
		}
		if fragmentcache.DigestOutput(body) != a.Digest {
			v.issue("artifact-digest", "manifest.json", a.File, "physical bytes differ from manifest digest")
			continue
		}
		v.files[a.File] = body
		v.report.Artifacts++
	}
	if p.Requests.Adapter != StaticRequestAdapter || p.Requests.BasePath != p.BasePath || p.HTMX.Adapter != StaticHTMXAdapter || !reflect.DeepEqual(p.HTMX.Requests, p.Requests) || p.Navigation.Adapter != StaticNavigationAdapter || p.Navigation.BasePath != p.BasePath {
		v.issue("runtime-config", "manifest.json", "", "transport configuration differs from portable native request table")
	}
	for _, binding := range []struct {
		path, format string
		config       any
	}{{p.RequestInitializer, staticRequestInitializer, p.Requests}, {p.HTMXInitializer, staticHTMXInitializer, p.HTMX}, {p.NavigationInitializer, staticNavigationInitializer, p.Navigation}} {
		data, err := json.Marshal(binding.config)
		body, ok := v.fileURL(binding.path)
		if err != nil || !ok || !bytes.Equal(body, []byte(fmt.Sprintf(binding.format, data))) {
			v.issue("initializer-binding", "manifest.json", binding.path, "actual initializer differs from manifest runtime configuration")
		}
	}
	projections := map[string]bool{}
	for _, r := range p.Projections {
		if projections[r.Path] {
			v.issue("projection", "manifest.json", r.Path, "duplicate projection receipt")
		}
		projections[r.Path] = true
		body, ok := v.fileURL(r.Path)
		if err := r.Descriptor.Validate(); err != nil {
			v.issue("projection-descriptor", "manifest.json", r.Path, err.Error())
			continue
		}
		if !ok || fragmentcache.DigestOutput(body) != r.Descriptor.Output || (r.Descriptor.Status != 0 && r.Descriptor.Status != 200) {
			v.issue("projection-receipt", "manifest.json", r.Path, "projection must bind completed200 bytes and descriptor")
		}
	}
	objects := map[string]StaticManifestObject{}
	for _, o := range p.Native.Objects {
		objects[o.Selector] = o
		if o.Descriptor.Status != 0 && o.Descriptor.Status != 200 {
			v.issue("native-status", o.Selector, "", "required object is not final completed200")
		}
	}
	routes := map[string]StaticManifestRoute{}
	for _, r := range p.Native.Routes {
		key, _ := r.Request.Key()
		routes[key] = r
	}
	for _, e := range p.Requests.Entries {
		key, err := e.Request.Key()
		o, ok := objects[e.Selector]
		r, bound := routes[key]
		if err != nil || key != e.Key || !ok || !bound || r.Selector != e.Selector || !reflect.DeepEqual(r.Response, e.Response) || !reflect.DeepEqual(o.Descriptor, e.Descriptor) || e.ExpectedInput != o.ExpectedInput {
			v.issue("request-binding", e.Key, e.Selector, "request/response/descriptor differs from native authority")
			continue
		}
		if _, dup := v.entries[key]; dup {
			v.issue("duplicate-request", e.Key, e.ObjectURL, "duplicate request key")
		}
		v.entries[key] = e
		v.report.NativeReads++
		if e.Response.Status != 200 {
			v.issue("native-status", e.Key, e.ObjectURL, "required read is not completed200")
		}
		var body []byte
		if e.AssetPayload != nil {
			body = e.AssetPayload.Bytes
		} else {
			var found bool
			body, found = v.fileURL(e.ObjectURL)
			if !found {
				v.issue("request-object", e.Key, e.ObjectURL, "missing portable concrete native body")
				continue
			}
		}
		if fragmentcache.DigestOutput(body) != e.Descriptor.Output {
			v.issue("request-digest", e.Key, e.ObjectURL, "native body does not match exact descriptor output")
		}
		if !strings.HasPrefix(e.ObjectURL, p.BasePath) || !staticDocumentPath(e.ObjectURL) {
			v.issue("runtime-coordinate", e.Key, e.ObjectURL, "object lookup must use portable bundle coordinate")
		}
	}

	expectedNames := map[string][]string{}
	for _, route := range p.Native.Routes {
		expectedNames[route.Request.Path] = append([]string{}, staticQueryNames(route.Request.Path)...)
	}
	for _, absence := range p.Native.NativeAbsences {
		expectedNames[absence.Request.Path] = append([]string{}, staticQueryNames(absence.Request.Path)...)
	}
	if p.Native.AnchorIndex != nil {
		expectedNames["/api/locate"] = append([]string{}, staticQueryNames("/api/locate")...)
	}
	if !reflect.DeepEqual(expectedNames, p.Requests.QueryNames) {
		v.issue("query-contract", "manifest.json", "query_names", "runtime first-value/default query contracts differ from native route authority")
	}
	shellKeys := map[string]bool{}
	shellVersions := map[string]string{}
	for _, shell := range p.HTMX.Shells {
		entry, ok := v.entries[shell.Key]
		if !ok || shellKeys[shell.Key] || entry.Request.Representation != RepresentationHXKeptShell && entry.Request.Representation != RepresentationHXReplacementShell || shell.Input != entry.ExpectedInput || shell.Output != entry.Descriptor.Output || shell.Version == "" {
			v.issue("shell-receipt", "manifest.json", shell.Key, "missing/duplicate or mismatched exact native shell descriptor/version")
			continue
		}
		shellKeys[shell.Key] = true
		variant := entry.Request
		variant.Representation = RepresentationHX
		key, _ := variant.Key()
		if previous, ok := shellVersions[key]; ok && previous != shell.Version {
			v.issue("shell-version", "manifest.json", shell.Key, "kept/replacement shell versions disagree")
		}
		shellVersions[key] = shell.Version
	}
	for key, entry := range v.entries {
		if (entry.Request.Representation == RepresentationHXKeptShell || entry.Request.Representation == RepresentationHXReplacementShell) && !shellKeys[key] {
			v.issue("shell-receipt", "manifest.json", key, "required native HX representation lacks captured shell receipt")
		}
	}
	for _, route := range p.Native.Routes {
		if route.Request.Representation == RepresentationFull {
			v.verifyEntry(route.Request.Path)
			selection, err := parseStaticSelector(route.Selector)
			if err == nil {
				if args, ok := selection.CanonicalArgs.(PageShellArgs); ok {
					for _, expected := range PageShellRepresentations(args.Page, args.Capability) {
						logical, err := NativeStaticRequest(expected)
						if err != nil {
							v.issue("page-representation", route.Selector, "", err.Error())
							continue
						}
						key, _ := logical.Key()
						if _, ok := v.entries[key]; !ok {
							v.issue("page-representation", route.Selector, key, "advertised native page/drawer/HX representation is missing")
						}
					}
				}
			}
		}
	}
	for _, redirect := range p.Native.RecordRedirects {
		v.verifyEntry(redirect.Path)
	}
	digests := map[fragmentcache.OutputDigest]bool{}
	for _, object := range p.Native.Objects {
		digests[object.Descriptor.Output] = true
	}
	for _, projection := range p.Projections {
		digests[projection.Descriptor.Output] = true
	}
	for _, object := range p.Native.Objects {
		for _, dependency := range object.Descriptor.Dependencies {
			if !digests[dependency] {
				v.issue("descriptor-dependency", object.Selector, string(dependency), "descriptor refers to an unaccounted output digest")
			}
		}
	}
	for key := range routes {
		if _, ok := v.entries[key]; !ok {
			v.issue("missing-request", "manifest.json", key, "required native route absent from actual request table")
		}
	}
	if !reflect.DeepEqual(append([]StaticNativeAbsence{}, p.Requests.NativeAbsences...), append([]StaticNativeAbsence{}, p.Native.NativeAbsences...)) || !reflect.DeepEqual(append([]StaticRecordRedirect{}, p.Requests.RecordRedirects...), append([]StaticRecordRedirect{}, p.Native.RecordRedirects...)) || !reflect.DeepEqual(p.Requests.AnchorIndex, p.Native.AnchorIndex) {
		v.issue("native-adaptation", "manifest.json", "", "absence/record/anchor authority differs in runtime")
	}
	for _, r := range p.Navigation.Resources {
		v.requireFile("navigation resources", r.Path)
		if body, ok := v.fileURL(r.Path); ok && fragmentcache.DigestOutput(body) != r.Output {
			v.issue("package-output", "navigation resources", r.Path, "packaged artifact differs from delivery digest")
		}
		if r.ActiveOpenPath != "" {
			v.requireFile("navigation resources", r.ActiveOpenPath)
		}
		found := false
		for _, o := range p.Native.Objects {
			if o.ExpectedInput == r.NativeInput && o.Asset != nil && o.Asset.ResourceURL == r.ResourceURL {
				found = true
				break
			}
		}
		if !found {
			v.issue("package-binding", "navigation resources", r.ResourceURL, "packaged selection lacks exact native asset receipt")
		}
	}
	v.requireFile("navigation launcher", p.Navigation.Launcher)
	v.verifyPackageFonts()
	for _, link := range p.Native.ExternalLinks {
		data, _ := json.Marshal(link)
		v.collectExternalJSON(data)
	}
	v.verifyNativeLimits()
	// Every public read is visited, including disconnected lazy/hidden panels.
	keys := make([]string, 0, len(v.entries))
	for key := range v.entries {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if v.ctx.Err() != nil {
			return
		}
		e := v.entries[key]
		var body []byte
		if e.AssetPayload != nil {
			body = e.AssetPayload.Bytes
		} else {
			body, _ = v.fileURL(e.ObjectURL)
		}
		if strings.HasPrefix(e.Response.MediaType, "text/html") {
			v.parseHTML(key, e.Request.Path, body, true)
		}
		v.verifyContinuation(e, body)
	}
	v.verifyInlineFonts()
	// Packaging HTML is a physical file read; native URLs are allowed only in
	// native objects. This catches missing scripts/wrappers/entry navigation.
	names := make([]string, 0, len(v.files))
	for name := range v.files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if strings.HasSuffix(name, ".html") {
			v.parseHTML(name, p.BasePath+name, v.files[name], false)
		}
	}
}
func (v *staticClosureVerifier) fileURL(raw string) ([]byte, bool) {
	name, ok := staticClosureFile(v.p.BasePath, raw)
	if !ok {
		return nil, false
	}
	body, found := v.files[name]
	return body, found
}
func (v *staticClosureVerifier) requireFile(source, raw string) {
	if _, ok := v.fileURL(raw); !ok {
		v.issue("local-reference", source, raw, "missing portable physical artifact")
	}
}
