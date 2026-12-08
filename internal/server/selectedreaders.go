package server

import (
	"path/filepath"

	"github.com/twentyideas/changesaga/internal/changeview"
	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/saga"
)

// HistoryOptions retains the original object source and selected Saga path.
// Use with selected.SagaRoot inside the capture callback only.
func (selected SelectedSnapshot) HistoryOptions(document *saga.Saga) changeview.HistoryOptions {
	source := selected.View.SagaGitSource
	location := changeview.Location{Repo: source.Repository, Path: source.SagaPath}
	ranges := make(map[string]changeview.HistoryRange, len(selected.View.ReviewRanges))
	for _, rng := range selected.View.ReviewRanges {
		ranges[rng.ID] = changeview.HistoryRange{Base: rng.Base, Head: rng.Head}
	}
	openRoot := ""
	if selected.View.SagaLocation.Repo != "" && selected.View.SagaLocation.Path != "" {
		openRoot = filepath.Join(selected.View.SagaLocation.Repo, filepath.FromSlash(selected.View.SagaLocation.Path))
	}
	return changeview.HistoryOptions{Document: document, OpenRoot: openRoot, Location: &location, SagaHead: source.Commit, SourceRepository: selected.View.OriginalSourceRepository, ReviewRanges: ranges}
}

// ComparisonOptions pairs selected source files with retained original Saga and
// source history. Pass the capture callback context to changeview.Open so native
// comparison readers keep the original Git settings and selected source index.
func (selected SelectedSnapshot) ComparisonOptions(document *saga.Saga, changes gitdiff.ChangeSet, report coverage.Report) changeview.OpenOptions {
	history := selected.HistoryOptions(document)
	return changeview.OpenOptions{SagaRoot: selected.SagaRoot, Document: document, Checkout: selected.SourceRoot, Changes: changes, Report: report, Resolver: selected.View.CodeResolver, Location: history.Location, SagaHead: history.SagaHead, SourceRepository: history.SourceRepository}
}
