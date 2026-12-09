package server

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/twentyideas/changesaga/internal/quality"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// capturedAppRelationInput binds an observation to the exact native relation,
// including authored pins/rationales and the reader's non-JSON metadata.
// It carries no reader, root or evaluator and is not an authored Saga record.
type capturedAppRelationInput struct {
	Relation      requirements.Relation
	Feature       string
	Repins        []requirements.RelationRepin
	LoadedStale   bool
	LoadedReasons []string
}
type capturedAppRelationObservation struct {
	Input    capturedAppRelationInput
	Currency *requirements.RelationCurrency
	Stale    bool
	Reasons  []string
}

func captureAppRelationInput(relation requirements.Relation) capturedAppRelationInput {
	input := capturedAppRelationInput{Relation: relation, Feature: relation.Feature, Repins: relation.Repins, LoadedStale: relation.Stale, LoadedReasons: relation.StaleReasons}
	// These native non-JSON members have explicit typed owners above.
	input.Relation.Feature, input.Relation.Repins, input.Relation.Stale, input.Relation.StaleReasons = "", nil, false, nil
	return input
}
func captureAppGraph(document *saga.Saga, records requirements.Document, tests quality.Document) (*appGraph, []capturedAppRelationObservation) {
	var observations []capturedAppRelationObservation
	graph := newAppGraphObservingRelations(document, records, tests, func(input requirements.Relation, currency *requirements.RelationCurrency, evaluated requirements.Relation) {
		observations = append(observations, capturedAppRelationObservation{Input: captureAppRelationInput(input), Currency: currency, Stale: evaluated.Stale, Reasons: evaluated.StaleReasons})
	})
	return graph, observations
}

// newAppGraphFromObservations only indexes captured native results. Every
// relation must have one exact matching observation; a missing or changed pin,
// rationale, endpoint or currency result fails instead of becoming current.
func newAppGraphFromObservations(document *saga.Saga, records requirements.Document, tests quality.Document, observations []capturedAppRelationObservation) (*appGraph, error) {
	if len(observations) != len(records.Relations) {
		return nil, fmt.Errorf("captured graph requires one native observation per relation")
	}
	byID := map[string]capturedAppRelationObservation{}
	for _, observation := range observations {
		id := observation.Input.Relation.ID
		if _, exists := byID[id]; exists {
			return nil, fmt.Errorf("duplicate native relation observation %q", id)
		}
		byID[id] = observation
	}
	graph := newAppGraphIndex(document, records, tests)
	for _, relation := range records.Relations {
		observation, ok := byID[relation.ID]
		if !ok {
			return nil, fmt.Errorf("missing native relation observation %q", relation.ID)
		}
		delete(byID, relation.ID)
		wanted, e := json.Marshal(captureAppRelationInput(relation))
		if e != nil {
			return nil, e
		}
		captured, e := json.Marshal(observation.Input)
		if e != nil {
			return nil, e
		}
		if !bytes.Equal(wanted, captured) {
			return nil, fmt.Errorf("native relation observation no longer matches %q", relation.ID)
		}
		if appRelationNeedsCurrency(relation) {
			currency := observation.Currency
			scope := relation.Scope
			if scope == "" {
				scope = requirements.ScopeSelf
			}
			relationURN := "urn:change-saga:" + records.SagaID + ":relation:" + relation.ID
			if currency == nil || currency.Relation != relationURN || currency.Type != relation.Type || currency.From != relation.From || currency.To != relation.To || currency.Scope != scope || currency.Version != relation.Version {
				return nil, fmt.Errorf("missing or mismatched native currency for %q", relation.ID)
			}
			switch currency.Status {
			case requirements.CurrencyCurrent, requirements.CurrencyStale, requirements.CurrencyConflicted, requirements.CurrencyInvalid, requirements.CurrencySuperseded:
			default:
				return nil, fmt.Errorf("invalid captured native currency for %q", relation.ID)
			}
			var reasons []string
			for _, reason := range currency.Reasons {
				reasons = append(reasons, reason.Message)
			}
			if observation.Stale == currency.Current() || !sameAppRelationReasons(reasons, observation.Reasons) {
				return nil, fmt.Errorf("captured relation currency disagrees with native fields for %q", relation.ID)
			}
		} else if observation.Currency != nil || observation.Stale != relation.Stale || !sameAppRelationReasons(observation.Reasons, relation.StaleReasons) {
			return nil, fmt.Errorf("captured reader observations disagree for %q", relation.ID)
		}
		relation.Stale, relation.StaleReasons = observation.Stale, observation.Reasons
		graph.addAppRelation(relation)
	}
	return graph, nil
}
func sameAppRelationReasons(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
