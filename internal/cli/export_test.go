package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/grammar"
	"github.com/twentyideas/changesaga/internal/server"
)

func TestExportJSONSelectedSourceAndComparison(t *testing.T) {
	repo := initRepository(t, "export-source", "https://example.test/app.git")
	git(t, repo, "config", "user.name", "Export test")
	git(t, repo, "config", "user.email", "export@example.test")
	root := filepath.Join(repo, "app.saga")
	var sink bytes.Buffer
	if err := Init(t.Context(), []string{"--repo", repo, "--id", "export", "--title", "Export", root}, &sink); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-qm", "Selected Saga")
	commit := strings.TrimSpace(git(t, repo, "rev-parse", "HEAD"))
	output := filepath.Join(t.TempDir(), "site")
	var report bytes.Buffer
	if err := Export(t.Context(), []string{"--commit", commit, "--output", output, "--base-path", "/repo/", "--against", commit, "--cache-root", t.TempDir(), "--json", root}, &report); err != nil {
		t.Fatal(err)
	}
	var resolved server.StaticExportReport
	if err := json.Unmarshal(report.Bytes(), &resolved); err != nil {
		t.Fatal(err, report.String())
	}
	resolvedOutput, err := filepath.EvalSymlinks(output)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Context.Snapshot.Commit != commit || resolved.Context.Source.Snapshot.Commit != commit || resolved.Context.Comparison.Base != commit || resolved.Context.Comparison.Head != commit || resolved.Output != resolvedOutput || resolved.Prepared == 0 {
		t.Fatal("CLI report lost resolved selection", resolved)
	}
	if _, err := os.Stat(filepath.Join(output, "index.html")); err != nil {
		t.Fatal("CLI added physical prefix directory", err)
	}
	if _, err := os.Stat(filepath.Join(output, "repo")); !os.IsNotExist(err) {
		t.Fatal("URL prefix was duplicated on disk", err)
	}
}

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
