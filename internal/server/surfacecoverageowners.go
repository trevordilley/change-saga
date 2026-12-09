package server

import (
	"context"
	"io"
	"strings"

	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

type capturedCoverageOwner struct {
	Target                               string
	ItemID                               string
	Title                                string
	ChapterID                            string
	ChapterTitle                         string
	ChapterTarget                        string
	ChapterHref                          string
	FragmentHref                         string
	DeckID                               string
	DeckTitle                            string
	DeckTarget                           string
	DeckHref                             string
	SlideID                              string
	SlideTitle                           string
	SlideTarget                          string
	SlideHref                            string
	SlideURL                             string
	SlideMediaType                       string
	FragmentID, FragmentTitle, MediaType string
	Body                                 []byte
	Paper                                bool
}
type capturedCoverageOwners struct {
	Provisional bool
	Catalog     gitdiff.Catalog
	Locations   []capturedCoverageOwner
	Terms       []capturedFileTerm
}

type capturedFileTerm struct{ SagaID, ID, Name, Location string }

func (p *CoverageSurfaceProducer) captureFileOwners(ctx context.Context, view CapturedViewContext, catalog gitdiff.Catalog, path string) (*capturedCoverageOwners, error) {

	if _, ok := catalogFile(catalog, path); !ok {
		return nil, &selectionError{status: 404, message: "changed file not found"}
	}
	locations := indexNarrativeFragments(p.Document)
	targets, err := p.native.catalogFileNarrativeOwnerTargets(p.Document, catalog, path, locations)
	if err != nil {
		return nil, err
	}
	owners := &capturedCoverageOwners{Catalog: catalog}
	owners.Catalog.Base, owners.Catalog.Head = catalog.BaseOID, catalog.HeadOID
	for _, location := range locations {
		if len(targets[location.target]) == 0 {
			continue
		}
		captured := capturedCoverageOwner{
			Target:         location.target,
			ItemID:         location.itemID,
			Title:          location.title,
			ChapterID:      location.chapterID,
			ChapterTitle:   location.chapterTitle,
			ChapterTarget:  location.chapterTarget,
			ChapterHref:    location.chapterHref,
			FragmentHref:   location.fragmentHref,
			DeckID:         location.deckID,
			DeckTitle:      location.deckTitle,
			DeckTarget:     location.deckTarget,
			DeckHref:       location.deckHref,
			SlideID:        location.slideID,
			SlideTitle:     location.slideTitle,
			SlideTarget:    location.slideTarget,
			SlideHref:      location.slideHref,
			SlideURL:       location.slideURL,
			SlideMediaType: location.slideMediaType,
		}
		if fragment := location.fragment; fragment != nil {
			captured.FragmentID, captured.FragmentTitle, captured.MediaType = fragment.ID, fragment.Title, fragment.MediaType
			captured.Paper = fragmentPaper(fragment)
			if location.slideTarget == "" && (strings.HasPrefix(fragment.MediaType, "text/") || fragment.MediaType == "image/svg+xml") {
				if file, err := openFragmentEntrypoint(fragment); err == nil {
					captured.Body, err = io.ReadAll(io.LimitReader(file, 64<<10))
					file.Close()
					if err != nil {
						captured.Body = nil
					}
				}
			}
		}
		owners.Locations = append(owners.Locations, captured)
	}
	resolver, _, close, err := (PinnedCodeSurfaceProducer{SourceRoot: p.native.sourceDir, Range: p.native.rng, AllowUnavailable: view.SagaGitSource.Commit == ""}).codeContext(ctx, view)
	if err != nil {
		return nil, err
	}
	defer close()
	vocabulary, err := requirements.Load(p.Document.Root, p.Document.Manifest.ID)
	if err != nil {
		owners.Provisional = true
		return owners, nil
	}
	if resolver == nil {
		owners.Provisional = true
		return owners, nil
	}
	for _, term := range vocabulary.Terms {
		if term.CurrentRevision == nil {
			continue
		}
	references:
		for _, reference := range term.CurrentRevision.Code {
			for _, commit := range []string{catalog.BaseOID, catalog.HeadOID} {
				if commit == "" {
					continue
				}
				at := resolver.Resolve(ctx, reference, commit)
				if at.Provisional {
					owners.Provisional = true
				}
				if at.Current() && at.Location.Path == path {
					owners.Terms = append(owners.Terms, capturedFileTerm{SagaID: vocabulary.SagaID, ID: term.Identity.ID, Name: term.CurrentRevision.Name, Location: at.Location.String()})
					break references
				}
			}
		}
	}
	return owners, ctx.Err()
}
func (c capturedCoverageOwners) project() fileOwnersView {
	var locations []narrativeLocation
	owned := map[string][]string{}
	excerpts := map[*saga.Fragment]string{}
	papers := map[*saga.Fragment]bool{}
	for _, captured := range c.Locations {
		location := narrativeLocation{
			target:         captured.Target,
			itemID:         captured.ItemID,
			title:          captured.Title,
			chapterID:      captured.ChapterID,
			chapterTitle:   captured.ChapterTitle,
			chapterTarget:  captured.ChapterTarget,
			chapterHref:    captured.ChapterHref,
			fragmentHref:   captured.FragmentHref,
			deckID:         captured.DeckID,
			deckTitle:      captured.DeckTitle,
			deckTarget:     captured.DeckTarget,
			deckHref:       captured.DeckHref,
			slideID:        captured.SlideID,
			slideTitle:     captured.SlideTitle,
			slideTarget:    captured.SlideTarget,
			slideHref:      captured.SlideHref,
			slideURL:       captured.SlideURL,
			slideMediaType: captured.SlideMediaType,
		}
		fragment := &saga.Fragment{ID: captured.FragmentID, Title: captured.FragmentTitle, MediaType: captured.MediaType}
		location.fragment = fragment
		excerpt := firstNonEmptyString(fragment.Title, fragment.ID)
		if captured.Body != nil {
			excerpt = fragmentExcerptBytes(fragment, captured.Body)
		}
		excerpts[fragment], papers[fragment] = excerpt, captured.Paper
		locations = append(locations, location)
		owned[location.target] = []string{location.target}
	}
	groups := makeRelatedSagaViewsForTargetsWithContent(locations, owned, func(f *saga.Fragment) string { return excerpts[f] }, func(f *saga.Fragment) bool { return papers[f] })
	var terms []fileTermView
	for _, term := range c.Terms {
		target, _ := requirements.TermURN(term.SagaID, term.ID)
		terms = append(terms, fileTermView{Name: term.Name, Href: termHref(term.ID), Target: target, Location: term.Location})
	}
	return fileOwnersView{Groups: groups, RelatedEmpty: "Nothing in the story explains this file yet.", Terms: terms}
}
