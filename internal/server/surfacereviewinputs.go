package server

import (
	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/reviewstate"
	"github.com/twentyideas/changesaga/internal/saga"
	"time"
)

// Fixed consumed records deliberately bypass authored serialization (which can
// omit synthesized IDs/private native fields). No source/root locators survive.
type reviewPageRecord struct {
	ID, Title      string
	PullRequest    *saga.PullRequest
	Frozen         bool
	Deck           *reviewPageDeck
	Comments       []reviewPageComment
	OpenLineCounts map[string]int
}
type reviewPageDeck struct {
	Title, Objective string
	Target           string
	Overview         *saga.DeckOverview
	Slides           []reviewPageSlide
}
type reviewPageSlide struct {
	ID, Target, Title, Section, MediaType string
	Front                                 []string
	Takeaway                              string
	Items                                 []reviewPageItem
	Visual                                []byte
	Diagram                               []byte
}
type reviewPageItem struct {
	Documentation                                             *saga.DocumentationLink
	Selections                                                int
	CodePaths                                                 []string
	HasCode                                                   bool
	ID, Target, Kind, Label, Description, About, Body, Record string
	Selector                                                  saga.LandmarkSelector
	Hotspot                                                   *saga.LandmarkRegion
	References                                                int
}

func captureReviewPageRecord(r *saga.Review) reviewPageRecord {
	out := reviewPageRecord{ID: r.ID, Title: r.Title, PullRequest: r.PullRequest, Frozen: r.Merged != nil}
	threads := reviewstate.Threads(r.Comments)
	out.OpenLineCounts = openLineThreads(threads)
	for _, thread := range threads {
		if thread.Root.CodeLine != nil {
			continue
		}
		out.Comments = append(out.Comments, capturePageComment(thread.Root))
		for _, c := range thread.Replies {
			out.Comments = append(out.Comments, capturePageComment(c))
		}
	}
	if r.Deck != nil {
		out.Deck = &reviewPageDeck{Target: r.Deck.Target, Title: r.Deck.Title, Objective: r.Deck.Objective, Overview: r.Deck.Overview}
		for _, s := range r.Deck.Slides {
			slide := reviewPageSlide{ID: s.ID, Target: s.Target, Title: s.Title, Section: s.Section, MediaType: s.MediaType, Front: s.Front, Takeaway: s.Takeaway}
			for _, i := range s.Items {
				count := 0
				for _, f := range i.Code {
					count += len(f.References)
				}
				entry := reviewPageItem{ID: i.ID, Target: i.Target, Kind: i.Kind, Label: i.Label, Description: i.Description, About: i.About, Body: i.Body, Record: i.Record, Selector: i.Selector, Hotspot: i.Hotspot, References: count, Documentation: i.Documentation, Selections: len(i.Selections), HasCode: i.HasCode}
				seen := map[string]bool{}
				overviewUses := false
				if r.Deck.Overview != nil {
					for _, a := range r.Deck.Overview.Annotations {
						if (a.Slide == s.ID || a.Slide == s.Target) && (a.Item == "" || a.Item == i.ID || a.Item == i.Target) {
							overviewUses = true
						}
					}
				}
				entry.HasCode = overviewUses && i.HasCode
				for _, f := range i.Code {
					for _, ref := range f.References {
						if overviewUses && !seen[ref.Path] {
							entry.CodePaths = append(entry.CodePaths, ref.Path)
							seen[ref.Path] = true
						}
					}
				}
				slide.Items = append(slide.Items, entry)
			}
			out.Deck.Slides = append(out.Deck.Slides, slide)
		}
	}
	return out
}
func (r reviewPageRecord) native() *saga.Review {
	out := &saga.Review{ReviewManifest: saga.ReviewManifest{ID: r.ID, Title: r.Title, PullRequest: r.PullRequest}}
	if r.Frozen {
		out.Merged = &saga.ReviewMerge{}
	}
	for _, c := range r.Comments {
		out.Comments = append(out.Comments, c.native())
	}
	if r.Deck != nil {
		out.Deck = &saga.Deck{Target: r.Deck.Target, DeckManifest: saga.DeckManifest{Title: r.Deck.Title, Objective: r.Deck.Objective, Overview: r.Deck.Overview}}
		for _, s := range r.Deck.Slides {
			slide := &saga.Slide{Target: s.Target, SlideManifest: saga.SlideManifest{ID: s.ID, Title: s.Title, Section: s.Section, MediaType: s.MediaType, Front: s.Front, Takeaway: s.Takeaway}}
			for _, i := range s.Items {
				item := &saga.Item{Target: i.Target, ItemManifest: saga.ItemManifest{ID: i.ID, Kind: i.Kind, Label: i.Label, Description: i.Description, About: i.About, Body: i.Body, Record: i.Record, Selector: i.Selector, Hotspot: i.Hotspot, Documentation: i.Documentation}}
				item.HasCode = i.HasCode
				// These are the exact display paths consumed by native overview details;
				// evidence resolution remains solely in the typed item-diff owner.
				for _, path := range i.CodePaths {
					item.Code = append(item.Code, saga.CodeFile{References: []coderef.Reference{{Path: path}}})
				}
				slide.Items = append(slide.Items, item)
			}
			out.Deck.Slides = append(out.Deck.Slides, slide)
		}
	}
	return out
}

type reviewPageComment struct {
	ID, Target, ReplyTo, Body, State string
	Reviewer                         saga.ReviewerIdentity
	CreatedAt                        time.Time
}

func capturePageComment(c saga.ReviewComment) reviewPageComment {
	reviewer := c.Reviewer
	if reviewer.Kind != "ai" {
		reviewer = saga.ReviewerIdentity{Kind: reviewer.Kind}
	}
	return reviewPageComment{ID: c.ID, Target: c.Target, ReplyTo: c.ReplyTo, Body: c.Body, State: c.State, Reviewer: reviewer, CreatedAt: c.CreatedAt}
}
func (c reviewPageComment) native() saga.ReviewComment {
	return saga.ReviewComment{ID: c.ID, Target: c.Target, ReplyTo: c.ReplyTo, Body: c.Body, State: c.State, Reviewer: c.Reviewer, CreatedAt: c.CreatedAt}
}

type reviewPageMerge struct{ Landed string }
type reviewPageReport struct {
	ID, Title, Target, State string
	PullRequest              *saga.PullRequest
	Range                    *reviewstate.Range
	Merged                   *reviewPageMerge
	Slides                   []reviewstate.SlideReport
	Diagnostics              []string
	Coverage                 *reviewstate.Coverage
}

func pageReport(r reviewstate.Report) reviewPageReport {
	out := reviewPageReport{ID: r.ID, Title: r.Title, Target: r.Target, PullRequest: r.PullRequest, Range: r.Range, State: r.State, Slides: r.Slides, Diagnostics: r.Diagnostics, Coverage: r.Coverage}
	if r.Merged != nil {
		out.Merged = &reviewPageMerge{Landed: r.Merged.Landed}
	}
	return out
}
func (r reviewPageReport) native() reviewstate.Report {
	out := reviewstate.Report{ID: r.ID, Title: r.Title, Target: r.Target, PullRequest: r.PullRequest, Range: r.Range, State: r.State, Slides: r.Slides, Diagnostics: r.Diagnostics, Coverage: r.Coverage}
	if r.Merged != nil {
		out.Merged = &saga.ReviewMerge{Landed: r.Merged.Landed}
	}
	return out
}

type reviewPageRaw struct {
	SagaID, SagaTitle string
	Reviews           []reviewPageSummary
	Review            *reviewPageRecord
	Report            reviewPageReport
	Authors           map[string]string
	Plans             []planLink
	Checkpoint        *checkpointReviewView
	Comparing         bool
}
type reviewPageSummary struct {
	Report      reviewPageReport
	Matches     bool
	DetailsHref string
}
