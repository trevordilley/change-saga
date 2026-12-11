package gitdiff

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/prepdiag"
)

// Attribute answers are path-local within one immutable committed source view.
// Live/strict-native readers keep querying Git, including index/global rules.
// Retaining empty answers matters: most repository paths have no attributes.
const maxCommittedAttributeBytes = 16 << 20

type committedAttributeCapture struct {
	mu     sync.Mutex
	closed bool
	state  string
	values map[string][]byte
	bytes  int
}

func (c *committedAttributeCapture) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	c.values = nil
	c.bytes = 0
}
func comparisonAttributeQuery(ctx context.Context, repo, state, stdin string) ([]byte, error) {
	query := func(input string) ([]byte, error) {
		prepdiag.Count(ctx, "git_attribute_queries", 1)
		cmd := gitexec.CommandContext(ctx, "-C", repo, "check-attr", "--all", "-z", "--stdin")
		if input != "" {
			cmd.Stdin = strings.NewReader(input)
		}
		return cmd.Output()
	}
	c, ok := ctx.Value(comparisonPathsContextKey{}).(*comparisonPathsCapture)
	if !ok || c.attributes == nil || !gitexec.IsCommittedReadTree(ctx, repo) {
		return query(stdin)
	}
	root, err := gitexec.TopLevel(ctx, repo)
	if err != nil || root != c.root {
		return query(stdin)
	}
	return c.attributes.read(ctx, state, stdin, query)
}
func (c *committedAttributeCapture) read(ctx context.Context, state, stdin string, query func(string) ([]byte, error)) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.closed || state == "" || stdin != "" && !strings.HasSuffix(stdin, "\x00") {
		return query(stdin)
	}
	if c.values == nil || c.state != state {
		c.values = map[string][]byte{}
		c.state = state
		c.bytes = 0
	}
	var paths []string
	if stdin != "" {
		paths = strings.Split(strings.TrimSuffix(stdin, "\x00"), "\x00")
	}
	missing := map[string]bool{}
	var request strings.Builder
	hits := 0
	for _, p := range paths {
		if _, known := c.values[p]; known {
			hits++
		} else if !missing[p] {
			missing[p] = true
			request.WriteString(p)
			request.WriteByte(0)
		}
	}
	prepdiag.Count(ctx, "git_attribute_cached_paths", int64(hits))
	fresh := map[string][]byte{}
	if len(missing) > 0 {
		data, err := query(request.String())
		if err != nil {
			return nil, err
		}
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		parts := bytes.Split(data, []byte{0})
		if len(parts)%3 != 1 || len(parts[len(parts)-1]) != 0 {
			return nil, fmt.Errorf("invalid native attribute framing")
		}
		for p := range missing {
			fresh[p] = nil
		}
		for i := 0; i < len(parts)-1; i += 3 {
			path := string(parts[i])
			if !missing[path] {
				return nil, fmt.Errorf("unexpected native attribute path")
			}
			for _, part := range parts[i : i+3] {
				fresh[path] = append(fresh[path], part...)
				fresh[path] = append(fresh[path], 0)
			}
		}
		for p, data := range fresh {
			size := len(p) + len(data) + 64
			if c.bytes+size <= maxCommittedAttributeBytes {
				c.values[p] = data
				c.bytes += size
			}
		}
		prepdiag.Count(ctx, "git_attribute_new_paths", int64(len(missing)))
	}
	var result bytes.Buffer
	for _, p := range paths {
		if data, ok := c.values[p]; ok {
			result.Write(data)
		} else {
			result.Write(fresh[p])
		}
	}
	return result.Bytes(), nil
}
