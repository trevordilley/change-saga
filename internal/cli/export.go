package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"path/filepath"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/server"
)

// Export prepares an explicitly selected committed Saga and its source through
// the same native producers/cache as local reading, then publishes atomically.
func Export(ctx context.Context, args []string, out io.Writer) error {
	flags := commandFlags("export", commandUsage["export"], out)
	commit := flags.String("commit", "", "required Saga Git revision to publish")
	output := flags.String("output", "", "new standalone output directory outside Git repositories; parent must exist")
	base := flags.String("base-path", "/", "project URL prefix, e.g. /org/repo/")
	repo := flags.String("repo", "", "source repository checkout when separate")
	head := flags.String("head", "", "source revision; defaults to selected Saga commit in the same repository, or its committed cursor when separate")
	against := flags.String("against", "", againstUsage)
	cache := flags.String("cache-root", "", "normal fragment cache root; default CHANGE_SAGA_CACHE_DIR or <user-cache>/change-saga")
	jsonOutput := flags.Bool("json", false, "emit resolved context, output path and prepared/reused counts as JSON, only after complete publication")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 || *commit == "" || *output == "" {
		return fmt.Errorf("usage: %s", commandUsage["export"])
	}
	root, err := filepath.Abs(flags.Arg(0))
	if err != nil {
		return err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	// These are explicitly local observation namespaces, matching the normal
	// owner convention; a path never asserts portable repository equivalence.
	namespace := func(value string) fragmentcache.Namespace {
		digest := sha256.Sum256([]byte(value))
		return fragmentcache.Namespace{Kind: fragmentcache.LocalNamespace, ID: hex.EncodeToString(digest[:])}
	}
	selection := server.SnapshotSelection{SagaRoot: root, SagaRevision: *commit, Repository: namespace(root), SourceRepository: *repo, SourceRevision: *head}
	if *repo != "" {
		source, err := filepath.Abs(*repo)
		if err != nil {
			return err
		}
		source, err = filepath.EvalSymlinks(source)
		if err != nil {
			return err
		}
		selection.SourceRepository = source
		selection.SourceNamespace = namespace(source)
	}
	if *against != "" {
		// ReadSelectedSnapshot resolves the source selection first. An omitted
		// --head means the selected Saga/source commit, never today's HEAD.
		selection.Comparison = &server.SelectedRange{Base: *against, Head: *head}
	}
	report, err := server.ExportStatic(ctx, selection, server.StaticExportOptions{Output: *output, BasePath: *base, CacheRoot: *cache})
	if err != nil {
		return err
	}
	if *jsonOutput {
		return writeJSON(out, report)
	}
	if _, err = fmt.Fprintf(out, "Exported %s (source %s) to %s\nBase path: %s\nShell policy: %s\n", report.Context.Snapshot.Commit, report.Context.Source.Snapshot.Commit, report.Output, report.BasePath, report.ShellPolicy); err != nil {
		return err
	}
	if report.Context.Comparison.Kind == fragmentcache.CommittedComparison {
		if _, err = fmt.Fprintf(out, "Comparison: %s..%s\n", report.Context.Comparison.Base, report.Context.Comparison.Head); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(out, "Prepared: %d; reused: %d\n", report.Prepared, report.Reused)
	return err
}
