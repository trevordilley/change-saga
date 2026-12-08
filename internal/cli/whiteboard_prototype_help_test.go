package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/grammar"
)

func TestWhiteboardPrototypeWorkflowIsDiscoverableFromCLI(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"--help"}, {"publish", "--help"}} {
		var output bytes.Buffer
		if err := Whiteboard(context.Background(), args, &output); !errors.Is(err, flag.ErrHelp) {
			t.Fatalf("help %v: %v", args, err)
		}
		for _, want := range []string{"query prototype", "data.prototype.target", "data.prototype.content_digest", "source.revision", `"kind":"prototype"`, `"width":900`, "whiteboard get --id architecture", "preserving the other elements", "whiteboard publish --id architecture", "whiteboard check --id architecture", "automatically, together", "without an", "zoom threshold", "External/embed providers remain link-out only", "No autoplay flag"} {
			if !strings.Contains(output.String(), want) {
				t.Errorf("help %v omitted %q", args, want)
			}
		}
	}
	command, _ := grammar.Lookup("whiteboard publish")
	if !strings.Contains(command.Summary, "native prototype nodes") || commandDescription[command.Name] != command.Summary {
		t.Fatal("current-record adaptation erased the command-specific grammar summary")
	}
	var text bytes.Buffer
	if err := Spec(nil, &text); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.String(), whiteboardPrototypeGuidance) {
		t.Fatal("text spec and ordinary help lost their shared authoring workflow")
	}
	var query bytes.Buffer
	if err := Query(context.Background(), []string{"schema", "prototype"}, &query); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"data.prototype.target", "data.prototype.content_digest", "data.prototype.source"} {
		if !strings.Contains(query.String(), want) {
			t.Errorf("query schema omitted pin discovery path %s", want)
		}
	}
}

func TestAdvertisedPrototypeGrammarPublishesWithQueryPins(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	root, repo := coveredSaga(t)
	runPrototype(t, "add-html", root, "--feature", testFeature, "--id", "checkout", "--title", "Checkout", "--source", newPrototypeSource(t, `<button>Try checkout</button>`))
	var output bytes.Buffer
	if err := Query(ctx, []string{"prototype", "--saga", root, "--prototype", "checkout", "--repo", repo}, &output); err != nil {
		t.Fatal(err)
	}
	var query struct {
		Data struct {
			Prototype struct {
				Target string
				Digest string `json:"content_digest"`
			}
		}
	}
	if err := json.Unmarshal(output.Bytes(), &query); err != nil {
		t.Fatal(err)
	}
	output.Reset()
	if err := Spec([]string{"--json"}, &output); err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Whiteboards struct {
			Diagram struct {
				Prototype struct {
					Mapping map[string]string `json:"source_mapping"`
					Reader  struct {
						Automatic  bool
						Activation bool `json:"activation_required"`
						Zoom       bool `json:"zoom_threshold_required"`
						Multiple   bool `json:"multiple_visible_frames"`
					} `json:"whiteboard_reader"`
					Example diagram.Document `json:"example_document"`
				} `json:"prototype"`
			} `json:"diagram_source"`
		} `json:"whiteboards"`
	}
	if err := json.Unmarshal(output.Bytes(), &spec); err != nil {
		t.Fatal(err)
	}
	contract := spec.Whiteboards.Diagram.Prototype
	if contract.Mapping["source.target"] != "data.prototype.target" || contract.Mapping["source.revision"] != "data.prototype.content_digest" {
		t.Fatal("grammar does not map query identity and definition pin to the node source")
	}
	if !contract.Reader.Automatic || contract.Reader.Activation || contract.Reader.Zoom || !contract.Reader.Multiple {
		t.Fatal("machine grammar does not advertise automatic concurrent visible playback")
	}
	doc := contract.Example
	if err := doc.Validate(); err != nil {
		t.Fatalf("advertised complete example is invalid: %v", err)
	}
	doc.Elements[0].Source.Target = query.Data.Prototype.Target
	doc.Elements[0].Source.Revision = query.Data.Prototype.Digest
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(t.TempDir(), "board.json")
	writeFile(t, input, string(data))
	output.Reset()
	if err := Whiteboard(ctx, []string{"publish", "--id", "architecture", "--from", input, "--repo", repo, root}, &output); err != nil {
		t.Fatalf("advertised query-to-publish workflow: %v %s", err, output.String())
	}
	output.Reset()
	if err := Whiteboard(ctx, []string{"get", "--id", "architecture", root}, &output); err != nil {
		t.Fatal(err)
	}
	saved, err := diagram.Decode(output.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if saved.Elements[0].Kind != "prototype" || *saved.Elements[0].Source != *doc.Elements[0].Source {
		t.Fatal("publication/readback changed the advertised native kind or exact query pin")
	}
	output.Reset()
	if err := Whiteboard(ctx, []string{"check", "--id", "architecture", root}, &output); err != nil {
		t.Fatal(err)
	}
}
