package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestWaysOfWorkingAuthoringAndQueryDiscovery(t *testing.T) {
	t.Parallel()
	fixture := newPlanFixture(t)
	root := fixture.root
	git(t, fixture.repo, "remote", "add", "origin", "https://example.test/acme/app.git")
	for _, text := range []string{"## Evidence\n\nCheck actual behavior.", "## Evidence\n\nKeep actual behavior readable."} {
		run(t, Overview, "set-work-standards", "--text", text, "--subtext", "Shared expectations", "--abstract", "Evidence supports judgment.", root)
	}
	for _, kind := range []string{"features", "tasks", "bugs"} {
		for _, body := range []string{"## Definition\n\nRules await context.", "## Definition\n\nCompletion rules await context."} {
			run(t, Overview, "set-work-standards", "--kind", kind, "--text", body, root)
		}
	}
	if err := Overview(context.Background(), []string{"set-work-standards", "--kind", "notes", "--text", "No arbitrary work kinds.", root}, &bytes.Buffer{}); err == nil {
		t.Fatal("undefined work-kind writer accepted")
	}
	for _, id := range []string{"version-control-strategy", "reviewing-work", "releasing-work"} {
		run(t, AddDeck, "--role", "ways-of-working", "--objective", "Explain the process.", root, id)
	}
	request := planSlideRequest("")
	request.Plan, request.Deck, request.RequestID, request.Slide.ID = "", "reviewing-work", "process-slide", "process-slide"
	request.Items[0].Record = ""
	request.Items[0].CriterionLinks = nil
	request.Items[0].Evidence = []saga.CodeFile{{Version: 2, References: []coderef.Reference{{Commit: strings.TrimSpace(git(t, fixture.repo, "rev-parse", "HEAD")), Path: "queue.go", Start: 3, End: 3, Digest: coderef.DigestBytes([]byte("func Enqueue() string { return \"postgres\" }\n")), Note: "The exact implemented queue behavior."}}}}
	ctx := context.Background()
	if _, err := ApplySlideTransaction(ctx, root, t.TempDir(), fixture.repo, request, false); err != nil {
		t.Fatal(err)
	}
	bad := request
	bad.RequestID = "bad-evidence"
	bad.Slide.ID = "bad-evidence"
	bad.Items = append([]SlideTransactionItemRequest(nil), request.Items...)
	bad.Items[0].Evidence = []saga.CodeFile{{Version: 2}}
	if _, err := ApplySlideTransaction(ctx, root, t.TempDir(), fixture.repo, bad, false); err == nil || !strings.Contains(err.Error(), "evidence") {
		t.Fatalf("invalid exact evidence accepted: %v", err)
	}
	doc, v, err := saga.Load(root)
	if err != nil || !v.Valid || len(doc.WaysOfWorking.Decks) != 3 {
		t.Fatalf("loaded: %v %+v", err, v)
	}
	git(t, fixture.repo, "add", ".")
	git(t, fixture.repo, "commit", "-m", "Author process guidance")
	var out bytes.Buffer
	if err = Query(ctx, []string{"overview", "--saga", root, "--repo", fixture.repo}, &out); err != nil {
		t.Fatalf("query: %v %s", err, out.String())
	}
	var response struct {
		Data struct {
			Pages     []struct{ Title, Target string }         `json:"ways_of_working"`
			Kinds     []struct{ Title, Target, Parent string } `json:"definition_of_done"`
			Fragments []struct{ Title, Target string }         `json:"overview_fragments"`
		} `json:"data"`
	}
	if err = json.Unmarshal(out.Bytes(), &response); err != nil || len(response.Data.Pages) != 4 {
		t.Fatalf("discovery: %v %s", err, out.String())
	}
	processTargets := map[string]bool{}
	for _, node := range response.Data.Pages {
		processTargets[node.Target] = true
	}
	for _, node := range response.Data.Kinds {
		processTargets[node.Target] = true
	}
	for _, node := range response.Data.Fragments {
		if processTargets[node.Target] {
			t.Fatalf("duplicate process essay in overview_fragments: %+v", node)
		}
	}
	if len(response.Data.Kinds) != 3 {
		t.Fatalf("work kinds missing: %s", out.String())
	}
	for i, kind := range response.Data.Kinds {
		if kind.Title != []string{"Features", "Tasks", "Bugs"}[i] || kind.Parent != doc.WaysOfWorking.Standards.Target {
			t.Fatalf("workflow hierarchy: %+v", kind)
		}
		out.Reset()
		if err = Query(ctx, []string{"fragment", "--target", kind.Target, "--saga", root, "--repo", fixture.repo}, &out); err != nil {
			t.Fatal(err)
		}
	}
	out.Reset()
	if err = Query(ctx, []string{"children", "--parent", doc.WaysOfWorking.Standards.Target, "--saga", root, "--repo", fixture.repo}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"title":"Features"`) {
		t.Fatalf("workflow children missing: %s", out.String())
	}
	for _, args := range [][]string{
		{"children", "--parent", doc.WaysOfWorking.Deck("reviewing-work").Target},
		{"fragment", "--target", doc.WaysOfWorking.Standards.Target},
		{"slide", "--target", doc.WaysOfWorking.Deck("reviewing-work").Slides[0].Target},
	} {
		out.Reset()
		if err = Query(ctx, append(args, "--saga", root, "--repo", fixture.repo), &out); err != nil {
			t.Fatalf("read %v: %v %s", args, err, out.String())
		}
	}
	for _, args := range [][]string{
		{"--role", "ways-of-working", "--objective", "Explain", root, "random-notes"},
		{"--role", "ways-of-working", "--feature", testFeature, "--objective", "Explain", root, "reviewing-work"},
	} {
		if err = AddDeck(ctx, args, &bytes.Buffer{}); err == nil {
			t.Fatalf("undefined scope accepted: %v", args)
		}
	}
	out.Reset()
	if err = Spec([]string{"--json"}, &out); err != nil || !strings.Contains(out.String(), "ways-of-working-standards.schema.json") {
		t.Fatalf("spec: %v", err)
	}
}

func TestWaysOfWorkingTextSpecDiscoversWorkKinds(t *testing.T) {
	var out bytes.Buffer
	if err := Spec(nil, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "--kind features|tasks|bugs") || !strings.Contains(out.String(), "data.definition_of_done") {
		t.Fatal("text spec omitted work-kind authoring and discovery")
	}
}
