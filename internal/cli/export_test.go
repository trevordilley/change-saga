package cli

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/grammar"
)

func TestExportDiscoveryHelpAndFailureReports(t *testing.T) {
	var help bytes.Buffer
	if err := Export(context.Background(), []string{"--help"}, &help); !errors.Is(err, flag.ErrHelp) {
		t.Fatal(err)
	}
	for _, expected := range []string{commandUsage["export"], "-commit", "-output", "-base-path", "-repo", "-head", "-against", "-cache-root", "-json", "static-publication"} {
		if !strings.Contains(help.String(), expected) {
			t.Errorf("export help missing %q", expected)
		}
	}
	var top bytes.Buffer
	PrintHelp(&top)
	if !strings.Contains(top.String(), commandUsage["export"]) {
		t.Fatal("top-level help omitted export")
	}
	command, ok := grammar.Lookup("export")
	if !ok || command.Status != grammar.StatusImplemented || command.Usage != commandUsage["export"] {
		t.Fatal("export grammar missing or drifted", command)
	}
	for _, args := range [][]string{nil, {"--output", "site", "missing.saga"}, {"--commit", "HEAD", "missing.saga"}, {"--commit", "HEAD", "--output", "site", "--json", "missing.saga"}} {
		var output bytes.Buffer
		if err := Export(context.Background(), args, &output); err == nil {
			t.Fatal("incomplete export succeeded", args)
		}
		if output.Len() != 0 {
			t.Fatal("failure emitted successful report", output.String())
		}
	}
}
