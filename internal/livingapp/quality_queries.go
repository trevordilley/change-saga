package livingapp

import (
	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/livingid"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/qualityid"
	"github.com/twentyideas/changesaga/internal/requirements"
)

// QualityRecord exposes definitions and canonical trace references, never run outcomes.
// Definition is derived from recorded evidence pins; source-code currency is in status.
type QualityRecord struct {
	ContentDigest  string                  `json:"content_digest,omitempty"`
	TestCase       string                  `json:"test_case"`
	Feature        string                  `json:"feature"`
	Definition     string                  `json:"definition"`
	RevisionHeads  []string                `json:"-"`
	LifecycleHeads []string                `json:"-"`
	Revision       *quality.Revision       `json:"content,omitempty"`
	Lifecycle      *quality.LifecycleEvent `json:"state,omitempty"`
	Verifies       []VerifiesLink          `json:"verifies"`
	Steps          []TestStepStatus        `json:"steps"`
	Evidence       []QualityEvidenceRecord `json:"evidence"`
}

// qualityResult keeps archived records behind an explicit history query.
func (s *session) qualityResult(query Query) (Result, error) {
	rows := []any{}
	for _, test := range s.quality.TestCases {
		urn, _ := qualityid.TestCase(s.quality.SagaID, test.Identity.ID)
		if !s.caseInFeature(test, query.Filters.Feature) {
			continue
		}
		if !resourceMatches(query.Filters.TestCase, test.Identity.ID, urn) {
			continue
		}
		if query.Operation == "quality-runs" {
			rows = append(rows, map[string]any{"test_case": urn, "feature": test.Feature, "evidence": test.Evidence, "legacy_runs": test.Runs})
			continue
		}
		row := QualityRecord{ContentDigest: s.currentContentPin(urn, test.CurrentRevision), TestCase: urn, Feature: test.Feature, Definition: quality.DefinitionStage(test), RevisionHeads: copyStrings(test.RevisionHeads), LifecycleHeads: copyStrings(test.LifecycleHeads), Revision: test.CurrentRevision, Lifecycle: test.CurrentLifecycle, Verifies: []VerifiesLink{}, Evidence: []QualityEvidenceRecord{}}
		for index, relation := range s.requirements.Relations {
			if relation.From != urn || relation.Type != requirements.RelationVerifies || relation.State != requirements.RelationActive {
				continue
			}
			currency := "current"
			reasons := relation.StaleReasons
			rid, _ := livingid.Relation(s.requirements.SagaID, relation.ID)
			if index < len(s.currency) {
				currency = string(s.currency[index].Status)
				reasons = nil
				for _, reason := range s.currency[index].Reasons {
					reasons = append(reasons, reason.Message)
				}
			} else if relation.Stale {
				currency = "stale"
			}
			row.Verifies = append(row.Verifies, VerifiesLink{Relation: rid, Criterion: relation.To, Currency: currency, Reasons: copyStrings(reasons)})
		}
		row.Steps = definitionSteps(test, row.Verifies)
		for _, evidence := range test.Evidence {
			eid, _ := qualityid.Evidence(s.quality.SagaID, test.Identity.ID, evidence.ID)
			if evidence.Role != quality.EvidenceExecutionArtifact && contains(test.EvidenceHeads, eid) {
				row.Evidence = append(row.Evidence, QualityEvidenceRecord{URN: eid, Evidence: evidence, Current: evidence.Current, StaleReasons: copyStrings(evidence.StaleReasons)})
			}
		}
		rows = append(rows, row)
	}
	start, end, page, err := s.page(query.Operation, normalizedQueryKey(query.Filters), query.Cursor, query.Limit, len(rows))
	if err != nil {
		return Result{}, err
	}
	return Result{Data: map[string]any{"test_cases": rows[start:end]}, Page: page}, nil
}

// QualityEvidenceRecord adds derived revision currency without rewriting evidence.
type QualityEvidenceRecord struct {
	URN string `json:"evidence"`
	quality.Evidence
	Current      bool     `json:"current"`
	StaleReasons []string `json:"stale_reasons"`
}

// executionResult returns authored documents and definition-pin issues. Source
// currency needs a checkout; quality list/exec/coverage and status resolve it.
func (s *session) executionResult(query Query) (Result, error) {
	rows := []any{}
	for _, e := range s.quality.Executions {
		if query.Filters.Feature != "" && query.Filters.Feature != e.Feature {
			continue
		}
		currency := quality.ExecutionCurrency(s.quality, e, func(coderef.Reference) bool { return true })
		blocks := []any{}
		for _, b := range e.Blocks {
			if query.Filters.TestCase != "" {
				matched := false
				for _, m := range b.Tests {
					ref, _ := qualityid.Parse(m.TestCase)
					matched = matched || resourceMatches(query.Filters.TestCase, ref.ID, m.TestCase)
				}
				if b.Kind == "invocation" && !matched {
					continue
				}
			}
			issues := currency[b.ID]
			blocks = append(blocks, map[string]any{"content": b, "mapping_issues": issues, "source_currency": "not_assessed; use quality list/exec/coverage or status with a source checkout"})
		}
		rows = append(rows, map[string]any{"target": e.Target(s.quality.SagaID), "feature": e.Feature, "title": e.Title, "blocks": blocks, "template": func() string {
			if e.Bank != nil {
				return e.Bank.Template
			}
			return ""
		}()})
	}
	start, end, page, err := s.page(query.Operation, normalizedQueryKey(query.Filters), query.Cursor, query.Limit, len(rows))
	if err != nil {
		return Result{}, err
	}
	return Result{Data: map[string]any{"execution": rows[start:end]}, Page: page}, nil
}
