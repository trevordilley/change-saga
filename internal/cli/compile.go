package cli

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/twentyideas/changesaga/internal/compiledsaga"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/livingapp"
)

// Compile produces only disposable read artifacts outside the authored Saga.
func Compile(ctx context.Context, args []string, out io.Writer) error {
	flags := commandFlags("compile", commandUsage["compile"], out)
	inspect := flags.Bool("inspect", false, "validate and describe the current compiled generation")
	discard := flags.Bool("discard", false, "discard all compiled generations for this Saga")
	keep := flags.Int("keep", 0, "after opening, keep only this many newest generations")
	audit := flags.Bool("audit", false, "include coverage exception records")
	jsonOutput := flags.Bool("json", false, "emit artifact identity, location, size and timings as JSON")
	repo := flags.String("repo", "", "evaluate evidence against this source repository")
	head := flags.String("head", "", "source revision to evaluate (resolved to a full commit)")
	against := flags.String("against", "", "source comparison base (resolved to a full commit)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return fmt.Errorf("compile requires one Saga path")
	}
	if *keep < 0 {
		return fmt.Errorf("keep must be positive")
	}
	if *inspect && *discard {
		return fmt.Errorf("inspect and discard are mutually exclusive")
	}
	options := livingapp.OpenOptions{SagaRoot: flags.Arg(0), Audit: *audit}
	if *repo != "" {
		h := *head
		if h == "" {
			h = "HEAD"
		}
		oid, ok := gitexec.ResolveCommit(ctx, *repo, h)
		if !ok {
			return fmt.Errorf("source head %q does not resolve to a commit", h)
		}
		options.Source = compiledsaga.SourceContext{Repository: *repo, Head: oid}
		if *against != "" {
			oid, ok := gitexec.ResolveCommit(ctx, *repo, *against)
			if !ok {
				return fmt.Errorf("source base %q does not resolve to a commit", *against)
			}
			options.Source.Base = oid
		}
	} else if *head != "" || *against != "" {
		return fmt.Errorf("source revisions require --repo")
	}
	started := time.Now()
	inputs, err := livingapp.CompiledInputs(ctx, options)
	if err != nil {
		return err
	}
	cache, err := compiledsaga.DefaultCache()
	if err != nil {
		return err
	}
	if *discard {
		if err := cache.Discard(inputs); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, "Discarded compiled Saga generations.")
		return err
	}
	_, _, lookupErr := cache.Inspect(inputs)
	if !*inspect {
		session, err := livingapp.Open(ctx, options)
		if err != nil {
			return err
		}
		if err := session.Close(); err != nil {
			return err
		}
	}
	path, size, err := cache.Inspect(inputs)
	if err != nil {
		return err
	}
	if *keep > 0 {
		if err := cache.Prune(inputs, *keep); err != nil {
			return err
		}
	}
	sum := inputs.Digest()
	result := struct {
		Path      string              `json:"path"`
		Identity  string              `json:"identity"`
		Inputs    compiledsaga.Inputs `json:"inputs"`
		Bytes     int                 `json:"bytes"`
		Reused    bool                `json:"reused"`
		ElapsedMS float64             `json:"elapsed_ms"`
	}{path, hex.EncodeToString(sum[:]), inputs, size, lookupErr == nil, float64(time.Since(started).Microseconds()) / 1000}
	if *jsonOutput {
		return json.NewEncoder(out).Encode(result)
	}
	_, err = fmt.Fprintf(out, "Compiled Saga: %s\nIdentity: %s\nSize: %d bytes; reused: %t; elapsed: %.1f ms\n", path, result.Identity, size, result.Reused, result.ElapsedMS)
	return err
}
