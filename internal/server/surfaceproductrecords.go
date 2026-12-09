package server

import (
	"github.com/twentyideas/changesaga/internal/prototypes"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/requirements"
)

// Native current-record MarshalJSON deliberately removes compatibility storage
// metadata. Detail pages consume revision IDs/dates and history ordinals, so
// plain typed values retain those fields across ownership. These are raw
// domain inputs; no display field or rendered body is captured here.
type productStoryRevision requirements.Revision
type productStoryEvent requirements.LifecycleEvent
type productTermRevision requirements.TermRevision
type productDeprecationRevision requirements.DeprecationRevision
type productQualityRevision quality.Revision
type productQualityEvent quality.LifecycleEvent
type productPrototypeRevision prototypes.Revision

type productStoryInputs struct {
	ID                            string
	RevisionHeads, LifecycleHeads []string
	CurrentRevision               *productStoryRevision
	CurrentLifecycle              *productStoryEvent
	Revisions                     []productStoryRevision
	Events                        []productStoryEvent
}
type productTermInputs struct {
	RevisionHeads   []string
	ID              string
	CurrentRevision *productTermRevision
}
type productDeprecationInputs struct {
	RevisionHeads []string
	ID            string
	Revisions     []productDeprecationRevision
}
type productQualityInputs struct {
	ID               string
	CurrentRevision  *productQualityRevision
	CurrentLifecycle *productQualityEvent
}
type productPrototypeInputs struct {
	CurrentRevision *productPrototypeRevision
	Revisions       []productPrototypeRevision
}
type productRelationInputs struct {
	ID, Feature string
	Stale       bool
	Reasons     []string
	Repins      []requirements.RelationRepin
}
type productRecordInputs struct {
	Relations    []productRelationInputs
	Stories      []productStoryInputs
	Terms        []productTermInputs
	Deprecations []productDeprecationInputs
	Quality      []productQualityInputs
	Prototype    *productPrototypeInputs
}

func captureProductRecords(r productRaw) productRecordInputs {
	var out productRecordInputs
	for _, s := range r.Records.Stories {
		v := productStoryInputs{ID: s.Identity.ID, RevisionHeads: s.RevisionHeads, LifecycleHeads: s.LifecycleHeads}
		if s.CurrentRevision != nil {
			x := productStoryRevision(*s.CurrentRevision)
			v.CurrentRevision = &x
		}
		if s.CurrentLifecycle != nil {
			x := productStoryEvent(*s.CurrentLifecycle)
			v.CurrentLifecycle = &x
		}
		for _, rev := range s.Revisions {
			v.Revisions = append(v.Revisions, productStoryRevision(rev))
		}
		for _, ev := range s.Events {
			v.Events = append(v.Events, productStoryEvent(ev))
		}
		out.Stories = append(out.Stories, v)
	}
	for _, t := range r.Records.Terms {
		v := productTermInputs{ID: t.Identity.ID, RevisionHeads: t.RevisionHeads}
		if t.CurrentRevision != nil {
			x := productTermRevision(*t.CurrentRevision)
			v.CurrentRevision = &x
		}
		out.Terms = append(out.Terms, v)
	}
	for _, d := range r.Records.Deprecations {
		v := productDeprecationInputs{ID: d.Identity.ID, RevisionHeads: d.RevisionHeads}
		for _, rev := range d.Revisions {
			v.Revisions = append(v.Revisions, productDeprecationRevision(rev))
		}
		out.Deprecations = append(out.Deprecations, v)
	}
	for _, t := range r.Quality.TestCases {
		v := productQualityInputs{ID: t.Identity.ID}
		if t.CurrentRevision != nil {
			x := productQualityRevision(*t.CurrentRevision)
			v.CurrentRevision = &x
		}
		if t.CurrentLifecycle != nil {
			x := productQualityEvent(*t.CurrentLifecycle)
			v.CurrentLifecycle = &x
		}
		out.Quality = append(out.Quality, v)
	}
	if p := r.Prototype; p != nil {
		out.Prototype = &productPrototypeInputs{}
		if p.CurrentRevision != nil {
			x := productPrototypeRevision(*p.CurrentRevision)
			out.Prototype.CurrentRevision = &x
		}
		for _, rev := range p.Revisions {
			out.Prototype.Revisions = append(out.Prototype.Revisions, productPrototypeRevision(rev))
		}
	}
	for _, relation := range r.Records.Relations {
		out.Relations = append(out.Relations, productRelationInputs{ID: relation.ID, Feature: relation.Feature, Stale: relation.Stale, Reasons: relation.StaleReasons, Repins: relation.Repins})
	}
	return out
}
func (in productRecordInputs) restore(r *productRaw) {
	for i := range r.Records.Stories {
		s := &r.Records.Stories[i]
		for _, v := range in.Stories {
			if v.ID != s.Identity.ID {
				continue
			}
			s.RevisionHeads, s.LifecycleHeads = v.RevisionHeads, v.LifecycleHeads
			if v.CurrentRevision != nil {
				x := requirements.Revision(*v.CurrentRevision)
				s.CurrentRevision = &x
			}
			if v.CurrentLifecycle != nil {
				x := requirements.LifecycleEvent(*v.CurrentLifecycle)
				s.CurrentLifecycle = &x
			}
			s.Revisions = nil
			for _, rev := range v.Revisions {
				s.Revisions = append(s.Revisions, requirements.Revision(rev))
			}
			s.Events = nil
			for _, ev := range v.Events {
				s.Events = append(s.Events, requirements.LifecycleEvent(ev))
			}
		}
	}
	for i := range r.Records.Terms {
		t := &r.Records.Terms[i]
		for _, v := range in.Terms {
			if v.ID == t.Identity.ID {
				t.RevisionHeads = v.RevisionHeads
				if v.CurrentRevision != nil {
					x := requirements.TermRevision(*v.CurrentRevision)
					t.CurrentRevision = &x
				}
			}
		}
	}
	for i := range r.Records.Deprecations {
		d := &r.Records.Deprecations[i]
		for _, v := range in.Deprecations {
			if v.ID != d.Identity.ID {
				continue
			}
			d.RevisionHeads = v.RevisionHeads
			d.Revisions = nil
			for _, rev := range v.Revisions {
				d.Revisions = append(d.Revisions, requirements.DeprecationRevision(rev))
			}
		}
	}
	for i := range r.Quality.TestCases {
		t := &r.Quality.TestCases[i]
		for _, v := range in.Quality {
			if v.ID != t.Identity.ID {
				continue
			}
			if v.CurrentRevision != nil {
				x := quality.Revision(*v.CurrentRevision)
				t.CurrentRevision = &x
			}
			if v.CurrentLifecycle != nil {
				x := quality.LifecycleEvent(*v.CurrentLifecycle)
				t.CurrentLifecycle = &x
			}
		}
	}
	for i := range r.Records.Relations {
		relation := &r.Records.Relations[i]
		for _, value := range in.Relations {
			if value.ID == relation.ID {
				relation.Feature, relation.Stale, relation.StaleReasons, relation.Repins = value.Feature, value.Stale, value.Reasons, value.Repins
				break
			}
		}
	}
	if p := r.Prototype; p != nil && in.Prototype != nil {
		if in.Prototype.CurrentRevision != nil {
			x := prototypes.Revision(*in.Prototype.CurrentRevision)
			p.CurrentRevision = &x
		}
		p.Revisions = nil
		for _, rev := range in.Prototype.Revisions {
			p.Revisions = append(p.Revisions, prototypes.Revision(rev))
		}
	}
}
