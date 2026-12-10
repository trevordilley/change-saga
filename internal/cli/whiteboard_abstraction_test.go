package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/requirements"
)

func sagaFileHashes(t *testing.T, root string) map[string][32]byte {
	t.Helper()
	out := map[string][32]byte{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, err := os.ReadFile(path)
		if err == nil {
			rel, _ := filepath.Rel(root, path)
			out[rel] = sha256.Sum256(b)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
func abstractionCLIFixture(t *testing.T) (string, string, diagram.Document) {
	t.Helper()
	ctx := context.Background()
	repo, _ := sourceRepo(t, map[string]string{"README.md": "app\n"})
	root := filepath.Join(repo, "atomic.saga")
	var out bytes.Buffer
	if err := Init(ctx, []string{"--repo", repo, "--repository", "https://example.test/acme/app.git", root}, &out); err != nil {
		t.Fatal(err)
	}
	d := diagram.Document{Version: 1, Width: 800, Height: 600, Elements: []diagram.Element{{ID: "plain", Kind: "node", Shape: "rect", Label: "Plain", Width: 200, Height: 100, Style: "normal"}}}
	for _, id := range []string{"selected", "neighbor"} {
		if _, err := requirements.PublishWhiteboard(ctx, root, "atomic", id, "", "", "Board", d); err != nil {
			t.Fatal(err)
		}
	}
	return root, repo, d
}
func TestWhiteboardAbstractionAtomicCLIAndInspection(t *testing.T) {
	root, _, d := abstractionCLIFixture(t)
	ctx := context.Background()
	board, err := requirements.LoadWhiteboard(root, "atomic", "selected", "")
	if err != nil {
		t.Fatal(err)
	}
	digest, _ := requirements.WhiteboardContentDigest(*board)
	operations := `[{"op":"level-add","id":"overview","set":{"name":"Overview","zoom":1}},{"op":"level-add","id":"detail","set":{"name":"Detail","zoom":2}},{"op":"range-set","id":"plain","set":{"from":"detail"}}]`
	input := filepath.Join(t.TempDir(), "ops.json")
	if err := os.WriteFile(input, []byte(operations), 0600); err != nil {
		t.Fatal(err)
	}
	run := func(ctx context.Context, expected string, dry bool) (requirements.WhiteboardAbstractionEditResult, error) {
		args := []string{"abstraction", "edit", "--id", "selected", "--expected-content-digest", expected, "--from", input, "--json"}
		if dry {
			args = append(args, "--dry-run")
		}
		var out bytes.Buffer
		err := Whiteboard(ctx, append(args, root), &out)
		if err != nil {
			err = fmt.Errorf("%w: %s", err, out.String())
		}
		var result requirements.WhiteboardAbstractionEditResult
		if err == nil {
			err = json.Unmarshal(out.Bytes(), &result)
		}
		return result, err
	}
	before := sagaFileHashes(t, root)
	preview, err := run(ctx, digest, true)
	if err != nil {
		t.Fatal(err)
	}
	if preview.ContentDigest == digest || !preview.DryRun {
		t.Fatal("no preview diff")
	}
	if !reflect.DeepEqual(before, sagaFileHashes(t, root)) {
		t.Fatal("dry run wrote files")
	}
	applied, err := run(ctx, digest, false)
	if err != nil {
		t.Fatal(err)
	}
	if applied.ContentDigest != preview.ContentDigest {
		t.Fatal("dry run and write disagree")
	}
	after := sagaFileHashes(t, root)
	changed := 0
	for path, hash := range before {
		if after[path] != hash {
			changed++
			if path != filepath.Join(requirements.WhiteboardDir, "selected", "current.json") {
				t.Fatal("unrelated file changed", path)
			}
		}
	}
	if changed != 1 {
		t.Fatal("expected only selected board write")
	}
	ops, err := diagram.DecodeOperations([]byte(operations))
	if err != nil {
		t.Fatal(err)
	}
	expected, _, err := diagram.Edit(d, ops)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := requirements.LoadWhiteboard(root, "atomic", "selected", "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual.Document, expected) {
		t.Fatal("adapter differs from shared operation engine")
	}
	if _, err = run(ctx, digest, false); err == nil || !strings.Contains(err.Error(), "content changed") {
		t.Fatal("stale digest accepted", err)
	}
	if !reflect.DeepEqual(after, sagaFileHashes(t, root)) {
		t.Fatal("stale edit wrote")
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = run(canceled, applied.ContentDigest, false); err == nil {
		t.Fatal("canceled edit accepted")
	}
	if !reflect.DeepEqual(after, sagaFileHashes(t, root)) {
		t.Fatal("cancellation wrote")
	}
	if err = os.WriteFile(input, []byte(`[{"op":"range-set","id":"plain","set":{"from":"missing"}}]`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = run(ctx, applied.ContentDigest, false); err == nil {
		t.Fatal("invalid edit accepted")
	}
	if !reflect.DeepEqual(after, sagaFileHashes(t, root)) {
		t.Fatal("invalid batch wrote")
	}
	for _, args := range [][]string{{"describe", "--id", "selected"}, {"describe", "--id", "selected", "--format", "json"}, {"get", "--id", "selected"}, {"list", "--json"}, {"check", "--id", "selected", "--json"}} {
		var out bytes.Buffer
		if err := Whiteboard(ctx, append(args, root), &out); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "detail") && args[0] != "check" {
			t.Fatal("inspection omitted named levels", out.String())
		}
	}
	var query bytes.Buffer
	if err := queryWhiteboards([]string{"--saga", root}, &query); err != nil || !strings.Contains(query.String(), `"abstraction"`) {
		t.Fatal("query did not expose levels", err, query.String())
	}
	if !reflect.DeepEqual(after, sagaFileHashes(t, root)) {
		t.Fatal("read operations wrote files")
	}
}
func TestSpecWhiteboardAbstractionHelp(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"abstraction", "--help"}, {"abstraction", "edit", "--help"}} {
		var out bytes.Buffer
		if err := Whiteboard(context.Background(), args, &out); err != nil && err != flag.ErrHelp {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "abstraction") {
			t.Fatal(out.String())
		}
	}
	var out bytes.Buffer
	if err := Spec([]string{"--json"}, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"whiteboard abstraction edit", "expected-content-digest", "level-map-clear", "level-rename"} {
		if !strings.Contains(out.String(), want) {
			t.Fatal("missing grammar", want)
		}
	}
}

func TestWhiteboardAbstractionCompleteSourceRejectsNull(t *testing.T) {
	root, _, _ := abstractionCLIFixture(t)
	before := sagaFileHashes(t, root)
	for _, raw := range []string{`{"version":1,"width":800,"height":600,"elements":[],"abstraction":null}`, `{"version":1,"width":800,"height":600,"elements":[{"id":"x","kind":"node","shape":"rect","x":0,"y":0,"width":100,"height":100,"style":"normal","abstraction":null}]}`} {
		file := filepath.Join(t.TempDir(), "null.json")
		if err := os.WriteFile(file, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := Whiteboard(context.Background(), []string{"publish", "--id", "selected", "--from", file, root}, &out); err == nil {
			t.Fatal("complete publication silently discarded null metadata")
		}
		if !reflect.DeepEqual(before, sagaFileHashes(t, root)) {
			t.Fatal("rejected full source wrote files")
		}
	}
}

func TestWhiteboardAbstractionAndSlideCLIShareOperations(t *testing.T) {
	root, repo, base, commit, sagaID := newSlideTransactionFixture(t)
	ctx := context.Background()
	d := testDiagram()
	created, err := ApplySlideTransaction(ctx, root, base, repo, diagramSlideRequest(t, repo, base, commit, sagaID, "abstraction-create", "create", "absent", d), false)
	if err != nil {
		t.Fatal(err)
	}
	original, err := loadDiagramRevision(root, "", "flow", created.Snapshot)
	if err != nil {
		t.Fatal(err)
	}
	ops := `[{"op":"level-add","id":"overview","set":{"name":"Overview","zoom":1}},{"op":"level-add","id":"detail","set":{"name":"Detail","zoom":2}},{"op":"level-rename","id":"detail","set":{"name":"Service detail"}},{"op":"range-set","id":"worker","set":{"from":"detail"}},{"op":"range-set","id":"write","set":{"from":"detail"}}]`
	output, err := runDiagram(t, ops, "edit", "--slide", "flow", "--expected", created.Snapshot, "--request-id", "abstraction-edit", "--from", "OPS", "--repo", repo, "--json", root)
	if err != nil {
		t.Fatalf("slide adapter: %v\n%s", err, output)
	}
	var edited DiagramEditResult
	if err = json.Unmarshal([]byte(output), &edited); err != nil {
		t.Fatal(err)
	}
	slide, err := loadDiagramRevision(root, "", "flow", edited.Snapshot)
	if err != nil {
		t.Fatal(err)
	}
	board, err := requirements.PublishWhiteboard(ctx, root, sagaID, "same-operations", "", "", "Same operations", d)
	if err != nil {
		t.Fatal(err)
	}
	digest, _ := requirements.WhiteboardContentDigest(*board)
	input := filepath.Join(t.TempDir(), "same.json")
	writeFile(t, input, ops)
	var out bytes.Buffer
	if err = Whiteboard(ctx, []string{"abstraction", "edit", "--id", "same-operations", "--expected-content-digest", digest, "--from", input, "--json", root}, &out); err != nil {
		t.Fatal("board adapter", err, out.String())
	}
	saved, err := requirements.LoadWhiteboard(root, sagaID, "same-operations", "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(saved.Document, slide.source) {
		t.Fatal("public slide and whiteboard adapters produced different source")
	}
	asset, err := os.ReadFile(filepath.Join(slide.deck.Directory, slide.slide.Entrypoint))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(asset), `id="worker"`) || strings.Contains(string(asset), `id="write"`) {
		t.Fatal("saved static slide retains inactive paint")
	}
	if _, ok := slide.source.Element("worker"); !ok {
		t.Fatal("saved source lost inactive element")
	}
	if !reflect.DeepEqual(original.slide.Items[0].Code, slide.slide.Items[0].Code) || !reflect.DeepEqual(original.slide.Items[0].CriterionLinks, slide.slide.Items[0].CriterionLinks) {
		t.Fatal("abstraction edit changed existing slide evidence/story pins")
	}
}
