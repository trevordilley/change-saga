package livingapp

import (
	"fmt"
	"github.com/twentyideas/changesaga/internal/quality"
	"strings"
)

func bankTemplateData(plan *ReviewTestPlan, row *ExecutionSelection) quality.TemplateData {
	data := quality.TemplateData{Bank: quality.TemplateBank{ID: row.Bank, Title: row.Title, Platform: row.Platform, Runtime: row.Runtime}, Against: plan.Range.BaseOID, Head: plan.Range.HeadOID, Complete: plan.Complete, Tests: row.TemplateTests, Selectors: []string{}, Cases: []quality.TemplateCase{}, Blocks: []quality.TemplateBlock{}, Gaps: append([]quality.TemplateGap{}, plan.Gaps...)}
	seen := map[string]bool{}
	caseIDs := map[string]bool{}
	for _, test := range row.TemplateTests {
		if test.Selector != "" && !seen[test.Selector] {
			data.Selectors = append(data.Selectors, test.Selector)
			seen[test.Selector] = true
		}
		for _, m := range test.Cases {
			caseIDs[m.TestCase] = true
		}
	}
	for _, test := range plan.Tests {
		if caseIDs[test.TestCase] {
			data.Cases = append(data.Cases, quality.TemplateCase{TestCase: test.TestCase, Title: test.Title, Stories: test.Stories, Criteria: test.Criteria, Reasons: test.Reasons})
		}
	}
	for _, block := range row.Blocks {
		data.Blocks = append(data.Blocks, quality.TemplateBlock{ExecutionBlock: block.ExecutionBlock, Current: block.Current, Issues: block.Issues, SelectedTests: block.SelectedTests})
	}
	return data
}
func templateFailure(plan *ReviewTestPlan, row *ExecutionSelection, err error) {
	row.TemplateCurrent = false
	row.TemplateIssues = append(row.TemplateIssues, err.Error())
	plan.Gaps = append(plan.Gaps, TestPlanGap{Code: "execution_template_error", Target: row.Source, Message: err.Error()})
	plan.Complete = false
}

// finalizeBankTemplates interpolates data, not commands. Every output byte
// belongs to an authored template; the CLI adds no wrappers, prose or format.
func finalizeBankTemplates(plan *ReviewTestPlan) {
	eligible := func(row *ExecutionSelection) bool {
		return row.Template != "" && row.TemplateCurrent && len(row.TemplateTests) > 0
	}
	// Resolve binding failures before building outputs so successful banks also
	// see the resulting partial status/gaps. Nothing is written to stdout here.
	for i := range plan.Execution {
		row := &plan.Execution[i]
		if !eligible(row) {
			continue
		}
		if _, err := quality.RenderBankTemplate(row.Template, bankTemplateData(plan, row)); err != nil {
			templateFailure(plan, row, err)
		}
	}
	for i := range plan.Execution {
		row := &plan.Execution[i]
		if !eligible(row) {
			continue
		}
		data := bankTemplateData(plan, row)
		output, err := quality.RenderBankTemplate(row.Template, data)
		if err != nil {
			templateFailure(plan, row, err)
			continue
		}
		row.Output = output
		plan.Commands = append(plan.Commands, output)
		caseIDs := map[string]bool{}
		for _, c := range data.Cases {
			caseIDs[c.TestCase] = true
		}
		for j := range plan.Tests {
			if caseIDs[plan.Tests[j].TestCase] {
				plan.Tests[j].Commands = append(plan.Tests[j].Commands, TestPlanCommand{Command: output, Source: row.Source + "#template"})
			}
		}
	}
}
func QualityExecOutput(plan ReviewTestPlan) (string, error) {
	for _, gap := range plan.Gaps {
		if gap.Code == "execution_template_error" || gap.Code == "missing_execution_template" {
			return "", fmt.Errorf("cannot emit Quality instructions: %s: %s; inspect quality list --json", gap.Target, gap.Message)
		}
	}
	var out strings.Builder
	for _, row := range plan.Execution {
		if row.Bank == "" && len(row.Blocks) > 0 {
			return "", fmt.Errorf("execution source %s has no bank output template; author one with quality bank set", row.Source)
		}
		out.WriteString(row.Output)
	}
	return out.String(), nil
}
