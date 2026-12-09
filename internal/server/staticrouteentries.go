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
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

const StaticEntryAdapter = "static-entry-v1"

// StaticEntry carries explicit adapter/prefix inputs and output identity. Its
// bytes are packaging projections, never normal prefix-neutral native objects.
type StaticEntry struct {
	File       string                     `json:"file"`
	LogicalURL string                     `json:"logical_url"`
	Target     string                     `json:"target"`
	Prefix     string                     `json:"prefix"`
	Adapter    string                     `json:"adapter"`
	Input      fragmentcache.OutputDigest `json:"input"`
	Output     fragmentcache.OutputDigest `json:"output"`
	Body       []byte                     `json:"-"`
}
type StaticRecordRedirect struct {
	Path       string `json:"path"`
	Target     string `json:"target"`
	Status     int    `json:"status"`
	HXStatus   int    `json:"hx_status,omitempty"`
	HXRedirect bool   `json:"hx_redirect,omitempty"`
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

var staticEntryTemplate = template.Must(template.New("entry").Parse(`<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width"><meta http-equiv="refresh" content="0;url={{.Target}}"><title>Open Saga</title></head><body data-saga-static-entry="{{.LogicalURL}}" data-saga-static-prefix="{{.Prefix}}"><a href="{{.Target}}">Open Saga</a></body></html>`))

// StaticEntries emits explicit index.html entry stubs and record redirects.
// objectURL is the later packager's actual full-page object placement. It must
// be under this prefix. Transport/bootstrap remains a separately visible Task.
func StaticEntries(manifest StaticManifest, prefix string, redirects []StaticRecordRedirect, objectURL func(fragmentcache.Descriptor) (string, error)) ([]StaticEntry, error) {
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
	appendEntry := func(logical, target string) error {
		file, e := staticEntryFile(logical)
		if e != nil {
			return e
		}
		u, e := url.Parse(target)
		if e != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(u.Path, prefix+"/") || strings.Contains(u.Path, "/../") {
			return fmt.Errorf("entry target is outside configured prefix: %q", target)
		}
		entry := StaticEntry{File: file, LogicalURL: logical, Target: target, Prefix: prefix, Adapter: StaticEntryAdapter}
		inputs, e := json.Marshal(struct{ Adapter, Prefix, LogicalURL, Target string }{entry.Adapter, prefix, logical, target})
		if e != nil {
			return e
		}
		entry.Input = fragmentcache.DigestOutput(inputs)
		var body bytes.Buffer
		if e = staticEntryTemplate.Execute(&body, entry); e != nil {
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
		if e = appendEntry(p, target); e != nil {
			return nil, e
		}
	}
	for _, redirect := range redirects {
		target, e := url.Parse(redirect.Target)
		if e != nil || target.IsAbs() || target.Host != "" {
			return nil, fmt.Errorf("invalid native record redirect")
		}
		if _, ok := pages[target.EscapedPath()]; !ok {
			return nil, fmt.Errorf("record redirect lacks human target %s", redirect.Target)
		}
		target.Path = prefix + strings.TrimSuffix(target.Path, "/") + "/index.html"
		target.RawPath = ""
		if e = appendEntry(redirect.Path, target.String()); e != nil {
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
