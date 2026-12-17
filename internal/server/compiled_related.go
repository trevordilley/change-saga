package server

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os/exec"
	"runtime"
	"strings"

	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/compiledsaga"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/livingapp"
)

// The index owns its image. Cleanup runs only after its cache and all requests
// release it. For keeps the owner alive through byte access and returns copies.
func mappedRelated(r *compiledsaga.Reader) *relatedReviewIndex {
	index := &relatedReviewIndex{image: r}
	if e, ok, err := r.Lookup("$meta"); err == nil && ok {
		var meta struct{ Reviews int }
		if compiledsaga.UnmarshalRecord(e.Data, &meta) == nil {
			index.Reviews = meta.Reviews
		}
	}
	runtime.AddCleanup(index, func(r *compiledsaga.Reader) { _ = r.Close() }, r)
	return index
}
func (a *app) compiledRelatedReviews(ctx context.Context) (*relatedReviewIndex, error) {
	// Do not put an uncompiled documentation shell onto a full Saga/source load.
	view, err := livingapp.OpenCachedView(ctx, a.root)
	if err != nil {
		return nil, err
	}
	var commits []string
	dependency, ok, dependencyErr := view.Lookup("$source-commits")
	view.Close()
	if dependencyErr != nil || !ok {
		return nil, fmt.Errorf("source dependencies unavailable")
	}
	if err := compiledsaga.UnmarshalRecord(dependency.Data, &commits); err != nil {
		return nil, err
	}
	head, ok := gitexec.ResolveCommit(ctx, a.sourceDir, "HEAD")
	if !ok {
		return nil, fmt.Errorf("source HEAD unavailable")
	}
	source := compiledsaga.SourceContext{Repository: a.sourceDir, Head: head}
	inputs, err := compiledsaga.Identify(ctx, a.root, source)
	if err != nil {
		return nil, err
	}
	proof := func() ([32]byte, error) {
		refs, err := exec.CommandContext(ctx, "git", "-C", inputs.Source.Repository, "for-each-ref", "--format=%(refname) %(objectname)").Output()
		if err != nil {
			return [32]byte{}, err
		}
		// Probe only the compact dependency list, rather than traversing Git's
		// object store. Fetching a previously missing pinned commit changes this
		// proof even when no branch/ref moves.
		command := exec.CommandContext(ctx, "git", "-C", inputs.Source.Repository, "cat-file", "--batch-check")
		command.Stdin = strings.NewReader(strings.Join(commits, "\n") + "\n")
		objects, err := command.Output()
		if err != nil {
			return [32]byte{}, err
		}
		return sha256.Sum256(append(refs, objects...)), nil
	}
	state, err := proof()
	if err != nil {
		return nil, err
	}
	inputs.Profile = fmt.Sprintf("server-related-v1;%x", state)
	cache, err := compiledsaga.DefaultCache()
	if err != nil {
		return nil, err
	}
	var built *relatedReviewIndex
	r, err := cache.Open(ctx, inputs, func(ctx context.Context) (compiledsaga.Model, error) {
		ctx, end := gitexec.BeginSnapshot(ctx)
		defer end()
		full := a.fullDocument(ctx)
		if full == nil {
			return compiledsaga.Model{}, fmt.Errorf("Saga unavailable")
		}
		records, err := a.sagaFiles(ctx).projectedRecords(full.Manifest.ID)
		if err != nil {
			return compiledsaga.Model{}, err
		}
		resolver, err := coderesolve.New(ctx, a.sourceDir)
		if err != nil {
			return compiledsaga.Model{}, err
		}
		defer resolver.Close()
		built = buildRelatedReviews(ctx, a.sourceDir, full, records, resolver, map[string][]string{})
		if built.incomplete {
			return compiledsaga.Model{}, fmt.Errorf("related-review compilation is provisional")
		}
		after, err := proof()
		if err != nil {
			return compiledsaga.Model{}, err
		}
		if after != state {
			return compiledsaga.Model{}, compiledsaga.ErrInputsChanged
		}
		var model compiledsaga.Model
		meta, err := compiledsaga.MarshalRecord(struct{ Reviews int }{built.Reviews})
		if err != nil {
			return model, err
		}
		model.Entities = append(model.Entities, compiledsaga.Entity{ID: "$meta", Kind: "metadata", Data: meta})
		for urn, rows := range built.byRecord {
			data, err := compiledsaga.MarshalRecord(rows)
			if err != nil {
				return model, err
			}
			model.Entities = append(model.Entities, compiledsaga.Entity{ID: urn, Kind: "related-reviews", Data: data})
		}
		return model, nil
	})
	if err != nil {
		return built, err
	}
	return mappedRelated(r), nil
}
