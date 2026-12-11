package gitdiff

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/gitexec"
)

func TestCommittedAttributeCaptureReusesEmptyAndExactPathAnswers(t *testing.T) {
	c := &committedAttributeCapture{}
	calls := 0
	var inputs []string
	query := func(input string) ([]byte, error) {
		calls++
		inputs = append(inputs, input)
		var out []byte
		for _, p := range strings.Split(strings.TrimSuffix(input, "\x00"), "\x00") {
			if p != "empty" {
				out = append(out, []byte(p+"\x00diff\x00set\x00")...)
			}
		}
		return out, nil
	}
	first, err := c.read(t.Context(), "fixed", "a\x00tab\tand\nnewline\x00empty\x00", query)
	if err != nil {
		t.Fatal(err)
	}
	again, err := c.read(t.Context(), "fixed", "a\x00tab\tand\nnewline\x00empty\x00", query)
	if err != nil || !bytes.Equal(first, again) || calls != 1 {
		t.Fatal("repeated immutable paths queried Git", calls, err)
	}
	_, err = c.read(t.Context(), "fixed", "a\x00new\x00empty\x00", query)
	if err != nil || calls != 2 || inputs[1] != "new\x00" {
		t.Fatal("known/empty paths were not reused", inputs, err)
	}
	_, _ = c.read(t.Context(), "other-view", "a\x00", query)
	if calls != 3 {
		t.Fatal("changed view reused old attributes")
	}
	c.close()
	_, _ = c.read(t.Context(), "other-view", "a\x00", query)
	if calls != 4 || c.values != nil {
		t.Fatal("closed capture retained or reused answers", calls)
	}
}
func TestCommittedAttributeCaptureDoesNotRetainFailureOrCancellation(t *testing.T) {
	c := &committedAttributeCapture{}
	calls := 0
	failed := func(string) ([]byte, error) { calls++; return nil, errors.New("Git failed") }
	for range 2 {
		if _, err := c.read(t.Context(), "view", "a\x00", failed); err == nil {
			t.Fatal("lost query failure")
		}
	}
	if calls != 2 || len(c.values) != 0 {
		t.Fatal("cached failed attributes")
	}
	ctx, cancel := context.WithCancel(t.Context())
	_, err := c.read(ctx, "view", "a\x00", func(string) ([]byte, error) { cancel(); return []byte("a\x00diff\x00set\x00"), nil })
	if !errors.Is(err, context.Canceled) || len(c.values) != 0 {
		t.Fatal("canceled query cached", err)
	}
	_, err = c.read(t.Context(), "view", "a\x00", func(string) ([]byte, error) { return []byte("unrequested\x00diff\x00set\x00"), nil })
	if err == nil || len(c.values) != 0 {
		t.Fatal("malformed/unrequested response cached", err)
	}
}
func TestCommittedComparisonAttributesNativeParityAndOneRead(t *testing.T) {
	repo, base, head := treeCacheFixture(t)
	trace := filepath.Join(t.TempDir(), "git.trace")
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	wrappers := t.TempDir()
	quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
	script := "#!/bin/sh\nGIT_TRACE=" + quote(trace) + " exec " + quote(realGit) + " \"$@\"\n"
	if err = os.WriteFile(filepath.Join(wrappers, "git"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", wrappers+string(os.PathListSeparator)+os.Getenv("PATH"))
	root := filepath.Join(t.TempDir(), "source")
	native, end, err := gitexec.BeginCommittedReadTree(t.Context(), repo, root, head)
	if err != nil {
		t.Fatal(err)
	}
	defer end()
	pairs := []ComparisonPair{{base, head}, {base, base}, {head, head}}
	expected := make([]string, len(pairs))
	for i, p := range pairs {
		expected[i], err = ComparisonIdentity(native, root, p.From, p.To)
		if err != nil {
			t.Fatal(err)
		}
	}
	count := func() int {
		data, err := os.ReadFile(trace)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Count(string(data), "check-attr --all -z --stdin")
	}
	before := count()
	ctx, closePaths := BeginComparisonPathCapture(native, root)
	for range 3 {
		got, err := ComparisonIdentities(ctx, root, pairs)
		if err != nil || !reflect.DeepEqual(got, expected) {
			t.Fatal("captured attributes changed native identities", got, expected, err)
		}
		if _, err = ComparisonIdentity(ctx, root, base, head); err != nil {
			t.Fatal(err)
		}
	}
	if calls := count() - before; calls != 1 {
		t.Fatalf("overlapping immutable range questions made %d attribute queries; want 1", calls)
	}
	closePaths()
	before = count()
	if _, err = ComparisonIdentity(ctx, root, base, head); err != nil {
		t.Fatal(err)
	}
	if count()-before != 1 {
		t.Fatal("closed capture used retained attributes")
	}
	// The ordinary mutable selected-view freshness contract remains tested by
	// TestComparisonIdentitiesOneFreshNativeAttributeReadPerBatch.
}
