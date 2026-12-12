package cli

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/twentyideas/changesaga/internal/artifactcache"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/server"
)

// Artifact builds a finite portable progressive artifact or operates on an existing
// one. Cloud credentials are discovered only by the explicit upload subcommand.
func Artifact(ctx context.Context, args []string, out io.Writer) error {
	if len(args) > 0 {
		switch args[0] {
		case "inspect":
			f := commandFlags("artifact inspect", "change-saga artifact inspect [--addr HOST:PORT] ARTIFACT", out)
			addr := f.String("addr", "127.0.0.1:7344", "loopback address")
			if e := f.Parse(args[1:]); e != nil {
				return e
			}
			if f.NArg() != 1 {
				return fmt.Errorf("artifact directory required")
			}
			return artifactcache.Listen(ctx, f.Arg(0), *addr, out)
		case "verify":
			f := commandFlags("artifact verify", "change-saga artifact verify ARTIFACT", out)
			if e := f.Parse(args[1:]); e != nil {
				return e
			}
			if f.NArg() != 1 {
				return fmt.Errorf("artifact directory required")
			}
			s, e := artifactcache.OpenManifest(f.Arg(0))
			if e != nil {
				return e
			}
			if e = s.Verify(ctx); e != nil {
				return e
			}
			fmt.Fprintf(out, "Verified %d publication records\n", len(s.Records()))
			return nil
		case "upload":
			f := commandFlags("artifact upload", "change-saga artifact upload --bucket BUCKET [--region REGION] [--prefix PREFIX] ARTIFACT", out)
			bucket := f.String("bucket", "", "S3 bucket")
			region := f.String("region", "", "AWS region")
			prefix := f.String("prefix", "", "S3 prefix")
			timeout := f.Duration("timeout", 30*time.Minute, "upload budget")
			if e := f.Parse(args[1:]); e != nil {
				return e
			}
			if f.NArg() != 1 || *bucket == "" || *timeout <= 0 {
				return fmt.Errorf("bucket, artifact directory and positive timeout required")
			}
			s, e := artifactcache.OpenManifest(f.Arg(0))
			if e != nil {
				return e
			}
			ctx, cancel := context.WithTimeout(ctx, *timeout)
			defer cancel()
			if e = s.Upload(ctx, fragmentcache.SharedOptions{UploadBucket: *bucket, UploadRegion: *region, UploadPrefix: *prefix}); e != nil {
				return e
			}
			fmt.Fprintf(out, "Published %d existing artifact records\n", len(s.Records()))
			return nil
		}
	}
	if len(args) == 0 || args[0] != "prepare" {
		return fmt.Errorf("usage: %s", commandUsage["artifact"])
	}
	args = args[1:]
	f := commandFlags("artifact prepare", "change-saga artifact prepare --repository-id ID --output DIR [--commit COMMIT] [--duration 5m] <saga>", out)
	repo := f.String("repo", ".", "source/Saga repository")
	commit := f.String("commit", "HEAD", "exact commit for both Saga and source")
	id := f.String("repository-id", "", "stable portable repository namespace, e.g. github.com/owner/repo")
	output := f.String("output", "", "artifact directory, also reusable from a prior run")
	duration := f.Duration("duration", 5*time.Minute, "finite preparation budget")
	passes := f.Int("max-passes", 0, "optional pass limit; zero runs until complete or budget")
	require := f.Bool("require-complete", false, "return an error if the bundle is partial")
	if e := f.Parse(args); e != nil {
		return e
	}
	if f.NArg() != 1 {
		return fmt.Errorf("usage: %s", commandUsage["artifact"])
	}
	report, e := server.Sync(ctx, server.SyncOptions{SagaRoot: f.Arg(0), Repository: *repo, Commit: *commit, RepositoryID: *id, Output: *output, Duration: *duration, MaxPasses: *passes}, out)
	fmt.Fprintf(out, "sync state=%s complete=%t passes=%d artifact=%s\n", report.State, report.Complete, report.Passes, *output)
	if e != nil {
		return e
	}
	if *require && !report.Complete {
		return fmt.Errorf("sync budget ended with a partial artifact; inspect manifest.json")
	}
	return nil
}
