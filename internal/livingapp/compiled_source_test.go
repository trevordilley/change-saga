package livingapp

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/compiledsaga"
	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/snapshotcache"
)

func TestCompiledSourceCoverageAndResolvedEvidence(t *testing.T) {
	t.Setenv(snapshotcache.DirEnv, t.TempDir())
	ctx := context.Background()
	repo := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		b, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s %v", args, b, err)
		}
		return strings.TrimSpace(string(b))
	}
	git("init", "-b", "main")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.test")
	os.WriteFile(filepath.Join(repo, "source.go"), []byte("old\n"), 0600)
	git("add", ".")
	git("commit", "-m", "base")
	base := git("rev-parse", "HEAD")
	os.WriteFile(filepath.Join(repo, "source.go"), []byte("new\n"), 0600)
	git("commit", "-am", "head")
	head := git("rev-parse", "HEAD")
	root := livingFixture(t)
	addAcceptedStory(t, root, "one", "works")
	createDeliveryDesign(t, root, "one", "works")
	manifest, err := saga.ReadManifest(root)
	if err != nil {
		t.Fatal(err)
	}
	manifest.Source.Repository, err = coderef.FileRepository(repo)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(manifest)
	os.WriteFile(filepath.Join(root, "saga.json"), data, 0600)
	resolver, err := coderesolve.New(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	defer resolver.Close()
	ref, err := resolver.Author(ctx, coderef.Location{Commit: head, Path: "source.go", Start: 1, End: 1}, "")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(applayout.FeatureDir(root, "main"), "___design", "one-design.fragment", saga.CodeDirName)
	os.MkdirAll(dir, 0755)
	data, _ = json.Marshal(saga.CodeFile{Version: saga.CurrentVersion, References: []coderef.Reference{ref}})
	os.WriteFile(filepath.Join(dir, "source.json"), data, 0600)
	options := OpenOptions{SagaRoot: root, Source: compiledsaga.SourceContext{Repository: repo, Base: base, Head: head}}
	opened, err := Open(ctx, options)
	if err != nil {
		t.Fatal(err)
	}
	defer opened.Close()
	mapped := opened.(*compiledSession)
	doc, validation, err := saga.Load(root)
	if err != nil || !validation.Valid {
		t.Fatal(err, validation)
	}
	changes, err := gitdiff.ReadRange(ctx, repo, manifest.Source.Repository, gitdiff.Range{Against: base, Head: head}, gitdiff.ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}

	want := coverage.Evaluate(ctx, doc, validation, changes, resolver)
	var got coverage.Summary
	if err := readEntity(mapped.reader, "$coverage/summary", &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want.Summary) || got.Total == 0 || got.Covered == 0 {
		t.Fatalf("coverage mismatch %+v / %+v", got, want.Summary)
	}
	locations, err := mapped.reader.DocumentationAt("source.go", head, 1, 1)
	if err != nil || len(locations) == 0 {
		t.Fatalf("reverse evidence %+v %v", locations, err)
	}
	before := saga.FullLoadCount()
	warm, err := Open(ctx, options)
	if err != nil {
		t.Fatal(err)
	}
	warm.Close()
	if saga.FullLoadCount() != before {
		t.Fatal("warm source view reconstructed graph")
	}
	a, err := CompiledInputs(ctx, options)
	if err != nil {
		t.Fatal(err)
	}
	attr := filepath.Join(repo, ".gitattributes")
	os.WriteFile(attr, []byte("source.go -diff\n"), 0600)
	b, err := CompiledInputs(ctx, options)
	if err != nil || a.Digest() == b.Digest() {
		t.Fatal("attribute content not an input", err)
	}
	after, err := Open(ctx, options)
	if err != nil {
		t.Fatal(err)
	}
	defer after.Close()
	var changed coverage.Summary
	if err := readEntity(after.(*compiledSession).reader, "$coverage/summary", &changed); err != nil {
		t.Fatal(err)
	}
	if changed.Total == got.Total {
		t.Fatalf("attribute change reused old comparison: %+v", changed)
	}
	options.Source = compiledsaga.SourceContext{Repository: repo, Head: "WORKTREE"}
	if _, err := Open(ctx, options); err == nil {
		t.Fatal("accepted unpinned source working-tree context")
	}
}
