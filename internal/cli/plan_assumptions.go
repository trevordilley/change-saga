package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/twentyideas/changesaga/internal/saga"
)

var planAssumptionQuestions = []string{
	"Assumptions: what must already be true for this approach to work? Which premises, if false, would require us to stop and rethink part or all of the Plan? Please supply or explicitly confirm their wording, or say none.",
	"Expectations: what should be true because the implementation is finished? Include behavior, performance, isolation and other expected consequences. What baseline, workload, scope or threshold would make each check meaningful? Please supply or explicitly confirm their wording, or say none.",
}

func readPlanAssumptions(source string) (*saga.PlanAssumptions, error) {
	var raw []byte
	var err error
	switch source {
	case "-":
		raw, err = io.ReadAll(io.LimitReader(os.Stdin, 4<<20+1))
	case "":
		return nil, fmt.Errorf("--assumptions-source must name a JSON file or -")
	default:
		raw, err = os.ReadFile(source)
	}
	if err != nil {
		return nil, err
	}
	if len(raw) > 4<<20 {
		return nil, fmt.Errorf("assumptions exceed 4 MiB")
	}
	var value *saga.PlanAssumptions
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, fmt.Errorf("read assumptions: %w", err)
	}
	if value == nil {
		return nil, fmt.Errorf("assumptions must be a human-supplied set, not null")
	}
	if err := saga.ValidatePlanAssumptions(value); err != nil {
		return nil, err
	}
	for _, group := range [][]saga.PlanAssumption{value.Initial, value.Outcome} {
		for i := range group {
			if len(group[i].Tasks) == 0 {
				group[i].Tasks = nil
			}
		}
	}
	return value, nil
}

func planAssumptionAdvice(plan *saga.Plan) []string {
	if plan.Assumptions == nil {
		if plan.Delivered() {
			return []string{"This delivered Plan has no recorded human input for Assumptions or Expectations. Do not invent or backfill a response."}
		}
		return []string{"Assumptions and Expectations have not been collected. Ask the human both questions before drafting implementation-ready Tasks; do not invent assumptions or infer that none exist."}
	}
	advice := []string{}
	for _, record := range plan.AssumptionRecords() {
		kind := "Assumption"
		if record.Kind == "outcome" {
			kind = "Expectation"
		}
		if record.Status == "refuted" {
			advice = append(advice, fmt.Sprintf("%s %s is refuted. Revisit its affected Plan and Tasks: %s", kind, record.ID, record.IfFalse))
		}
		if record.Status == "unverified" {
			advice = append(advice, fmt.Sprintf("%s %s remains unverified. Check it with: %s", kind, record.ID, record.Check))
		}
	}
	return advice
}

const planHumanAssumptionGuidance = `Ask the human for both sets while drafting the Plan; reuse explicit answers already
given in the conversation. Assumptions are premises the approach relies on before
work starts. Expectations describe consequences of the finished implementation.
Explain the distinction, offer questions and examples, and help the human make
their wording precise; never supply or save assumptions or expectations on the
human's behalf. Ask follow-ups about ambiguous scope or success criteria. A
suggestion is not an authored assumption or expectation until the human confirms it.
Record their response or confirmation reference in human_input, then publish both
sets with plan set --assumptions-source FILE. Explicit empty arrays mean the human
identified none; omission means the question is still unanswered. The JSON keys
remain initial for Assumptions and outcome for Expectations.
For each record, preserve its stable ID and human-confirmed statement. Name affected
Task IDs (an empty list means the whole Plan), a check and the response if it proves
false. Assessment starts unverified. Supported/refuted assessments need actual evidence;
Task completion never proves an expectation. A refuted Assumption calls for
replanning before dependent work continues; a refuted Expectation says the
expected consequence was not achieved. These are warnings for human/manager judgment,
not checkpoint passes or automatic Task state changes. Keep the walkthrough, essays
and affected Tasks aligned after the human changes an assumption.
`

func assumptionPromptText() string { return strings.Join(planAssumptionQuestions, "\n\n") }
