package server

import (
	"encoding/json"
	"time"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/deprecationview"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/requirements"
)

// Fingerprint only metadata the native templates consume. OwnedInputs retains
// the fuller read receipt for selection/dependency discovery and rehashing;
// schema stamps, request IDs, extraction roots and unrelated records are absent.
// Evidence matching reuses the native exact-range algorithm, never a projection.
func (i deprecationReadInputs) canonicalSurfaceInputs() ([]fragmentcache.InputValue, error) {
	type summaryDefinition struct {
		Scope, Reason             string
		Target, Element, Revision string
	}
	type summary struct {
		ID          string
		Unique      bool
		State       requirements.DeprecationState
		Definitions []summaryDefinition
	}
	type health struct{ Status, Reason string }
	type evidence struct {
		Role, Owner, Record, Digest string
		Location                    coderef.Location
		State                       coderesolve.State
		Reason, Match               string
		Provisional                 bool
	}
	type assertion struct {
		Revision, Scope, Reason, Target, Element, PinRevision, ContentDigest string
		CreatedAt                                                            time.Time
		Replacement, ReplacementElement, Warning                             string
		TargetHealth                                                         health
		ReplacementHealth                                                    *health
		Evidence                                                             []evidence
	}
	type story struct {
		To, Rationale, Status, Lifecycle string
		Reasons                          []string
	}
	type record struct {
		State, LifecycleReason string
		Assertions             []assertion
		Stories                []story
	}
	var summaries []summary
	for _, row := range i.Definitions {
		s := summary{ID: row.Identity.ID, Unique: row.CurrentRevision != nil && row.CurrentLifecycle != nil}
		if s.Unique {
			s.State = row.CurrentLifecycle.State
		}
		for _, rev := range deprecationDefinitionHeads(row.native(), i.SagaID) {
			s.Definitions = append(s.Definitions, summaryDefinition{rev.Scope, rev.Reason, rev.Target.Target, rev.Target.Element, rev.Target.Revision})
		}
		summaries = append(summaries, s)
	}
	var matchingIDs []string
	if i.Code && !i.Full {
		matchingIDs = deprecationview.SelectedIDs(i.Facts)
	}
	var records []record
	truncated := false
	// Compact code summaries consume matching identity only; expanded health and
	// evidence facts remain available for detail capture and expected checks.
	if i.Full {
		selected := map[string]bool{}
		ids := deprecationview.SelectedIDs(i.Facts)
		truncated = len(ids) > 100
		for _, id := range ids {
			selected[id] = true
		}
		for _, row := range i.Facts.Records {
			if len(records) >= 100 {
				break
			}
			if !selected[row.Identity.ID] {
				continue
			}
			r := record{State: row.State}
			if row.CurrentLifecycle != nil {
				r.LifecycleReason = row.CurrentLifecycle.Reason
			}
			for _, raw := range row.Assertions {
				d := raw.Definition
				a := assertion{Revision: raw.Revision, Scope: d.Scope, Reason: d.Reason, Target: d.Target.Target, Element: d.Target.Element, PinRevision: d.Target.Revision, ContentDigest: d.Target.ContentDigest, CreatedAt: d.CreatedAt, Warning: raw.RelatedCodeWarning, TargetHealth: health{raw.TargetHealth.Status, raw.TargetHealth.Reason}}
				if d.Replacement != nil {
					a.Replacement = d.Replacement.Target
					a.ReplacementElement = d.Replacement.Element
				}
				if raw.ReplacementHealth != nil {
					a.ReplacementHealth = &health{raw.ReplacementHealth.Status, raw.ReplacementHealth.Reason}
				}
				for _, c := range raw.Code {
					e := evidence{Role: c.Role, Owner: c.Owner, Record: c.Record, Digest: c.Reference.Digest, Location: c.Reference.Location(), State: c.Resolution.State, Reason: c.Resolution.Reason, Provisional: c.Provisional}
					if i.Facts.Filter.Ref != nil {
						resolution := c.Resolution
						resolution.Provisional = c.Provisional
						e.Match = deprecationview.Match(c.Reference, resolution, *i.Facts.Filter.Ref)
					}
					a.Evidence = append(a.Evidence, e)
				}
				r.Assertions = append(r.Assertions, a)
			}
			for _, s := range row.Stories {
				v := story{To: s.Relation.To, Rationale: s.Relation.Rationale, Status: string(s.Currency.Status), Lifecycle: s.Lifecycle}
				for _, reason := range s.Currency.Reasons {
					v.Reasons = append(v.Reasons, reason.Message)
				}
				r.Stories = append(r.Stories, v)
			}
			records = append(records, r)
		}
	}
	b, e := json.Marshal(struct {
		Summaries                  []summary
		MatchingIDs                []string
		Records                    []record
		Code, EmptyPlan, Truncated bool
		Visuals                    []requirements.InventoryVisualInputs
		Compositions               []requirements.DeprecationCompositionInputs
	}{summaries, matchingIDs, records, i.Code, i.EmptyPlan, truncated, i.Visuals, i.Compositions})
	return []fragmentcache.InputValue{{Name: "native-deprecation-read", Value: b}}, e
}
