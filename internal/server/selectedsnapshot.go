package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/twentyideas/changesaga/internal/changeview"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/sagalineage"

	"github.com/twentyideas/changesaga/internal/prepdiag"
)

// SelectedRange is an explicit source comparison. Exact preserves saved review
// bounds; otherwise Base is a branch tip and capture computes its merge-base.
// There is deliberately no implicit HEAD and no missing-pin fallback.
type SelectedRange struct {
	ID, Base, Head string
	Exact          bool
}

type CapturedRange struct {
	ID, Base, Head     string
	AttributesIdentity string
}

// SnapshotSelection contains original locators and declared namespaces, never
// materialized paths. Repository namespaces are supplied, not inferred from a
// checkout or normalized into a new cursor protocol.
type SnapshotSelection struct {
	SagaRoot, SagaRevision                     string
	Repository                                 fragmentcache.Namespace
	SourceRepository                           string
	SourceNamespace                            fragmentcache.Namespace
	SourceRevision                             string
	Comparison                                 *SelectedRange
	ReviewRanges                               []SelectedRange
	RequiredSagaCommits, RequiredSourceCommits []string
}

// SelectedSnapshot's paths and resolvers are borrowed only for the callback.
// Producers must describe, enumerate and prepare there, retaining owned values
// and bytes only. The original object resolver is separate from the committed
// source worktree used by native diffs/attributes and prototype file reads.
// Native Git readers use the callback context and SourceRoot together: that
// context binds original Git settings/history to the selected files and index.
type SelectedSnapshot struct {
	View                 CapturedViewContext
	SagaRoot, SourceRoot string
	inputs               *selectedInputs
}

// ReadSelectedSnapshot resolves selection before creating any temporary tree.
// ReadSnapshot alone owns moved-Saga extraction. We own only the detached source
// worktree and object resolver, and release them even on cancellation/failure.
func ReadSelectedSnapshot(ctx context.Context, selection SnapshotSelection, visit func(context.Context, SelectedSnapshot) error) (err error) {
	defer func() { err = errors.Join(err, ctx.Err()) }()
	if err := ctx.Err(); err != nil {
		return err
	}
	if visit == nil {
		return fmt.Errorf("selected snapshot requires a callback")
	}
	if err := selection.Repository.Validate(); err != nil {
		return err
	}
	root, err := filepath.Abs(selection.SagaRoot)
	if err != nil {
		return err
	}
	location, err := changeview.Locate(ctx, root)
	if err != nil {
		return err
	}
	resolve := selectedCommitResolver(ctx)
	sagaOID, err := resolve(location.Repo, selection.SagaRevision, "Saga selection")
	if err != nil {
		return err
	}
	selectedPath, exists := sagalineage.Of(ctx, location.Repo, location.Path).PathAt(ctx, location.Repo, sagaOID)
	if !exists {
		return fmt.Errorf("Saga %s is absent at selected commit %s", location.Path, sagaOID)
	}
	// Read selection metadata from the object, before extraction and without ever
	// consulting dirty manifests or cursors in the owning checkout.
	data, err := selectedGit(ctx, location.Repo, "show", sagaOID+":"+path.Join(selectedPath, "saga.json"))
	if err != nil {
		return err
	}
	var manifest saga.Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return err
	}
	view := CapturedViewContext{
		Owner:                  fragmentcache.CacheOwner{SagaRoot: root},
		OriginalSagaRepository: location.Repo, SagaLocation: location,
		SagaGitSource: currentrecord.GitSource{Repository: location.Repo, SagaPath: selectedPath, Commit: sagaOID},
		Snapshot: fragmentcache.SnapshotContext{Version: fragmentcache.IdentityVersion,
			Repository: selection.Repository, SagaID: manifest.ID, SagaPath: selectedPath,
			Snapshot:   fragmentcache.SnapshotIdentity{Kind: fragmentcache.CommittedSnapshot, Commit: sagaOID},
			Comparison: fragmentcache.Comparison{Kind: fragmentcache.NoComparison}, Renderer: narrativeRenderer()},
	}
	sourceRepo := selection.SourceRepository
	if sourceRepo == "" {
		sourceRepo = location.Repo
	}
	// Locate the original source before allocating a worktree; never compare a
	// source worktree path to an extracted Saga path to decide repository identity.
	sourceLocation, err := changeview.Locate(ctx, sourceRepo)
	if err != nil {
		return fmt.Errorf("selected source repository %s is unavailable: %w", sourceRepo, err)
	}
	sourceRepo = sourceLocation.Repo
	sameRepo := changeview.SameRepository(ctx, location.Repo, sourceRepo)
	sourceRef := selection.SourceRevision
	if sourceRef == "" && sameRepo {
		sourceRef = sagaOID
	}
	if sourceRef == "" {
		cursorData, readErr := selectedGit(ctx, location.Repo, "show", sagaOID+":"+path.Join(selectedPath, saga.CursorName))
		var cursor saga.Cursor
		if readErr != nil || json.Unmarshal(cursorData, &cursor) != nil || saga.ValidateCursor(cursor) != nil {
			return fmt.Errorf("separate source repository %s needs an explicit source revision or a valid cursor at Saga %s", sourceRepo, sagaOID)
		}
		sourceRef = cursor.Commit
	}
	sourceOID, err := resolve(sourceRepo, sourceRef, "source selection")
	if err != nil {
		return err
	}
	sourceNamespace := selection.SourceNamespace
	if sourceNamespace.ID == "" && sameRepo {
		sourceNamespace = selection.Repository
	}
	if err := sourceNamespace.Validate(); err != nil {
		return fmt.Errorf("source namespace: %w", err)
	}
	view.OriginalSourceRepository, view.SourceCommit = sourceRepo, sourceOID
	view.Snapshot.Source = &fragmentcache.SourceContext{Repository: sourceNamespace, Snapshot: fragmentcache.SnapshotIdentity{Kind: fragmentcache.CommittedSnapshot, Commit: sourceOID}}
	if selection.Comparison != nil {
		comparison, err := captureRange(ctx, sourceRepo, *selection.Comparison, resolve)
		if err != nil {
			return err
		}
		view.Snapshot.Comparison = fragmentcache.Comparison{Kind: fragmentcache.CommittedComparison, Base: comparison.Base, Head: comparison.Head}
	}
	for _, requested := range selection.ReviewRanges {
		captured, err := captureRange(ctx, sourceRepo, requested, resolve)
		if err != nil {
			return err
		}
		view.ReviewRanges = append(view.ReviewRanges, captured)
	}
	var missing []error
	for _, group := range []struct {
		repo    string
		commits []string
	}{{location.Repo, selection.RequiredSagaCommits}, {sourceRepo, selection.RequiredSourceCommits}} {
		for _, commit := range group.commits {
			if !validSelectedOID(commit) {
				missing = append(missing, fmt.Errorf("required pin %q in %s must name a full commit OID", commit, group.repo))
				continue
			}
			if _, err := resolve(group.repo, commit, "required pin"); err != nil {
				missing = append(missing, err)
			}
		}
	}
	if err := errors.Join(missing...); err != nil {
		return err
	}
	if err := view.Snapshot.Validate(); err != nil {
		return err
	}
	resolver, err := coderesolve.New(ctx, sourceRepo)
	if err != nil {
		return err
	}
	defer resolver.Close()
	view.CodeResolver = resolver
	parent, err := os.MkdirTemp("", "change-saga-source-")
	if err != nil {
		return err
	}
	sourceRoot := filepath.Join(parent, "tree")
	registered := false
	defer func() {
		// Cancellation must not prevent Git from unregistering its worktree. Do not
		// prune unrelated worktrees, switch a branch, or remove any authored path.
		cleanup, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if registered {
			_, removeErr := selectedGit(cleanup, sourceRepo, "worktree", "remove", "--force", sourceRoot)
			if removeErr != nil {
				err = errors.Join(err, fmt.Errorf("remove selected source worktree: %w", removeErr))
			}
		}
		err = errors.Join(err, os.RemoveAll(parent))
	}()
	var readCtx context.Context
	var end func()
	if publicationSnapshot(ctx) {
		readCtx, end, err = gitexec.BeginCommittedReadTree(ctx, sourceRepo, sourceRoot, sourceOID)
	} else {
		_, addErr := selectedGit(ctx, sourceRepo, "-c", "core.hooksPath="+os.DevNull, "worktree", "add", "--detach", sourceRoot, sourceOID)
		registered = addErr == nil
		if addErr != nil {
			// Git can finish registration before checkout fails or is canceled. Its
			// own .git file is the registration milestone in this newly allocated tree.
			// A failure before that point needs only parent-directory cleanup.
			if info, statErr := os.Lstat(filepath.Join(sourceRoot, ".git")); statErr == nil && info.Mode().IsRegular() {
				registered = true
			}
			return addErr
		}
		// Give temporary-tree Git readers their own session, closed before worktree
		// removal (also required on platforms that keep child working directories open).
		readCtx, end, err = gitexec.BeginReadTree(ctx, sourceRepo, sourceRoot)
	}
	if err != nil {
		return err
	}
	ctx = readCtx
	defer end()
	if publicationSnapshot(ctx) && !sameRepo {
		var closeSaga func()
		ctx, closeSaga, err = gitexec.BeginCommittedReadTree(ctx, location.Repo, filepath.Join(parent, "saga-tree"), sagaOID)
		if err != nil {
			return err
		}
		defer closeSaga()
	}
	ctx, closePaths := gitdiff.BeginComparisonPathCapture(ctx, sourceRoot)
	defer closePaths()
	if publicationSnapshot(ctx) {
		view.SagaGitSource = view.SagaGitSource.WithReadContext(ctx)
	}
	comparison := view.Snapshot.Comparison
	from, to := sourceOID, sourceOID
	if comparison.Kind == fragmentcache.CommittedComparison {
		from, to = comparison.Base, comparison.Head
	}
	pairs := []gitdiff.ComparisonPair{{From: from, To: to}}
	for _, rng := range view.ReviewRanges {
		pairs = append(pairs, gitdiff.ComparisonPair{From: rng.Base, To: rng.Head})
	}
	identities, err := gitdiff.ComparisonIdentities(ctx, sourceRoot, pairs)
	if err != nil {
		return err
	}
	view.AttributesIdentity = identities[0]
	view.Snapshot.Source.ComparisonIdentity = view.AttributesIdentity
	for index := range view.ReviewRanges {
		view.ReviewRanges[index].AttributesIdentity = identities[index+1]
	}
	readRoot := root
	if publicationSnapshot(ctx) {
		// The selected path was resolved before opening the fixed Git view.
		// Do not rediscover a newer checkout's move from this older job's HEAD.
		readRoot = filepath.Join(location.Repo, filepath.FromSlash(selectedPath))
	}
	return changeview.ReadSnapshot(ctx, readRoot, changeview.SagaSide{Source: changeview.SideGit, Commit: sagaOID}, func(sagaRoot string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		snapshot := SelectedSnapshot{View: view, SagaRoot: sagaRoot, SourceRoot: sourceRoot}
		if publicationSnapshot(ctx) {
			snapshot.inputs = &selectedInputs{}
		}
		visitErr := visit(ctx, snapshot)
		if visitErr != nil || ctx.Err() != nil {
			return errors.Join(visitErr, ctx.Err())
		}
		return snapshot.ValidateSourceInputs(ctx)
	})
}

func validSelectedOID(value string) bool {
	return (fragmentcache.SnapshotIdentity{Kind: fragmentcache.CommittedSnapshot, Commit: value}).Validate() == nil
}

func selectedCommit(ctx context.Context, repo, ref, label string) (string, error) {
	if ref == "" {
		return "", fmt.Errorf("%s requires an explicit revision in %s", label, repo)
	}
	data, err := selectedGit(ctx, repo, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("%s %q is unavailable in %s; fetch the exact required commit: %w", label, ref, repo, err)
	}
	oid := strings.TrimSpace(string(data))
	if !validSelectedOID(oid) {
		return "", fmt.Errorf("%s did not resolve to a full commit OID", label)
	}
	return oid, nil
}

func selectedGit(ctx context.Context, repo string, args ...string) ([]byte, error) {
	command := gitexec.CommandContext(ctx, append([]string{"-C", repo}, args...)...)
	data, err := command.Output()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if failure, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("git %s in %s: %s", strings.Join(args, " "), repo, strings.TrimSpace(string(failure.Stderr)))
		}
		return nil, err
	}
	return data, nil
}

func captureRange(ctx context.Context, repo string, requested SelectedRange, resolve func(string, string, string) (string, error)) (CapturedRange, error) {
	base, err := resolve(repo, requested.Base, "comparison "+requested.ID+" base")
	if err != nil {
		return CapturedRange{}, err
	}
	head, err := resolve(repo, requested.Head, "comparison "+requested.ID+" head")
	if err != nil {
		return CapturedRange{}, err
	}
	if !requested.Exact {
		data, err := selectedGit(ctx, repo, "merge-base", base, head)
		if err != nil {
			return CapturedRange{}, err
		}
		base = strings.TrimSpace(string(data))
	}
	return CapturedRange{ID: requested.ID, Base: base, Head: head}, nil
}

// PrepareSelectedSurfaces is a finite catalog visit, not an export packager or
// dependency scheduler. The factory and every native preparation run inside the
// capture lifetime. Completed results warm the ordinary original-owner store.
func PrepareSelectedSurfaces(ctx context.Context, selection SnapshotSelection, factory func(context.Context, SelectedSnapshot) (SurfaceProducer, ReadSurfaceCatalog, error), yield func(CatalogSurface, PrepareResult) error) error {
	return ReadSelectedSnapshot(ctx, selection, func(ctx context.Context, snapshot SelectedSnapshot) error {
		if factory == nil || yield == nil {
			return fmt.Errorf("selected preparation requires a producer factory and result callback")
		}
		producer, catalog, err := factory(ctx, snapshot)
		if err != nil {
			return err
		}
		if catalog == nil {
			return fmt.Errorf("selected preparation requires a catalog")
		}
		cache, err := fragmentcache.Default(snapshot.View.Owner)
		if err != nil {
			return err
		}
		preparer := SurfacePreparer{Producer: producer, Store: cache, ValidateContext: snapshot.ValidateSourceInputs}
		key, err := snapshot.View.Snapshot.Key()
		if err != nil {
			return err
		}
		return catalog.EnumerateReadSurfaces(ctx, snapshot.View, func(surface CatalogSurface) error {
			spec, err := preparer.DescribeSurface(ctx, snapshot.View, surface.Request)
			if err != nil {
				return err
			}
			result, err := preparer.PrepareSurface(ctx, spec)
			if err != nil {
				return err
			}
			result, err = preparer.EnsurePersist(ctx, key, result)
			if err != nil {
				return err
			}
			// A completed result must not carry a readiness closure borrowing paths.
			result.Readiness = nil
			return yield(surface, result)
		})
	})
}

// Each distinct requested ref is resolved only once, including a ref reused by
// source selection, comparison and saved review bounds.
func selectedCommitResolver(ctx context.Context) func(string, string, string) (string, error) {
	commits := map[[2]string]string{}
	return func(repo, ref, label string) (string, error) {
		key := [2]string{repo, ref}
		if commit, ok := commits[key]; ok {
			return commit, nil
		}
		commit, err := selectedCommit(ctx, repo, ref, label)
		if err == nil {
			commits[key] = commit
			commits[[2]string{repo, commit}] = commit
		}
		return commit, err
	}
}

// ValidateSourceInputs rejects a changed effective environment rather than
// attributing newly computed native results to the earlier captured context.
// OIDs stay fixed; this checks the external attributes/config Git consumes.
func (snapshot SelectedSnapshot) ValidateSourceInputs(ctx context.Context) error {
	if gitexec.IsCommittedReadTree(ctx, snapshot.SourceRoot) {
		return ctx.Err()
	}
	ctx, diagEnd := prepdiag.Span(ctx, "input_validation", "")
	defer diagEnd()
	prepdiag.Count(ctx, "validation_ranges", int64(1+len(snapshot.View.ReviewRanges)))
	from, to := snapshot.View.SourceCommit, snapshot.View.SourceCommit
	if comparison := snapshot.View.Snapshot.Comparison; comparison.Kind == fragmentcache.CommittedComparison {
		from, to = comparison.Base, comparison.Head
	}
	pairs := []gitdiff.ComparisonPair{{From: from, To: to}}
	for _, rng := range snapshot.View.ReviewRanges {
		pairs = append(pairs, gitdiff.ComparisonPair{From: rng.Base, To: rng.Head})
	}
	identities, err := gitdiff.ComparisonIdentities(ctx, snapshot.SourceRoot, pairs)
	if err != nil {
		return err
	}
	if identities[0] != snapshot.View.AttributesIdentity {
		return fmt.Errorf("source comparison inputs changed during selected preparation; retry capture")
	}
	for i, rng := range snapshot.View.ReviewRanges {
		if identities[i+1] != rng.AttributesIdentity {
			return fmt.Errorf("review %s comparison inputs changed during selected preparation; retry capture", rng.ID)
		}
	}

	return nil
}

// Freeze the opening selection and each independent saved native review range.
// Shared server work and strict export use this same exact selection factor.
func resolveSelectedNativeSelection(ctx context.Context, selection SnapshotSelection) (SnapshotSelection, error) {
	opening := selection
	if opening.Comparison != nil && opening.Comparison.Head == "" {
		opening.Comparison = nil
	}
	var resolved SnapshotSelection
	err := ReadSelectedSnapshot(ctx, opening, func(ctx context.Context, selected SelectedSnapshot) error {
		var err error
		resolved, err = resolveNativeSelectionInSnapshot(ctx, selection, selected)
		return err
	})
	return resolved, err
}

// Resolve saved ranges and capture native inputs while the same committed
// source view and Saga extraction remain open. No second checkout is needed.
func readResolvedPublicationSnapshot(ctx context.Context, selection SnapshotSelection, visit func(context.Context, SelectedSnapshot) error) error {
	opening := selection
	if opening.Comparison != nil && opening.Comparison.Head == "" {
		opening.Comparison = nil
	}
	return ReadPublicationSnapshot(ctx, opening, func(ctx context.Context, selected SelectedSnapshot) error {
		resolved, err := resolveNativeSelectionInSnapshot(ctx, selection, selected)
		if err != nil {
			return err
		}
		source := selected.View.SourceCommit
		pairs := []gitdiff.ComparisonPair{{From: source, To: source}}
		if c := resolved.Comparison; c != nil {
			selected.View.Snapshot.Comparison = fragmentcache.Comparison{Kind: fragmentcache.CommittedComparison, Base: c.Base, Head: c.Head}
			pairs[0] = gitdiff.ComparisonPair{From: c.Base, To: c.Head}
		}
		selected.View.ReviewRanges = nil
		for _, r := range resolved.ReviewRanges {
			selected.View.ReviewRanges = append(selected.View.ReviewRanges, CapturedRange{ID: r.ID, Base: r.Base, Head: r.Head})
			pairs = append(pairs, gitdiff.ComparisonPair{From: r.Base, To: r.Head})
		}
		identities, err := gitdiff.ComparisonIdentities(ctx, selected.SourceRoot, pairs)
		if err != nil {
			return err
		}
		selected.View.AttributesIdentity = identities[0]
		selected.View.Snapshot.Source.ComparisonIdentity = identities[0]
		for i := range selected.View.ReviewRanges {
			selected.View.ReviewRanges[i].AttributesIdentity = identities[i+1]
		}
		gitexec.SealCommittedPolicyScope(ctx)
		return visit(ctx, selected)
	})
}

func resolveNativeSelectionInSnapshot(ctx context.Context, selection SnapshotSelection, selected SelectedSnapshot) (SnapshotSelection, error) {
	ctx, end := prepdiag.Span(ctx, "range_resolution", "")
	defer end()
	requestedComparison := selection.Comparison
	doc, validation, err := selected.loadNarrative(ctx)
	if err != nil {
		return selection, err
	}
	if !validation.Valid {
		return selection, fmt.Errorf("invalid selected narrative")
	}
	selection.SagaRevision = selected.View.SagaGitSource.Commit
	selection.SourceRevision = selected.View.SourceCommit
	if c := selected.View.Snapshot.Comparison; c.Kind == fragmentcache.CommittedComparison {
		selection.Comparison = &SelectedRange{Base: c.Base, Head: c.Head, Exact: true}
	}
	if requestedComparison != nil && requestedComparison.Head == "" {
		requested := *requestedComparison
		requested.Head = selected.View.SourceCommit
		captured, err := captureRange(ctx, selected.SourceRoot, requested, selectedCommitResolver(ctx))
		if err != nil {
			return selection, err
		}
		selection.Comparison = &SelectedRange{Base: captured.Base, Head: captured.Head, Exact: true}
	}
	provided := map[string]SelectedRange{}
	for _, value := range selection.ReviewRanges {
		provided[value.ID] = value
	}
	selection.ReviewRanges = nil
	for _, review := range doc.Reviews {
		if requested, ok := provided[review.ID]; ok {
			for _, captured := range selected.View.ReviewRanges {
				if captured.ID == requested.ID {
					selection.ReviewRanges = append(selection.ReviewRanges, SelectedRange{ID: captured.ID, Base: captured.Base, Head: captured.Head, Exact: true})
				}
			}
			delete(provided, review.ID)
			continue
		}
		rng, err := reviewstate.ResolveRange(ctx, selected.SourceRoot, review)
		if err != nil {
			return selection, fmt.Errorf("required review %s: %w", review.ID, err)
		}
		selection.ReviewRanges = append(selection.ReviewRanges, SelectedRange{ID: review.ID, Base: rng.BaseOID, Head: rng.HeadOID, Exact: true})
	}
	if len(provided) > 0 {
		return selection, fmt.Errorf("review range supplied for a review absent from selected Saga")
	}
	return selection, ctx.Err()
}

type publicationSnapshotKey struct{}

func publicationSnapshot(ctx context.Context) bool {
	v, _ := ctx.Value(publicationSnapshotKey{}).(bool)
	return v
}

// ReadPublicationSnapshot seals an immutable rendering job. Ordinary live and
// export snapshot readers keep their existing native-environment semantics.
func ReadPublicationSnapshot(ctx context.Context, selection SnapshotSelection, visit func(context.Context, SelectedSnapshot) error) error {
	ctx, closePolicy := gitexec.BeginCommittedPolicyScope(ctx)
	defer closePolicy()
	ctx = context.WithValue(fragmentcache.WithDisposableWrites(ctx), publicationSnapshotKey{}, true)
	return ReadSelectedSnapshot(ctx, selection, visit)
}
