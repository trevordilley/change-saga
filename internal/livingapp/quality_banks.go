package livingapp

import (
	"context"
	"fmt"
	"strings"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/qualityid"
	"github.com/twentyideas/changesaga/internal/requirements"
)

type AutomationFilter struct {
	Bank     string `json:"bank,omitempty"`
	Platform string `json:"platform,omitempty"`
}

func (s *session) filteredAutomation(filter AutomationFilter) (*session, error) {
	if filter.Bank == "" && filter.Platform == "" {
		return s, nil
	}
	doc := s.quality
	doc.Banks = []quality.TestBank{}
	doc.Executions = []quality.Execution{}
	for _, bank := range s.quality.Banks {
		if filter.Bank != "" && filter.Bank != bank.ID && filter.Bank != quality.BankTarget(doc.SagaID, bank.ID) {
			continue
		}
		if filter.Platform != "" && filter.Platform != bank.Platform {
			continue
		}
		doc.Banks = append(doc.Banks, bank)
		doc.Executions = append(doc.Executions, quality.BankExecution(bank))
	}
	if len(doc.Banks) == 0 {
		return nil, fmt.Errorf("no automated test bank matches bank=%q platform=%q", filter.Bank, filter.Platform)
	}
	return &session{snapshot: s.snapshot, saga: s.saga, requirements: s.requirements, quality: doc, currency: s.currency, exceptions: s.exceptions, adopted: s.adopted}, nil
}
func (s *session) caseInFeature(test quality.TestCase, feature string) bool {
	if feature == "" {
		return true
	}
	feature = strings.TrimPrefix(feature, "urn:change-saga:"+s.requirements.SagaID+":feature:")
	// Feature/roadmap pages are references inferred only from authored verifies
	// relations and their owning stories, not the case's storage directory.
	return caseReferencesFeature(s.requirements.SagaID, test, feature, s.requirements.Stories, LinksFromCurrency(s.requirements, s.currency))
}
func caseReferencesFeature(sagaID string, test quality.TestCase, feature string, stories []requirements.Story, links []Link) bool {
	urn, _ := qualityid.TestCase(sagaID, test.Identity.ID)
	for _, link := range links {
		if !link.Active || link.From != urn || link.Type != requirements.RelationVerifies {
			continue
		}
		for _, story := range stories {
			su := "urn:change-saga:" + sagaID + ":story:" + story.Identity.ID
			if story.Feature == feature && (link.To == su || strings.HasPrefix(link.To, su+":criterion:")) {
				return true
			}
		}
	}

	return false
}

type AutomatedImplementation struct {
	Bank                    string                   `json:"bank"`
	Platform                string                   `json:"platform"`
	AutomatedTest           string                   `json:"automated_test"`
	Title                   string                   `json:"title"`
	Level                   string                   `json:"level"`
	Mapping                 quality.ExecutionMapping `json:"mapping"`
	Code                    []coderef.Reference      `json:"code"`
	ImplementationUnderTest []coderef.Reference      `json:"implementation_under_test"`
	Current                 bool                     `json:"current"`
	Reasons                 []string                 `json:"reasons"`
}

func (s *session) bankImplementations(ctx context.Context, urn, criterion string, resolver coverage.Resolver, head string) []AutomatedImplementation {
	rows := []AutomatedImplementation{}
	for _, bank := range s.quality.Banks {
		for _, test := range bank.Tests {
			for _, mapping := range test.Cases {
				if mapping.TestCase != urn {
					continue
				}
				reasons := quality.ResolveBankTestIssues(ctx, s.quality, bank, test, mapping, criterion, resolver, head)
				rows = append(rows, AutomatedImplementation{Bank: quality.BankTarget(s.quality.SagaID, bank.ID), Platform: bank.Platform, AutomatedTest: quality.AutomatedTestTarget(s.quality.SagaID, bank.ID, test.ID), Title: test.Title, Level: test.Level, Mapping: mapping, Code: append([]coderef.Reference{}, test.Code...), ImplementationUnderTest: append([]coderef.Reference{}, test.ImplementationUnderTest...), Current: len(reasons) == 0, Reasons: reasons})
			}
		}
	}
	return rows
}
func (s *session) hasBankCase(urn string) bool {
	for _, b := range s.quality.Banks {
		for _, t := range b.Tests {
			for _, m := range t.Cases {
				if m.TestCase == urn {
					return true
				}
			}
		}
	}
	return false
}

func (s *session) banksResult(query Query) (Result, error) {
	rows := []any{}
	for _, bank := range s.quality.Banks {
		if query.Filters.Bank != "" && !resourceMatches(query.Filters.Bank, bank.ID, quality.BankTarget(s.quality.SagaID, bank.ID)) {
			continue
		}
		if query.Filters.Platform != "" && query.Filters.Platform != bank.Platform {
			continue
		}
		tests := []any{}
		for _, test := range bank.Tests {
			mappings := []any{}
			for _, m := range test.Cases {
				ref, _ := qualityid.Parse(m.TestCase)
				if query.Filters.TestCase != "" && !resourceMatches(query.Filters.TestCase, ref.ID, m.TestCase) {
					continue
				}
				issues := quality.BankTestIssues(s.quality, bank, test, m, "", func(coderef.Reference) bool { return true })
				mappings = append(mappings, map[string]any{"mapping": m, "mapping_issues": issues})
			}
			if query.Filters.TestCase != "" && len(mappings) == 0 {
				continue
			}
			tests = append(tests, map[string]any{"target": quality.AutomatedTestTarget(s.quality.SagaID, bank.ID, test.ID), "content": test, "cases": mappings, "source_currency": "not_assessed; use quality list/coverage or status with a source checkout"})
		}
		if query.Filters.TestCase != "" && len(tests) == 0 {
			continue
		}
		rows = append(rows, map[string]any{"target": quality.BankTarget(s.quality.SagaID, bank.ID), "content": bank, "automated_tests": tests})
	}
	start, end, page, err := s.page(query.Operation, normalizedQueryKey(query.Filters), query.Cursor, query.Limit, len(rows))
	if err != nil {
		return Result{}, err
	}
	return Result{Data: map[string]any{"banks": rows[start:end]}, Page: page}, nil
}
