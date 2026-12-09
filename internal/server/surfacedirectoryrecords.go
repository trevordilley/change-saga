package server

import (
	"encoding/json"
	"github.com/twentyideas/changesaga/internal/requirements"
	"sort"
)

// Native readers deliberately omit their resolved legacy head sets from JSON.
// Capture those fields explicitly: conflicts and authored deprecation heads
// must survive ownership just as they survive a normal native read.
type directoryStoryState struct {
	ID                            string
	Revisions                     []requirements.Revision
	Events                        []requirements.LifecycleEvent
	RevisionHeads, LifecycleHeads []string
}
type directoryTermState struct {
	ID            string
	RevisionHeads []string
}
type directoryDeprecationState struct {
	ID            string
	Revisions     []requirements.DeprecationRevision
	RevisionHeads []string
}

// Authoring serializers remove synthesized sha256-* IDs. Directory-owned
// state uses plain element DTOs, while retaining native elements for the
// existing evidence scrubber; no global record codec or live reader changes.
type directoryTechnicalRevision requirements.TechnicalRevision
type directoryTechnicalRevisions []requirements.TechnicalRevision

func (revisions directoryTechnicalRevisions) MarshalJSON() ([]byte, error) {
	if revisions == nil {
		return []byte("null"), nil
	}
	plain := make([]directoryTechnicalRevision, len(revisions))
	for i, revision := range revisions {
		plain[i] = directoryTechnicalRevision(revision)
	}
	return json.Marshal(plain)
}

type directoryTechnicalState struct {
	Target            string
	Revisions         directoryTechnicalRevisions
	CurrentRevisionID string
	RevisionHeads     []string
}
type directoryRelationState struct {
	ID, Feature string
	Stale       bool
	Reasons     []string
	Repins      []requirements.RelationRepin
}
type directoryNativeStates struct {
	Stories      []directoryStoryState
	Terms        []directoryTermState
	Deprecations []directoryDeprecationState
	Technical    []directoryTechnicalState
	Relations    []directoryRelationState
}

func captureDirectoryStates(records requirements.Document, inventory requirements.Inventory) directoryNativeStates {
	var s directoryNativeStates
	for _, r := range records.Stories {
		s.Stories = append(s.Stories, directoryStoryState{ID: r.Identity.ID, Revisions: r.Revisions, Events: r.Events, RevisionHeads: r.RevisionHeads, LifecycleHeads: r.LifecycleHeads})
	}
	for _, r := range records.Terms {
		s.Terms = append(s.Terms, directoryTermState{ID: r.Identity.ID, RevisionHeads: r.RevisionHeads})
	}
	for _, r := range records.Deprecations {
		s.Deprecations = append(s.Deprecations, directoryDeprecationState{ID: r.Identity.ID, Revisions: r.Revisions, RevisionHeads: r.RevisionHeads})
	}
	for _, r := range inventory.Records {
		state := directoryTechnicalState{Target: r.Target, Revisions: r.Revisions, RevisionHeads: r.RevisionHeads}
		if r.CurrentRevision != nil {
			state.CurrentRevisionID = r.CurrentRevision.ID
		}
		s.Technical = append(s.Technical, state)
	}
	for _, r := range records.Relations {
		s.Relations = append(s.Relations, directoryRelationState{ID: r.ID, Feature: r.Feature, Stale: r.Stale, Reasons: r.StaleReasons, Repins: r.Repins})
	}
	return s
}
func (s directoryNativeStates) restore(records *requirements.Document, inventory *requirements.Inventory) {
	for i := range records.Stories {
		r := &records.Stories[i]
		for _, v := range s.Stories {
			if v.ID == r.Identity.ID {
				r.Revisions, r.Events, r.RevisionHeads, r.LifecycleHeads = v.Revisions, v.Events, v.RevisionHeads, v.LifecycleHeads
				break
			}
		}
	}
	for i := range records.Terms {
		r := &records.Terms[i]
		for _, v := range s.Terms {
			if v.ID == r.Identity.ID {
				r.RevisionHeads = v.RevisionHeads
				break
			}
		}
	}
	for i := range records.Deprecations {
		r := &records.Deprecations[i]
		for _, v := range s.Deprecations {
			if v.ID == r.Identity.ID {
				r.Revisions, r.RevisionHeads = v.Revisions, v.RevisionHeads
				break
			}
		}
	}
	for i := range inventory.Records {
		r := &inventory.Records[i]
		for _, v := range s.Technical {
			if v.Target == r.Target {
				r.Revisions, r.RevisionHeads = v.Revisions, v.RevisionHeads
				if r.CurrentRevision != nil {
					r.CurrentRevision.ID = v.CurrentRevisionID
				}
				break
			}
		}
	}
	for i := range records.Relations {
		r := &records.Relations[i]
		for _, v := range s.Relations {
			if v.ID == r.ID {
				r.Feature, r.Stale, r.StaleReasons, r.Repins = v.Feature, v.Stale, v.Reasons, v.Repins
				break
			}
		}
	}
}

// Comparison metadata is supplied by a caller that already owns its native
// comparison. Directory capture never starts one or stores a source locator.
type directoryNewnessBase struct {
	Target    string
	Revisions []string
}
type directoryNewnessInputs struct {
	Against, Reason string
	Known           bool
	Base            []directoryNewnessBase
}

func captureDirectoryNewness(n *technicalNewness) *directoryNewnessInputs {
	if n == nil {
		return nil
	}
	out := &directoryNewnessInputs{Against: n.Against, Reason: n.Reason, Known: n.Known}
	for target, revisions := range n.base {
		b := directoryNewnessBase{Target: target}
		for revision := range revisions {
			b.Revisions = append(b.Revisions, revision)
		}
		sort.Strings(b.Revisions)
		out.Base = append(out.Base, b)
	}
	sort.Slice(out.Base, func(i, j int) bool { return out.Base[i].Target < out.Base[j].Target })
	return out
}
func (n *directoryNewnessInputs) native() *technicalNewness {
	if n == nil {
		return nil
	}
	out := &technicalNewness{Against: n.Against, Reason: n.Reason, Known: n.Known, base: map[string]map[string]bool{}}
	for _, b := range n.Base {
		revisions := map[string]bool{}
		for _, revision := range b.Revisions {
			revisions[revision] = true
		}
		out.base[b.Target] = revisions
	}
	return out
}
