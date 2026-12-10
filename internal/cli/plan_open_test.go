package cli

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/gitdiff"
)

func TestPlanOpenDestinations(t *testing.T) {
	fixture := newPlanFixture(t)
	for _, test := range []struct {
		value       string
		tasks, live bool
		head, want  string
	}{
		{want: ""},
		{value: "first", want: "/plans/first"},
		{value: "urn:change-saga:app:plan:first", tasks: true, want: "/plans/first/tasks"},
		{value: "first", tasks: true, live: true, want: "/plans/first/tasks?live=1"},
		{value: "first", tasks: true, head: "HEAD~1", want: "/plans/first/tasks"},
	} {
		got, err := planOpenPath(fixture.root, test.value, test.tasks, test.live, gitdiff.Range{Head: test.head})
		if err != nil || got != test.want {
			t.Fatalf("%+v: %q, %v", test, got, err)
		}
	}
	for _, test := range []struct {
		value       string
		tasks, live bool
		head        string
	}{
		{tasks: true}, {live: true}, {value: "first", live: true}, {value: "missing"}, {value: "urn:change-saga:other:plan:first"}, {value: "first", tasks: true, live: true, head: "HEAD~1"},
	} {
		if _, err := planOpenPath(fixture.root, test.value, test.tasks, test.live, gitdiff.Range{Head: test.head}); err == nil {
			t.Fatalf("accepted invalid opening %+v", test)
		}
	}
}

func TestPlanOpenHelpExplainsSimpleLiveWorkflow(t *testing.T) {
	var out bytes.Buffer
	if err := Serve(context.Background(), []string{"--help"}, &out, true); err != nil && !errors.Is(err, flag.ErrHelp) {
		t.Fatal(err)
	}
	for _, want := range []string{"--plan ID", "--tasks", "--live", "working tree", "no notification commands", "never infers", "checkpoints", "shared-read-base", "shared-upload-bucket", "shared-read-timeout"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("open help missing %q", want)
		}
	}
}
