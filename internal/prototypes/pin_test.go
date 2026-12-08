package prototypes

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/currentrecord"
)

func TestResolvePrototypePinUsesGitAndSelectedAssets(t *testing.T) {
	root := newSaga(t)
	git := func(args ...string) {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root, "-c", "user.name=Test", "-c", "user.email=test@example.test"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s %v", args, out, err)
		}
	}
	git("init", "-b", "main")
	// Content-addressed assets under t.TempDir can exceed Git for Windows'
	// legacy path limit. Keep this setting local to the disposable repository.
	git("config", "core.longpaths", "true")
	source := filepath.Join(t.TempDir(), "index.html")
	mustWrite(t, source, "<button>Original</button>")
	target := "urn:change-saga:test:prototype:checkout"
	if _, err := AddHTML(root, "test", AddHTMLInput{Feature: "core", ID: "checkout", Title: "Checkout", SourcePath: source, State: StateReady}); err != nil {
		t.Fatal(err)
	}
	doc, err := Load(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	digest, _ := currentrecord.Digest(*doc.Find("checkout").CurrentRevision)
	git("add", ".")
	git("commit", "-m", "Save original prototype")
	mustWrite(t, source, "<button>Replacement</button>")
	if _, err := Revise(root, "test", ReviseInput{Prototype: target, Title: "New checkout", HTMLSourcePath: source, State: StateRetired}); err != nil {
		t.Fatal(err)
	}
	doc, err = Load(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	p, revision, err := doc.ResolvePin(target, digest)
	if err != nil || revision.Title != "Checkout" || p.CurrentRevision.Title != "New checkout" {
		t.Fatalf("pin followed current: %+v %v", revision, err)
	}
	if err := doc.CheckFiles(*p, *revision); err != nil {
		t.Fatal(err)
	}
	dir, err := doc.RevisionDir(*p, revision.ID)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "html/index.html"))
	if err != nil || !strings.Contains(string(data), "Original") {
		t.Fatalf("wrong assets %s %v", data, err)
	}
	if _, _, err := doc.ResolvePin(target, "sha256:"+strings.Repeat("f", 64)); err == nil {
		t.Fatal("missing digest substituted current")
	}
	if _, _, err := doc.ResolvePin("urn:change-saga:other:prototype:checkout", digest); err == nil {
		t.Fatal("cross-Saga pin accepted")
	}
	outside := filepath.Join(t.TempDir(), "saved")
	if err := os.Rename(dir, outside); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, dir); err == nil {
		if doc.CheckFiles(*p, *revision) == nil {
			t.Fatal("historical package symlink accepted")
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if doc.CheckFiles(*p, *revision) == nil {
		t.Fatal("missing saved assets accepted")
	}
}
