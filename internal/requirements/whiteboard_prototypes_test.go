package requirements

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/prototypes"
)

func TestWhiteboardPrototypePublicationAndReadback(t *testing.T) {
	root := newSaga(t)
	source := filepath.Join(t.TempDir(), "index.html")
	os.WriteFile(source, []byte("<button>Try</button>"), 0600)
	if _, err := prototypes.AddHTML(root, "test", prototypes.AddHTMLInput{Feature: "core", ID: "demo", Title: "Demo", State: prototypes.StateReady, SourcePath: source}); err != nil {
		t.Fatal(err)
	}
	registry, err := prototypes.Load(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	digest, _ := currentrecord.Digest(*registry.Find("demo").CurrentRevision)
	doc := diagram.New()
	doc.Elements = []diagram.Element{{ID: "section", Kind: "group", X: 20, Y: 30, Style: "normal"}, {ID: "demo", Parent: "section", Kind: "prototype", Label: "Demo", Style: "primary", X: 10, Y: 20, Width: 800, Height: 550, Source: &diagram.SourceReference{Target: "urn:change-saga:test:prototype:demo", Revision: digest}}}
	publish := func() error {
		_, err := PublishWhiteboard(context.Background(), root, "test", "architecture", "", "", "Demo architecture", doc)
		return err
	}
	if err := publish(); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadResolvedWhiteboard(root, "test", "architecture", "")
	if err != nil {
		t.Fatal(err)
	}
	read, _ := loaded.Composition.Describe("section/demo")
	if read.Elements[0].Bounds.X != 30 || read.Elements[0].Source.Revision != digest {
		t.Fatalf("publication lost transformed geometry or pin: %+v", read)
	}
	doc.Elements[1].Source.Revision = "sha256:" + strings.Repeat("f", 64)
	if publish() == nil {
		t.Fatal("unresolved prototype published")
	}
	doc.Elements[1].Source.Revision = digest
	doc.Elements[1].Source.Target = "urn:change-saga:other:prototype:demo"
	if publish() == nil {
		t.Fatal("cross-Saga prototype published")
	}
	os.RemoveAll(filepath.Join(root, "___features/core.feature/___requirements/prototypes/demo.prototype"))
	if _, err := LoadResolvedWhiteboard(root, "test", "architecture", ""); err != nil {
		t.Fatalf("missing prototype erased board: %v", err)
	}
	if ValidateWhiteboard(root, "test", "architecture") == nil {
		t.Fatal("check hid missing prototype")
	}
}
