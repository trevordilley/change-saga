package livingapp

import (
	"sort"

	"github.com/twentyideas/changesaga/internal/compiledsaga"
	"github.com/twentyideas/changesaga/internal/readiness"
)

type compiledCriterion struct {
	Trace  Traceability
	Result readiness.CriterionResult
}

func (s *compiledSession) criterionRows(q Query) ([]rowIndex, error) {
	first, last, err := s.reader.Range("$rows/traceability/")
	if err != nil {
		return nil, err
	}
	rows := []rowIndex{}
	for i := first; i < last; i++ {
		e, err := s.reader.EntityAt(i)
		if err != nil {
			return nil, err
		}
		var h rowIndex
		if err := compiledsaga.UnmarshalRecord(e.Data, &h); err != nil {
			return nil, err
		}
		f := q.Filters
		if f.Feature != "" && f.Feature != h.Feature || !resourceMatches(f.Requirement, h.ID, h.From) || f.Kind != "" && !resourceMatches(f.Kind, h.Kind, h.Target) {
			continue
		}
		rows = append(rows, h)
	}
	return rows, nil
}
func (s *compiledSession) indexedTrace(q Query) (Result, error) {
	headers, err := s.criterionRows(q)
	if err != nil {
		return Result{}, err
	}
	start, end, page, err := s.shell.page(q.Operation, normalizedQueryKey(q.Filters), q.Cursor, q.Limit, len(headers))
	if err != nil {
		return Result{}, err
	}
	rows := []Traceability{}
	for _, h := range headers[start:end] {
		var c compiledCriterion
		if err := readEntity(s.reader, "$trace/"+h.Target, &c); err != nil {
			return Result{}, err
		}
		rows = append(rows, c.Trace)
	}
	var unlinked []UnlinkedCodeEvidence
	if err := readEntity(s.reader, "$unlinked", &unlinked); err != nil {
		return Result{}, err
	}
	return Result{Data: TraceabilityPage{Criteria: rows, UnlinkedCodeEvidence: unlinked}, Page: page}, nil
}
func (s *compiledSession) indexedReadiness(q Query) (Result, error) {
	headers, err := s.criterionRows(q)
	if err != nil {
		return Result{}, err
	}
	grouped := map[string][]readiness.CriterionResult{}
	summary := ReadinessSummary{Status: "blocked"}
	for _, h := range headers {
		var c compiledCriterion
		if err := readEntity(s.reader, "$trace/"+h.Target, &c); err != nil {
			return Result{}, err
		}
		grouped[c.Trace.Story] = append(grouped[c.Trace.Story], c.Result)
		summary.AcceptedCriteria++
		if c.Result.Designed {
			summary.RequirementCoverage.Covered++
		}
		if c.Result.Planned {
			summary.PlanCoverage.Covered++
		}
		if c.Result.Delivered {
			summary.DeliveryCoverage.Covered++
		}
	}
	for _, axis := range []*readiness.Axis{&summary.RequirementCoverage, &summary.PlanCoverage, &summary.DeliveryCoverage} {
		axis.Total = summary.AcceptedCriteria
		axis.Missing = axis.Total - axis.Covered
	}
	summary.PeerReviewReady = summary.AcceptedCriteria > 0 && summary.DeliveryCoverage.Missing == 0
	if summary.PeerReviewReady {
		summary.Status = "ready"
	}
	if !s.meta.Adopted {
		summary = ReadinessSummary{Status: "not_applicable"}
	}
	rows := []RequirementReadiness{}
	for story, criteria := range grouped {
		status := "ready"
		for _, c := range criteria {
			if !c.Delivered {
				status = "blocked"
			}
		}
		if q.Filters.Status != "" && q.Filters.Status != status {
			continue
		}
		rows = append(rows, RequirementReadiness{Requirement: story, Status: status, Criteria: criteria})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Requirement < rows[j].Requirement })
	start, end, page, err := s.shell.page(q.Operation, normalizedQueryKey(q.Filters), q.Cursor, q.Limit, len(rows))
	if err != nil {
		return Result{}, err
	}
	return Result{Data: ReadinessPage{Summary: summary, Requirements: rows[start:end]}, Page: page}, nil
}
