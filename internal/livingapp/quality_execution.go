package livingapp

import (
	"context"
	"fmt"
	"strings"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/quality"
)

// ExecutionSelection preserves each document's single shell session and block
// order. An invocation is included once even when it maps several selected cases.
// Identical text in different documents/blocks is intentionally distinct context.
type ExecutionSelection struct {
	Source          string                   `json:"source"`
	Feature         string                   `json:"feature"`
	Title           string                   `json:"title"`
	Bank            string                   `json:"bank,omitempty"`
	Platform        string                   `json:"platform,omitempty"`
	Runtime         string                   `json:"runtime,omitempty"`
	Template        string                   `json:"template,omitempty"`
	TemplateCurrent bool                     `json:"template_current"`
	TemplateTests   []quality.TemplateTest   `json:"template_tests,omitempty"`
	TemplateIssues  []string                 `json:"template_issues"`
	Output          string                   `json:"output,omitempty"`
	Blocks          []SelectedExecutionBlock `json:"blocks"`
}
type SelectedExecutionBlock struct {
	quality.ExecutionBlock
	Current       bool     `json:"current"`
	Issues        []string `json:"issues"`
	SelectedTests []string `json:"selected_tests"`
}

func (s *session) mapExecutions(ctx context.Context, plan *ReviewTestPlan, resolver coverage.Resolver, head string, all bool) {
	selected := map[string]*PlannedTest{}
	for i := range plan.Tests {
		selected[plan.Tests[i].TestCase] = &plan.Tests[i]
		plan.Tests[i].Commands = []TestPlanCommand{}
	}
	mapped := map[string]bool{}
	gap := func(code, target, message string) {
		plan.Gaps = append(plan.Gaps, TestPlanGap{Code: code, Target: target, Message: message})
	}
	plan.Execution = []ExecutionSelection{}
	plan.Commands = []string{}
	for _, e := range s.quality.Executions {
		row := ExecutionSelection{Source: e.Target(s.quality.SagaID), Feature: e.Feature, Title: e.Title, Blocks: []SelectedExecutionBlock{}}
		if e.Bank != nil {
			row.Runtime = e.Bank.Runtime
			row.Template = e.Bank.Template
			row.TemplateCurrent = e.Bank.Template != ""
			row.TemplateIssues = []string{}
			for _, ref := range e.Bank.TemplateCode {
				at := resolver.Resolve(ctx, ref, head)
				if !at.Current() || at.Provisional {
					row.TemplateCurrent = false
					row.TemplateIssues = append(row.TemplateIssues, "stale template dependency: "+ref.Location().String())
				}
			}
			for _, entry := range e.Bank.Tests {
				eligible := false
				mappings := []quality.ExecutionMapping{}
				for _, m := range entry.Cases {
					if selected[m.TestCase] != nil && len(quality.BankTestIssues(s.quality, *e.Bank, entry, m, "", func(qualityRef coderef.Reference) bool { return true })) == 0 {
						eligible = true
						mappings = append(mappings, m)
					}
				}
				if eligible {
					entry.Cases = mappings
					issues := []string{}
					for _, m := range entry.Cases {
						if selected[m.TestCase] != nil {
							issues = append(issues, quality.ResolveBankTestIssues(ctx, s.quality, *e.Bank, entry, m, "", resolver, head)...)
						}
					}
					row.TemplateTests = append(row.TemplateTests, quality.TemplateTest{AutomatedTest: entry, Current: len(issues) == 0, Issues: uniqueSorted(issues)})
				}
			}
			row.Bank = e.ID
			row.Platform = e.Platform
		}
		relevant := all || len(row.TemplateTests) > 0
		for _, b := range e.Blocks {
			for _, m := range b.Tests {
				if selected[m.TestCase] != nil {
					relevant = true
				}
			}
		}
		if !relevant {
			continue
		}
		// Inclusion closure only: dependencies must precede the block. There is
		// no scheduling or guessed ordering; the document remains the script.
		needed := map[string]bool{}
		for _, b := range e.Blocks {
			if b.Kind != "invocation" {
				needed[b.ID] = true
			}
			for _, m := range b.Tests {
				if selected[m.TestCase] != nil {
					needed[b.ID] = true
				}
			}
		}
		for i := len(e.Blocks) - 1; i >= 0; i-- {
			b := e.Blocks[i]
			if needed[b.ID] {
				for _, need := range b.Needs {
					needed[need] = true
				}
			}
		}
		currency := quality.ResolveExecutionCurrency(ctx, s.quality, e, resolver, head)
		for _, b := range e.Blocks {
			if !needed[b.ID] {
				continue
			}
			issues := currency[b.ID]
			block := SelectedExecutionBlock{ExecutionBlock: b, Current: true, Issues: []string{}, SelectedTests: []string{}}
			if b.Kind == "invocation" {
				for _, m := range b.Tests {
					if selected[m.TestCase] == nil {
						continue
					}
					block.SelectedTests = append(block.SelectedTests, m.TestCase)
					why := issues[m.TestCase]
					if len(why) > 0 {
						gap("stale_execution_mapping", row.Source+"#"+b.ID, m.TestCase+": "+strings.Join(why, "; "))
						block.Issues = append(block.Issues, why...)
						continue
					}
					if strings.TrimSpace(b.Shell) == "" && row.Template == "" {
						gap("instructions_only", m.TestCase, "Execution mapping refers to prose instructions; no runnable shell is authored.")
						continue
					}

				}
				if len(block.SelectedTests) == 0 {
					for _, m := range b.Tests {
						block.Issues = append(block.Issues, issues[m.TestCase]...)
					}
					if len(block.Issues) > 0 {
						gap("stale_execution_dependency", row.Source+"#"+b.ID, strings.Join(block.Issues, "; "))
					}
				}
			} else {
				block.Issues = append(block.Issues, issues[""]...)
			}
			if b.Kind == "invocation" {
				for _, m := range b.Tests {
					exists := false
					for _, test := range s.quality.TestCases {
						exists = exists || test.CurrentRevision != nil && test.CurrentRevision.TestCase == m.TestCase
					}
					if !exists {
						gap("invalid_execution_link", row.Source+"#"+b.ID, "Missing or conflicted canonical test case: "+m.TestCase)
						block.Issues = append(block.Issues, "unresolved test mapping: "+m.TestCase)
					}
				}
			}
			block.Issues = uniqueSorted(block.Issues)
			block.Current = len(block.Issues) == 0
			if e.Bank == nil && row.Template == "" && block.Current && b.Kind == "invocation" && strings.TrimSpace(b.Shell) != "" {
				for _, u := range block.SelectedTests {
					mapped[u] = true
					selected[u].Commands = append(selected[u].Commands, TestPlanCommand{Command: b.Shell, Source: row.Source + "#" + b.ID, Cwd: b.Cwd})
				}
			}
			row.Blocks = append(row.Blocks, block)
			if e.Bank == nil && row.Template == "" && block.Current && b.Shell != "" {
				plan.Commands = append(plan.Commands, b.Shell)
			}
		}
		if e.Bank != nil {
			if row.Template == "" {
				gap("missing_execution_template", row.Source, "This bank has no authored output template; quality exec has nothing to interpolate.")
			}
			for _, issue := range row.TemplateIssues {
				gap("stale_execution_template", row.Source, issue)
			}
			if row.Template != "" {
				if row.TemplateCurrent {
					for _, entry := range row.TemplateTests {
						for _, m := range entry.Cases {
							if selected[m.TestCase] != nil {
								mapped[m.TestCase] = true
							}
						}
					}
				}
			}
		}
		plan.Execution = append(plan.Execution, row)
	}
	for _, test := range plan.Tests {
		if !mapped[test.TestCase] {
			gap("missing_command", test.TestCase, "No current authored invocation or bank output template maps this exact test definition; inspect selection gaps.")
		}
	}
}

// TestPlanScript is the legacy ordered-block helper; quality exec does not use it.
// It emits only and never invokes a shell. Each document is isolated
// from the others while setup variables/functions persist within its session.
// All prose and gaps survive as comments. Cwd applies to one block, never leaks.
func TestPlanScript(plan ReviewTestPlan) string {
	var out strings.Builder
	out.WriteString("#!/bin/sh\n# Authored Quality instructions; selection is not proof of correctness.\n# Start in the source checkout. Review requirements and gaps before use.\n")
	comment := func(value string) {
		for _, line := range strings.Split(value, "\n") {
			fmt.Fprintf(&out, "# %s\n", line)
		}
	}
	for _, gap := range plan.Gaps {
		comment(gap.Code + ": " + gap.Target + " — " + gap.Message)
	}
	// Completeness is reported through CLI exit status and comments. The caller
	// chooses whether to use a partial selection; emission adds no execution policy.
	out.WriteString("saga_source_root=$PWD\n")
	for _, e := range plan.Execution {
		comment(e.Title + " — " + e.Source)
		out.WriteString("(\nset -e\ncd \"$saga_source_root\"\n")
		for _, b := range e.Blocks {
			comment(b.Kind + ": " + b.ID)
			if b.Prose != "" {
				comment(b.Prose)
			}
			for _, issue := range b.Issues {
				comment(issue)
			}
			if !b.Current || b.Shell == "" {
				continue
			}
			if b.Cwd != "" {
				fmt.Fprintf(&out, "(\ncd \"$saga_source_root\"/%s\n%s\n)\n", shellQuote(b.Cwd), b.Shell)
			} else {
				out.WriteString(b.Shell + "\n")
			}
		}
		out.WriteString(")\nsaga_execution_status=$?\nif [ \"$saga_execution_status\" -ne 0 ]; then exit \"$saga_execution_status\"; fi\n")
	}
	return out.String()
}
func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
