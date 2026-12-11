package gitexec

import (
	"context"
	"path/filepath"
	"testing"
)

func TestRefStateEvidencePreservesDigestAndNamesExactChangedInput(t *testing.T) {
	repo, commits := history(t)
	before, ok := ReadRefStateEvidence(context.Background(), repo)
	if !ok {
		t.Fatal("no evidence")
	}
	digest, ok := RefsDigest(context.Background(), repo)
	if !ok || digest != before.Digest {
		t.Fatal("evidence changed ref identity")
	}
	git(t, repo, "update-ref", "refs/heads/diagnostic", commits[0])
	after, ok := ReadRefStateEvidence(context.Background(), repo)
	if !ok || before.Digest == after.Digest {
		t.Fatal("ref change not recorded")
	}
	dir, _, ok := GitDirs(context.Background(), repo)
	if !ok {
		t.Fatal("no git dir")
	}
	file := filepath.Join(dir, "refs", "heads", "diagnostic")
	if before.Inputs[file] != "" || after.Inputs[file] == "" {
		t.Fatalf("missing exact changed ref: %v => %v", before.Inputs[file], after.Inputs[file])
	}
	digest, ok = RefsDigest(context.Background(), repo)
	if !ok || digest != after.Digest {
		t.Fatal("evidence changed updated identity")
	}
}
