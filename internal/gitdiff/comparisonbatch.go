package gitdiff

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/gitexec"
)

type ComparisonPair struct{ From, To string }

// ComparisonIdentities evaluates a set of pinned ranges under one fresh native
// settings/attribute observation. It produces the SAME identities as independent
// ComparisonIdentity calls, without repeating common settings or check-attr for
// every overlapping path set. Nothing is memoized across calls. Oversized or
// unsupported batches use the original native operation.
func ComparisonIdentities(ctx context.Context, repo string, pairs []ComparisonPair) ([]string, error) {
	if len(pairs) == 0 {
		return []string{}, ctx.Err()
	}
	for _, pair := range pairs {
		if !gitexec.IsObjectName(pair.From) || !gitexec.IsObjectName(pair.To) {
			return nil, fmt.Errorf("comparison identity requires full commit OIDs")
		}
	}
	legacy := func() ([]string, error) {
		result := make([]string, len(pairs))
		for i, pair := range pairs {
			var err error
			result[i], err = ComparisonIdentity(ctx, repo, pair.From, pair.To)
			if err != nil {
				return nil, err
			}
		}
		return result, nil
	}
	if len(pairs) > 10000 {
		return legacy()
	}
	before, ok := gitexec.FreshComparisonDigest(ctx, repo)
	if !ok {
		return nil, fmt.Errorf("cannot capture native comparison configuration in %s", repo)
	}
	commits := map[string]bool{}
	for _, pair := range pairs {
		commits[pair.From] = true
		commits[pair.To] = true
	}
	available := func() error {
		for commit := range commits {
			if err := ctx.Err(); err != nil {
				return err
			}
			kind, answered := gitexec.ObjectType(ctx, repo, commit)
			if !answered {
				output, err := gitexec.Output(ctx, "-C", repo, "cat-file", "-t", commit)
				if err != nil {
					return err
				}
				kind = strings.TrimSpace(string(output))
			}
			if kind != "commit" {
				return fmt.Errorf("comparison requires available native commits")
			}
		}
		return nil
	}
	if err := available(); err != nil {
		return nil, err
	}
	run := func(args ...string) ([]byte, error) {
		return gitexec.CommandContext(ctx, append([]string{"-C", repo}, args...)...).Output()
	}
	config, err := gitexec.CommandContext(ctx, "-C", gitexec.SettingsRepository(ctx, repo), "config", "--null", "--list").Output()
	if err != nil {
		return nil, err
	}
	version, err := gitexec.CommandContext(ctx, "--version").Output()
	if err != nil {
		return nil, err
	}
	replacements, err := run("for-each-ref", "--format=%(refname) %(objectname)", replacementRefBase())
	if err != nil {
		return nil, err
	}
	var history [][]byte
	for _, name := range []string{"shallow", "info/grafts"} {
		file, err := run("rev-parse", "--git-path", name)
		if err != nil {
			return nil, err
		}
		filename := strings.TrimSpace(string(file))
		if !filepath.IsAbs(filename) {
			filename = filepath.Join(repo, filename)
		}
		data, err := os.ReadFile(filename)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		history = append(history, data)
	}
	var environment []string
	selectedIndex := gitexec.UsesReadTree(ctx, repo)
	for _, entry := range os.Environ() {
		if selectedIndex && strings.HasPrefix(entry, "GIT_INDEX_FILE=") {
			continue
		}
		if strings.HasPrefix(entry, "GIT_") || strings.HasPrefix(entry, "HOME=") || strings.HasPrefix(entry, "XDG_CONFIG_HOME=") || strings.HasPrefix(entry, "USERPROFILE=") {
			environment = append(environment, entry)
		}
	}
	sort.Strings(environment)
	// Retain bounded path identities only for this call, not file bytes or handles.
	paths := map[ComparisonPair]string{}
	all := map[string]bool{}
	retained := 0
	for _, pair := range pairs {
		if _, ok := paths[pair]; ok {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		list, err := comparisonPathUnion(ctx, repo, pair.From, pair.To, before)
		if err != nil {
			return nil, err
		}
		retained += len(list)
		if retained > 64<<20 {
			return legacy()
		}
		paths[pair] = list
		for _, path := range strings.Split(list, "\x00") {
			if path != "" {
				all[path] = true
			}
		}
	}
	ordered := make([]string, 0, len(all))
	for path := range all {
		ordered = append(ordered, path)
	}
	sort.Strings(ordered)
	command := gitexec.CommandContext(ctx, "-C", repo, "check-attr", "--all", "-z", "--stdin")
	if len(ordered) > 0 {
		command.Stdin = strings.NewReader(strings.Join(ordered, "\x00") + "\x00")
	}
	attributes, err := command.Output()
	if err != nil {
		return nil, err
	}
	byPath := map[string][]byte{}
	parts := bytes.Split(attributes, []byte{0})
	if len(attributes) > 0 {
		if len(parts)%3 != 1 || len(parts[len(parts)-1]) != 0 {
			return legacy()
		}
		for i := 0; i < len(parts)-1; i += 3 {
			path := string(parts[i])
			if !all[path] {
				return legacy()
			}
			for _, part := range parts[i : i+3] {
				byPath[path] = append(byPath[path], part...)
				byPath[path] = append(byPath[path], 0)
			}
		}
	}
	values := map[ComparisonPair]string{}
	result := make([]string, len(pairs))
	for i, pair := range pairs {
		if value, ok := values[pair]; ok {
			result[i] = value
			continue
		}
		hash := sha256.New()
		write := func(data []byte) { _, _ = hash.Write(data); _, _ = hash.Write([]byte{0}) }
		write([]byte("native-comparison/v1"))
		write([]byte(pair.From))
		write([]byte(pair.To))
		write(config)
		// check-attr is path-local. Preserve each original range's sorted stdin and
		// native per-path attribute byte order, including empty attribute sets.
		for _, path := range strings.Split(paths[pair], "\x00") {
			if path != "" {
				_, _ = hash.Write(byPath[path])
			}
		}
		_, _ = hash.Write([]byte{0})
		for _, data := range append([][]byte{version, []byte(strings.Join(environment, "\x00")), replacements}, history...) {
			write(data)
		}
		result[i] = hex.EncodeToString(hash.Sum(nil))
		values[pair] = result[i]
	}
	if err := available(); err != nil {
		return nil, err
	}
	if after, ok := gitexec.FreshComparisonDigest(ctx, repo); !ok || before != after {
		return nil, fmt.Errorf("native comparison configuration changed during capture")
	}
	return result, ctx.Err()
}
