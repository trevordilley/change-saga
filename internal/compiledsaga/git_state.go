package compiledsaga

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// sourceState fingerprints Git inputs that can change a comparison even when
// its commit IDs do not: effective configuration, replacements, shallow/graft
// boundaries and all checkout/global attribute files, by content rather than mtime.
func sourceState(ctx context.Context, repo string) (string, error) {
	h := sha256.New()
	for _, args := range [][]string{{"--version"}, {"config", "--null", "--list", "--includes"}, {"for-each-ref", "--format=%(refname) %(objectname)", "refs/replace"}} {
		b, err := git(ctx, repo, args...)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(h, "%d:", len(b))
		h.Write(b)
	}
	paths := map[string]bool{}
	for _, name := range []string{"shallow", "info/grafts", "info/attributes"} {
		b, err := git(ctx, repo, "rev-parse", "--git-path", name)
		if err != nil {
			return "", err
		}
		p := strings.TrimSpace(string(b))
		if !filepath.IsAbs(p) {
			p = filepath.Join(repo, p)
		}
		paths[p] = true
	}
	for _, args := range [][]string{{"ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", "*.gitattributes"}, {"ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--", "*.gitattributes"}} {
		b, err := git(ctx, repo, args...)
		if err != nil {
			return "", err
		}
		for _, p := range strings.Split(string(b), "\x00") {
			if p != "" {
				paths[filepath.Join(repo, filepath.FromSlash(p))] = true
			}
		}
	}
	if b, err := git(ctx, repo, "config", "--path", "--get", "core.attributesFile"); err == nil {
		p := strings.TrimSpace(string(b))
		if !filepath.IsAbs(p) {
			p = filepath.Join(repo, p)
		}
		paths[p] = true
	}
	if home, err := os.UserHomeDir(); err == nil {
		paths[filepath.Join(home, ".config", "git", "attributes")] = true
	}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		paths[filepath.Join(xdg, "git", "attributes")] = true
	}
	// Git's conventional system attribute path; GIT_ATTR_NOSYSTEM changes its use.
	paths["/etc/gitattributes"] = true
	for _, variable := range []string{"GIT_ATTR_SYSTEM", "GIT_ATTR_GLOBAL"} {
		if b, err := git(ctx, repo, "var", variable); err == nil {
			p := strings.TrimSpace(string(b))
			if p != "" {
				paths[p] = true
			}
		}
	}
	fmt.Fprintf(h, "GIT_ATTR_NOSYSTEM=%s;GIT_ATTR_SOURCE=%s;", os.Getenv("GIT_ATTR_NOSYSTEM"), os.Getenv("GIT_ATTR_SOURCE"))
	ordered := make([]string, 0, len(paths))
	for p := range paths {
		ordered = append(ordered, p)
	}
	sort.Strings(ordered)
	for _, p := range ordered {
		b, err := os.ReadFile(p)
		if err != nil && !os.IsNotExist(err) {
			return "", err
		}
		fmt.Fprintf(h, "%d:%s:%t:%d:", len(p), p, err == nil, len(b))
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
