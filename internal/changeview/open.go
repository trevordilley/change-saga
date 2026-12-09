package changeview

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// OpenOptions is a Saga opened to compare one change.
type OpenOptions struct {
	SagaRoot string
	Document *saga.Saga
	// Checkout is the code repository checkout the comparison was read from.
	Checkout string
	Changes  gitdiff.ChangeSet
	Report   coverage.Report
	Resolver coverage.Resolver
	// Location is the original Saga repository and its path at SagaHead.
	// Retained reads require both; SagaRoot remains the selected authored tree.
	Location *Location
	SagaHead string
	// SourceRepository is the original source object database. Checkout remains
	// the selected file/attribute tree, paired with its callback context.
	SourceRepository string
	// InventoryChecks opts into raw capture; nil preserves native validation.
	InventoryChecks *[]requirements.InventoryVisualInputs
}

// Open derives the layers of a comparison. It decides which Saga snapshots to
// compare: when the Saga lives in the code repository, the Saga at the
// merge-base and the Saga at head (the working tree when head is the commit
// checked out, so uncommitted authoring shows). A companion Saga is read at
// the Saga commits whose sync cursor matched each side.
func Open(ctx context.Context, options OpenOptions) (Layers, *Inventory, error) {
	var location Location
	var locateErr error
	if options.Location != nil || options.SagaHead != "" {
		if options.Location == nil {
			return Layers{}, nil, fmt.Errorf("selected comparison requires original Saga location")
		}
		var err error
		location, err = retainLocation(ctx, *options.Location, options.SagaHead)
		if err != nil {
			return Layers{}, nil, err
		}
	} else {
		location, locateErr = Locate(ctx, options.SagaRoot)
	}
	sourceRepo := firstNonEmpty(options.SourceRepository, options.Checkout)
	if options.SagaHead != "" {
		if _, _, ok := gitexec.GitDirs(ctx, sourceRepo); !ok {
			return Layers{}, nil, fmt.Errorf("original source repository %s is unavailable", sourceRepo)
		}
	}
	compute := Options{
		SagaRoot: options.SagaRoot, Document: options.Document, Changes: options.Changes,
		Report: options.Report, Resolver: options.Resolver, Location: location, Checkout: options.Checkout, SourceRepository: sourceRepo, SagaHead: options.SagaHead, InventoryChecks: options.InventoryChecks,
	}
	var diagnostics []Diagnostic
	switch {
	case locateErr != nil:
		diagnostics = append(diagnostics, Diagnostic{Code: "saga_history_unavailable", Message: locateErr.Error() + "; every record is treated as added"})
	case SameRepository(ctx, location.Repo, sourceRepo):
		compute.Base = options.Changes.BaseOID
		if options.SagaHead != "" {
			compute.Head = options.SagaHead
		} else if checkedOut, _ := revParse(ctx, location.Repo, "HEAD"); checkedOut != options.Changes.HeadOID {
			compute.Head = options.Changes.HeadOID
		}
	default:
		sides, err := companionSides(ctx, location, sourceRepo, options.Changes)
		if err != nil {
			return Layers{}, nil, err
		}
		compute.Base, compute.Head, diagnostics = sides.base, sides.head, sides.diagnostics
		compute.Companion = true
	}
	layers, inventory, err := Compute(ctx, compute)
	if err != nil {
		return Layers{}, nil, err
	}
	layers.Diagnostics = append(diagnostics, layers.Diagnostics...)
	return layers, inventory, nil
}

// SameRepository compares original object database identities, including linked
// worktrees. Checkout placement and declared repository URIs are not identities.
func SameRepository(ctx context.Context, sagaRepo, checkout string) bool {
	_, sagaCommon, sagaOK := gitexec.GitDirs(ctx, sagaRepo)
	_, codeCommon, codeOK := gitexec.GitDirs(ctx, checkout)
	if !sagaOK || !codeOK {
		return false
	}
	canonical := func(value string) string {
		if resolved, err := filepath.EvalSymlinks(value); err == nil {
			value = resolved
		}
		return filepath.Clean(value)
	}
	return canonical(sagaCommon) == canonical(codeCommon)
}

func retainLocation(ctx context.Context, location Location, head string) (Location, error) {
	if !gitexec.IsObjectName(head) {
		return Location{}, fmt.Errorf("selected Saga history requires a full commit OID")
	}
	if location.Repo == "" || location.Path == "" || location.Path == "." {
		return Location{}, fmt.Errorf("selected Saga history requires original repository and Saga path")
	}
	resolved, err := revParse(ctx, location.Repo, head)
	if err != nil {
		return Location{}, fmt.Errorf("selected Saga history %s in %s is unavailable: %w", head, location.Repo, err)
	}
	location.historyHead = resolved
	if _, err := gitexec.Output(ctx, "-C", location.Repo, "cat-file", "-e", resolved+":"+location.Path+"/saga.json"); err != nil {
		return Location{}, fmt.Errorf("selected Saga path %s at %s is unavailable: %w", location.Path, resolved, err)
	}
	return location, nil
}

func revParse(ctx context.Context, repo, revision string) (string, error) {
	if commit, ok := gitexec.ResolveCommit(ctx, repo, revision); ok {
		return commit, nil
	}
	output, err := gitexec.Output(ctx, "-C", repo, "rev-parse", "--verify", "--quiet", revision+"^{commit}")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}
