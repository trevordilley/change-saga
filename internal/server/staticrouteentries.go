package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

const StaticEntryAdapter = "static-entry-v3"
const StaticEntryRequestParameter = "__saga_static_request"

// The later transport must resolve this native request receipt before mounting
// an object. The entry only navigates to a fixed packager destination; it does
// not choose a representation, fetch a route, rewrite native bytes or render.
const staticEntryHandoffScript = `(function(){
  const entry = document.body.dataset;
  const current = new URL(location.href);
  const inherited = current.searchParams.get('__saga_static_request');
  const request = inherited === null ? entry.sagaStaticEntry + current.search + current.hash : inherited;
  const target = new URL(entry.sagaStaticObject, location.href);
  target.searchParams.set('__saga_static_request', request);
  if (!target.hash) target.hash = current.hash;
  location.replace(target.href);
})();`

type StaticEntryHandoff struct {
	Parameter         string `json:"parameter"`
	LogicalPath       string `json:"logical_path"`
	RequiresTransport bool   `json:"requires_transport"`
}

// StaticEntry carries explicit adapter/prefix inputs and output identity. Its
// bytes are packaging projections, never normal prefix-neutral native objects.
type StaticEntry struct {
	Handoff    *StaticEntryHandoff        `json:"handoff,omitempty"`
	Redirect   *StaticRecordRedirect      `json:"redirect,omitempty"`
	File       string                     `json:"file"`
	LogicalURL string                     `json:"logical_url"`
	Target     string                     `json:"target"`
	Prefix     string                     `json:"prefix"`
	Adapter    string                     `json:"adapter"`
	Input      fragmentcache.OutputDigest `json:"input"`
	Output     fragmentcache.OutputDigest `json:"output"`
	Body       []byte                     `json:"-"`
}

// StaticRedirectResponse is a finite request-header variant; redirects are
// transport metadata, never successful page descriptors at the alias path.
type StaticRedirectResponse struct {
	Representation Representation `json:"representation"`
	HXBoosted      bool           `json:"hx_boosted,omitempty"`
	Status         int            `json:"status"`
	Location       string         `json:"location,omitempty"`
	HXRedirect     string         `json:"hx_redirect,omitempty"`
}
type StaticRecordRedirect struct {
	Responses  []StaticRedirectResponse `json:"responses"`
	Path       string                   `json:"path"`
	Target     string                   `json:"target"`
	Status     int                      `json:"status"`
	HXStatus   int                      `json:"hx_status,omitempty"`
	HXRedirect bool                     `json:"hx_redirect,omitempty"`
}

func staticNativeRedirect(path, target string, chapter bool) StaticRecordRedirect {
	r := StaticRecordRedirect{Path: path, Target: target, Status: 302}
	r.Responses = []StaticRedirectResponse{{Representation: RepresentationFull, Status: 302, Location: target}}
	if chapter {
		r.HXStatus, r.HXRedirect = 204, true
		r.Responses = append(r.Responses, StaticRedirectResponse{Representation: RepresentationHX, Status: 204, HXRedirect: target}, StaticRedirectResponse{Representation: RepresentationHX, HXBoosted: true, Status: 204, HXRedirect: target})
	} else {
		// followRecordLink is wrapped by notAPage. HX-Request alone follows
		// the ordinary 302; HX-Boosted opens the alias in the browser first.
		r.Responses = append(r.Responses, StaticRedirectResponse{Representation: RepresentationHX, Status: 302, Location: target}, StaticRedirectResponse{Representation: RepresentationHX, HXBoosted: true, Status: 204, HXRedirect: path})
	}
	return r
}
func (r StaticRecordRedirect) Validate() error {
	chapter := strings.HasPrefix(r.Path, "/chapters/")
	if !chapter && !strings.HasPrefix(r.Path, recordLinkPrefix) {
		return fmt.Errorf("redirect is not a native record/chapter alias")
	}
	if _, err := staticEntryFile(r.Path); err != nil {
		return err
	}
	target, err := url.Parse(r.Target)
	if err != nil || target.IsAbs() || target.Host != "" || !strings.HasPrefix(target.Path, "/") || strings.HasPrefix(target.Path, "//") || strings.ContainsAny(r.Target, "\r\n\x00") {
		return fmt.Errorf("invalid native redirect destination")
	}
	expected := staticNativeRedirect(r.Path, r.Target, chapter)
	if !reflect.DeepEqual(expected, r) {
		return fmt.Errorf("native alias lost redirect representation contract")
	}
	return nil
}

func staticPrefix(prefix string) (string, error) {
	if prefix == "" || prefix == "/" {
		return "", nil
	}
	u, e := url.Parse(prefix)
	if e != nil || !strings.HasPrefix(prefix, "/") || strings.HasPrefix(prefix, "//") || u.RawQuery != "" || u.Fragment != "" || u.Path != prefix || path.Clean(prefix) != strings.TrimSuffix(prefix, "/") || strings.ContainsAny(prefix, "\\\x00") {
		return "", fmt.Errorf("static prefix must be a canonical absolute path")
	}
	return strings.TrimSuffix(prefix, "/"), nil
}
func staticEntryFile(logical string) (string, error) {
	u, e := url.Parse(logical)
	if e != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("entry requires logical path")
	}
	if _, e = (StaticRequest{Path: logical, Representation: RepresentationFull}).Key(); e != nil {
		return "", e
	}
	// Filenames use decoded native segments. Percent-encoded slash cannot become
	// a directory separator under a different selector on disk.
	for _, s := range strings.Split(u.EscapedPath(), "/") {
		d, _ := url.PathUnescape(s)
		if strings.Contains(d, "/") {
			return "", fmt.Errorf("encoded slash has no human entry path")
		}
	}
	return path.Join(strings.TrimPrefix(u.Path, "/"), "index.html"), nil
}

var staticEntryTemplate = template.Must(template.New("entry").Parse(`<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>Open Saga</title></head><body data-saga-static-entry="{{.LogicalURL}}" data-saga-static-prefix="{{.Prefix}}" data-saga-static-object="{{.Target}}"><a href="{{.Fallback}}">Open Saga</a><script>` + staticEntryHandoffScript + `</script></body></html>`))

// StaticEntries emits explicit index.html entry stubs and record redirects.
// objectURL is the later packager's actual full-page object placement. It must
// be under this prefix. Transport/bootstrap remains a separately visible Task.
func StaticEntries(manifest StaticManifest, prefix string, redirects []StaticRecordRedirect, objectURL func(fragmentcache.Descriptor) (string, error)) ([]StaticEntry, error) {
	if err := manifest.Validate(); err != nil {
		return nil, err
	}
	prefix, e := staticPrefix(prefix)
	if e != nil {
		return nil, e
	}
	if objectURL == nil {
		return nil, fmt.Errorf("entry stubs require concrete object placements")
	}
	if redirects == nil {
		redirects = manifest.RecordRedirects
	}
	objects := map[string]fragmentcache.Descriptor{}
	for _, o := range manifest.Objects {
		objects[o.Selector] = o.Descriptor
	}
	pages := map[string]StaticManifestRoute{}
	for _, route := range manifest.Routes {
		if route.Request.Representation != RepresentationFull {
			continue
		}
		old, exists := pages[route.Request.Path]
		// One concrete entry per native path. Preserve the finite query variants in
		// the manifest for the later request/bootstrap adapter.
		key, _ := route.Request.Key()
		oldKey, _ := old.Request.Key()
		if !exists || len(route.Request.Query) < len(old.Request.Query) || len(route.Request.Query) == len(old.Request.Query) && key < oldKey {
			pages[route.Request.Path] = route
		}
	}
	var entries []StaticEntry
	appendEntry := func(logical, target string, redirect *StaticRecordRedirect) error {
		file, e := staticEntryFile(logical)
		if e != nil {
			return e
		}
		u, e := url.Parse(target)
		if e != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(u.Path, prefix+"/") || strings.Contains(u.Path, "/../") {
			return fmt.Errorf("entry target is outside configured prefix: %q", target)
		}
		entry := StaticEntry{Handoff: &StaticEntryHandoff{Parameter: StaticEntryRequestParameter, LogicalPath: logical, RequiresTransport: true}, Redirect: redirect, File: file, LogicalURL: logical, Target: target, Prefix: prefix, Adapter: StaticEntryAdapter}
		inputs, e := json.Marshal(struct {
			Adapter, Prefix, LogicalURL, Target string
			Redirect                            *StaticRecordRedirect
			Handoff                             *StaticEntryHandoff
		}{entry.Adapter, prefix, logical, target, redirect, entry.Handoff})
		if e != nil {
			return e
		}
		entry.Input = fragmentcache.DigestOutput(inputs)
		var body bytes.Buffer
		fallback, e := url.Parse(target)
		if e != nil {
			return e
		}
		query := fallback.Query()
		query.Set(StaticEntryRequestParameter, logical)
		fallback.RawQuery = query.Encode()
		if e = staticEntryTemplate.Execute(&body, struct {
			StaticEntry
			Fallback string
		}{entry, fallback.String()}); e != nil {
			return e
		}
		entry.Body = body.Bytes()
		entry.Output = fragmentcache.DigestOutput(entry.Body)
		entries = append(entries, entry)
		return nil
	}
	paths := make([]string, 0, len(pages))
	for p := range pages {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		route := pages[p]
		descriptor, ok := objects[route.Selector]
		if !ok {
			return nil, fmt.Errorf("entry lacks prepared full page %s", p)
		}
		target, e := objectURL(descriptor)
		if e != nil {
			return nil, e
		}
		if e = appendEntry(p, target, nil); e != nil {
			return nil, e
		}
	}
	for _, redirect := range redirects {
		if e := redirect.Validate(); e != nil {
			return nil, e
		}
		target, e := url.Parse(redirect.Target)
		if e != nil || target.IsAbs() || target.Host != "" {
			return nil, fmt.Errorf("invalid native record redirect")
		}
		if _, ok := pages[target.EscapedPath()]; !ok {
			return nil, fmt.Errorf("record redirect lacks human target %s", redirect.Target)
		}
		target.Path = prefix + strings.TrimSuffix(target.Path, "/") + "/index.html"
		target.RawPath = ""
		if e = appendEntry(redirect.Path, target.String(), &redirect); e != nil {
			return nil, e
		}
	}
	entries = append(entries, StaticEntry{File: ".nojekyll", Adapter: StaticEntryAdapter, Prefix: prefix, Input: fragmentcache.DigestOutput([]byte(StaticEntryAdapter + "\x00" + prefix)), Output: fragmentcache.DigestOutput(nil), Body: []byte{}})
	sort.Slice(entries, func(i, j int) bool { return entries[i].File < entries[j].File })
	for i := 1; i < len(entries); i++ {
		if entries[i-1].File == entries[i].File {
			return nil, fmt.Errorf("static entry collision %s", entries[i].File)
		}
	}
	return entries, nil
}

// WriteStaticEntries writes only derived stubs below the supplied output root.
// Reject symlink ancestors rather than escaping the caller's output directory.
func WriteStaticEntries(root string, entries []StaticEntry) error {
	if e := os.MkdirAll(root, 0755); e != nil {
		return e
	}
	info, e := os.Lstat(root)
	if e != nil {
		return e
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("unsafe static output directory")
	}
	for _, entry := range entries {
		if !fs.ValidPath(entry.File) || fragmentcache.DigestOutput(entry.Body) != entry.Output {
			return fmt.Errorf("invalid static entry %s", entry.File)
		}
		parts := strings.Split(entry.File, "/")
		current := root
		for _, part := range parts[:len(parts)-1] {
			current = filepath.Join(current, part)
			if e := os.Mkdir(current, 0755); e != nil && !os.IsExist(e) {
				return e
			}
			info, e := os.Lstat(current)
			if e != nil {
				return e
			}
			if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("unsafe static entry directory")
			}
		}
		target := filepath.Join(root, filepath.FromSlash(entry.File))
		if info, e := os.Lstat(target); e == nil && (!info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0) {
			return fmt.Errorf("unsafe static entry target")
		}
		if e := os.WriteFile(target, entry.Body, 0644); e != nil {
			return e
		}
	}
	return nil
}
