package livingapp

import (
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/compiledsaga"
	"github.com/twentyideas/changesaga/internal/requirements"
)

func (s *compiledSession) indexedRelations(q Query) (Result, error) {
	f := q.Filters
	var edges []compiledsaga.Edge
	var err error
	switch {
	case f.From != "":
		edges, err = s.reader.Relationships(f.From, false, f.Kind)
	case f.To != "":
		edges, err = s.reader.Relationships(f.To, true, f.Kind)
	default:
		edges, err = s.reader.RelationshipsByType(f.Kind)
	}
	if err != nil {
		return Result{}, err
	}
	rows := []Relation{}
	for _, edge := range edges {
		// Containment/documentation/evidence edges have no relation-record payload.
		if len(edge.Data) == 0 || strings.HasPrefix(edge.Type, "render/") {
			continue
		}
		var row Relation
		if err := compiledsaga.UnmarshalRecord(edge.Data, &row); err != nil {
			return Result{}, err
		}
		if !resourceMatches(f.Relation, row.ID, row.URN) || (f.From != "" && f.From != row.From) || (f.To != "" && f.To != row.To) {
			continue
		}
		state := string(row.State)
		if row.Stale {
			state = "stale"
		}
		if f.State != "" && f.State != state && !(f.State == "current" && row.State == requirements.RelationActive && !row.Stale) {
			continue
		}
		rows = append(rows, row)
	}
	// The authored projection is ordered by relation ID, independently of CSR.
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	start, end, page, err := s.shell.page(q.Operation, normalizedQueryKey(f), q.Cursor, q.Limit, len(rows))
	if err != nil {
		return Result{}, err
	}
	return Result{Data: RelationPage{Relations: rows[start:end]}, Page: page}, nil
}
