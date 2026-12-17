package livingapp

import (
	"context"
	"fmt"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/compiledsaga"
	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/inventoryview"
	"github.com/twentyideas/changesaga/internal/requirements"
)

type compilingResolver struct {
	source      *coderesolve.Resolver
	provisional bool
}

func (r *compilingResolver) Resolve(ctx context.Context, ref coderef.Reference, view string) coderesolve.Resolution {
	v := r.source.Resolve(ctx, ref, view)
	r.provisional = r.provisional || v.Provisional
	return v
}

// compileSource uses the production resolver and coverage evaluator, including
// eligible inherited Item selections. Provisional Git failures are never cached.
func compileSource(ctx context.Context, s *session, source compiledsaga.SourceContext, model *compiledsaga.Model) error {
	changes, err := gitdiff.ReadRange(ctx, source.Repository, s.saga.Manifest.Source.Repository, gitdiff.Range{Against: source.Base, Head: source.Head}, gitdiff.ReadOptions{})
	if err != nil {
		return err
	}
	resolver, err := coderesolve.New(ctx, source.Repository)
	if err != nil {
		return err
	}
	defer resolver.Close()
	settled := &compilingResolver{source: resolver}
	var inherited []coverage.InheritedReference
	if inventory, err := requirements.LoadInventory(s.saga.Root, s.saga.Manifest.ID); err == nil {
		inherited, _ = inventoryview.InheritedReferences(ctx, s.saga, &inventory, changes.HeadOID, settled)
	}
	report := coverage.EvaluateInherited(ctx, s.saga, inherited, s.validation, changes, settled)
	written := map[string]bool{}
	add := func(id, kind string, value any) error {
		if written[id] {
			return nil
		}
		written[id] = true
		data, err := compiledsaga.MarshalRecord(value)
		if err != nil {
			return err
		}
		model.Entities = append(model.Entities, compiledsaga.Entity{ID: id, Kind: kind, Data: data})
		return nil
	}
	// Store summaries and partition ownership by atom instead of requiring a
	// complete ownership map to answer one source/target lookup.
	for _, target := range report.Targets {
		if err := add("$coverage/target/"+target.Target, "coverage", target); err != nil {
			return err
		}
	}
	for _, atom := range changes.Atoms {
		if err := add("$coverage/atom/"+atom.Key, "coverage", struct {
			Atom   gitdiff.Atom
			Owners []coverage.Assignment
		}{atom, report.Ownership[atom.Key]}); err != nil {
			return err
		}
	}
	if err := add("$coverage/summary", "coverage", report.Summary); err != nil {
		return err
	}
	refs := map[string]coderef.Reference{}
	for _, e := range model.Entities {
		if e.Kind == "evidence" {
			var ref coderef.Reference
			if err := compiledsaga.UnmarshalRecord(e.Data, &ref); err != nil {
				return err
			}
			refs[e.ID] = ref
		}
	}
	for _, edge := range model.Edges {
		if edge.Type != "evidence" {
			continue
		}
		ref, ok := refs[edge.To]
		if !ok {
			return fmt.Errorf("missing evidence record %s", edge.To)
		}
		for _, view := range []string{changes.BaseOID, changes.HeadOID} {
			v := settled.Resolve(ctx, ref, view)
			if err := add("$resolved/"+view+"/"+edge.To, "resolved-evidence", v); err != nil {
				return err
			}
			if v.Current() {
				loc := v.Location
				model.Locations = append(model.Locations, compiledsaga.Location{Path: loc.Path, Commit: loc.Commit, Start: uint32(loc.Start), End: uint32(loc.End), Owner: edge.From, Evidence: edge.To})
			}
			if changes.BaseOID == changes.HeadOID {
				break
			}
		}
	}
	if settled.provisional {
		return fmt.Errorf("source evidence has provisional Git resolutions; artifact was not published")
	}
	return ctx.Err()
}

func (r *compilingResolver) Author(ctx context.Context, loc coderef.Location, note string) (coderef.Reference, error) {
	ref, err := r.source.Author(ctx, loc, note)
	if err != nil {
		r.provisional = true
	}
	return ref, err
}

func (r *compilingResolver) PrepareReferences(refs []coderef.Reference, views ...string) {
	r.source.PrepareReferences(refs, views...)
}
func (r *compilingResolver) WarmReferences(ctx context.Context) { r.source.WarmReferences(ctx) }
