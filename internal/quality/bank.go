package quality

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/qualityid"
	"github.com/twentyideas/changesaga/internal/store"
)

const BankSchemaURL = "https://changesaga.dev/schema/v5/test-bank.schema.json"

// TestBank is one authored automation context, independent of product features.
// Its entries may implement the same canonical case on different platforms.
// Blocks retain the execution documentation's ordered shell semantics.
type TestBank struct {
	Schema       string              `json:"$schema"`
	Version      int                 `json:"version"`
	ID           string              `json:"id"`
	Title        string              `json:"title"`
	Platform     string              `json:"platform"`
	Runtime      string              `json:"runtime,omitempty"`
	Description  string              `json:"description,omitempty"`
	Template     string              `json:"template,omitempty"`
	TemplateCode []coderef.Reference `json:"template_code,omitempty"`
	Tests        []AutomatedTest     `json:"tests"`
	Blocks       []ExecutionBlock    `json:"blocks,omitempty"`
}
type AutomatedTest struct {
	ID                      string              `json:"id"`
	Title                   string              `json:"title"`
	Selector                string              `json:"selector,omitempty"`
	Level                   string              `json:"level"`
	State                   LifecycleState      `json:"state,omitempty"`
	Cases                   []ExecutionMapping  `json:"cases"`
	Code                    []coderef.Reference `json:"code"`
	ImplementationUnderTest []coderef.Reference `json:"implementation_under_test,omitempty"`
}

func BankTarget(sagaID, id string) string { return "urn:change-saga:" + sagaID + ":test-bank:" + id }
func AutomatedTestTarget(sagaID, bank, id string) string {
	return BankTarget(sagaID, bank) + ":automated-test:" + id
}
func BankPath(id string) string { return RootDir + "/banks/" + id + ".json" }
func (bank TestBank) FindTest(id string) *AutomatedTest {
	for i := range bank.Tests {
		if bank.Tests[i].ID == id {
			return &bank.Tests[i]
		}
	}
	return nil
}
func (test AutomatedTest) Active() bool {
	return test.State == "" || test.State == StateActive || test.State == StateProposed
}

// BankExecution is a read projection, not a persisted second copy. Case maps
// remain authored on automated entries; each invocation references entry IDs.
func BankExecution(bank TestBank) Execution {
	e := Execution{Schema: ExecutionSchemaURL, Version: Version, Title: bank.Title, ID: bank.ID, Platform: bank.Platform, Bank: &bank, Blocks: []ExecutionBlock{}}
	for _, block := range bank.Blocks {
		b := block
		b.Tests = nil
		b.Code = append([]coderef.Reference{}, block.Code...)
		seen := map[string]bool{}
		for _, id := range block.AutomatedTests {
			if test := bank.FindTest(id); test != nil {
				for _, m := range test.Cases {
					key := m.TestCase + "\x00" + m.TestRevision
					if !seen[key] {
						b.Tests = append(b.Tests, m)
						seen[key] = true
					}
				}
			}
		}
		e.Blocks = append(e.Blocks, b)
	}
	return e
}
func ValidateBank(bank TestBank, sagaID string) error {
	if bank.Schema != BankSchemaURL || bank.Version != Version || !qualityid.ValidID(bank.ID) || strings.TrimSpace(bank.Title) == "" || !qualityid.ValidID(bank.Platform) {
		return fmt.Errorf("bank requires schema, version, stable id, title and platform")
	}
	if bank.Blocks == nil && bank.Template == "" {
		return fmt.Errorf("bank requires an explicit blocks array; use [] for missing instructions")
	}
	if len(bank.TemplateCode) > MaxReferencesPerRecord {
		return fmt.Errorf("too many template dependencies")
	}
	if bank.Tests == nil || len(bank.Tests) > MaxTestCases {
		return fmt.Errorf("bank requires a bounded tests array")
	}
	seen := map[string]bool{}
	for _, test := range bank.Tests {
		if !qualityid.ValidID(test.ID) || seen[test.ID] || strings.TrimSpace(test.Title) == "" {
			return fmt.Errorf("automated test requires unique stable id and title")
		}
		seen[test.ID] = true
		if test.Level != "unit" && test.Level != "integration" && test.Level != "e2e" {
			return fmt.Errorf("automated test %s requires explicit unit/integration/e2e level", test.ID)
		}
		if test.State != "" && !validLifecycleState(test.State) {
			return fmt.Errorf("invalid automated test lifecycle")
		}
		if len(test.Cases) == 0 || len(test.Cases) > MaxTestCases || len(test.Code) == 0 || len(test.Code) > MaxReferencesPerRecord || len(test.ImplementationUnderTest) > MaxReferencesPerRecord {
			return fmt.Errorf("automated test %s requires bounded case mappings and exact test code", test.ID)
		}
		for _, ref := range append(append([]coderef.Reference{}, test.Code...), test.ImplementationUnderTest...) {
			if err := coderef.Validate(ref); err != nil {
				return err
			}
		}
		// Reuse exact canonical case/pin/step validation, without a shell requirement.
		definition := Execution{Schema: ExecutionSchemaURL, Version: Version, Title: test.Title, Blocks: []ExecutionBlock{{ID: test.ID, Kind: "invocation", Prose: test.Title, Tests: test.Cases}}}
		if err := ValidateExecution(definition, sagaID); err != nil {
			return err
		}
	}
	for _, b := range bank.Blocks {
		if len(b.Tests) > 0 {
			return fmt.Errorf("bank blocks reference automated_tests; canonical case maps belong on entries")
		}
		if b.Kind == "invocation" && len(b.AutomatedTests) == 0 {
			return fmt.Errorf("invocation %s must reference automated_tests", b.ID)
		}
		if b.Kind != "invocation" && len(b.AutomatedTests) > 0 {
			return fmt.Errorf("only invocation blocks reference automated_tests")
		}
		ids := map[string]bool{}
		for _, id := range b.AutomatedTests {
			if !seen[id] || ids[id] {
				return fmt.Errorf("block %s has unknown/duplicate automated test %s", b.ID, id)
			}
			ids[id] = true
		}
	}
	e := BankExecution(bank)
	// Different entries can pin different versions of one case; validate each
	// entry independently above and deduplicate only the invocation projection.
	for i := range e.Blocks {
		seen := map[string]bool{}
		maps := []ExecutionMapping{}
		for _, m := range e.Blocks[i].Tests {
			if !seen[m.TestCase] {
				maps = append(maps, m)
				seen[m.TestCase] = true
			}
		}
		e.Blocks[i].Tests = maps
	}
	if err := ValidateExecution(e, sagaID); err != nil {
		return err
	}
	for _, ref := range bank.TemplateCode {
		if err := coderef.Validate(ref); err != nil {
			return err
		}
	}
	return ValidateBankTemplate(bank)
}
func loadBanks(doc *Document) error {
	dir := filepath.Join(doc.Root, RootDir, "banks")
	present, err := realDirectory(dir)
	if err != nil || !present {
		return err
	}
	entries, err := boundedReadDir(dir, 1000)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".json" {
			return fmt.Errorf("test banks must be regular JSON files")
		}
		var bank TestBank
		if err := readStrictJSON(filepath.Join(dir, entry.Name()), &bank); err != nil {
			return err
		}
		if bank.ID != strings.TrimSuffix(entry.Name(), ".json") {
			return fmt.Errorf("bank id must match filename")
		}
		if err := ValidateBank(bank, doc.SagaID); err != nil {
			return fmt.Errorf("bank %s: %w", bank.ID, err)
		}
		doc.Banks = append(doc.Banks, bank)
		doc.Executions = append(doc.Executions, BankExecution(bank))
	}
	return nil
}
func SetBank(root string, bank TestBank, dry bool) (MutationResult, error) {
	var result MutationResult
	write := func(doc *Document) error {
		if err := ValidateBank(bank, doc.SagaID); err != nil {
			return err
		}
		result = singleResult(BankTarget(doc.SagaID, bank.ID), BankPath(bank.ID), nil, false)
		if dry {
			return nil
		}
		var rollback dirRollback
		dir, err := rollback.ensure(doc.Root, filepath.Join(RootDir, "banks"))
		if err != nil {
			rollback.undo()
			return err
		}
		if err := store.WriteJSON(filepath.Join(dir, bank.ID+".json"), bank, false); err != nil {
			rollback.undo()
			return err
		}
		return nil
	}
	if dry {
		doc, err := Load(root)
		if err != nil {
			return result, err
		}
		err = write(&doc)
		return result, err
	}
	err := mutate(root, write)
	return result, err
}

// BankTestMappingIssues checks the authored case/step association independently
// of source and product-evidence currency, so stale candidates remain discoverable.
func BankTestMappingIssues(doc Document, test AutomatedTest, mapping ExecutionMapping, criterion string) []string {
	b := ExecutionBlock{Tests: []ExecutionMapping{mapping}}
	reasons := append([]string{}, ExecutionIssues(doc, Execution{}, b, func(coderef.Reference) bool { return true })[mapping.TestCase]...)
	if !test.Active() {
		reasons = append(reasons, "automated implementation is inactive")
	}
	var canonical *TestCase
	for i := range doc.TestCases {
		u, _ := qualityid.TestCase(doc.SagaID, doc.TestCases[i].Identity.ID)
		if u == mapping.TestCase {
			canonical = &doc.TestCases[i]
			break
		}
	}
	if canonical != nil && canonical.CurrentRevision != nil && len(mapping.Steps) > 0 {
		relevant := criterion == ""
		explicit := false
		for _, step := range canonical.CurrentRevision.Steps {
			explicit = explicit || len(step.Criteria) > 0
		}
		if !explicit && criterion != "" {
			relevant = true
			for _, step := range canonical.CurrentRevision.Steps {
				relevant = relevant && executionContains(mapping.Steps, step.ID)
			}
			if !relevant {
				reasons = append(reasons, "partial automated step mapping has no criterion-specific assertion links")
			}
		}
		for _, id := range mapping.Steps {
			found := false
			for _, step := range canonical.CurrentRevision.Steps {
				if step.ID == id {
					found = true
					if criterion != "" {
						for _, c := range step.Criteria {
							relevant = relevant || c == criterion
						}
					}
				}
			}
			if !found {
				reasons = append(reasons, "automated mapping names a missing canonical step: "+id)
			}
		}
		if !relevant && explicit {
			reasons = append(reasons, "automated implementation does not map this criterion's assertion step")
		}
	}
	return executionUnique(reasons)
}

// BankTestIssues retains missing/stale mappings and exact source uncertainty.
// It never consults a canonical case's legacy platform/level or run history.
func BankTestIssues(doc Document, bank TestBank, test AutomatedTest, mapping ExecutionMapping, criterion string, resolve func(coderef.Reference) bool) []string {
	reasons := BankTestMappingIssues(doc, test, mapping, criterion)
	for i := range doc.TestCases {
		u, _ := qualityid.TestCase(doc.SagaID, doc.TestCases[i].Identity.ID)
		if u == mapping.TestCase {
			reasons = append(reasons, canonicalProductIssues(doc, &doc.TestCases[i], mapping, criterion, resolve)...)
			break
		}
	}
	if len(test.Code) == 0 {
		reasons = append(reasons, "missing current test_implementation evidence")
	}
	for _, role := range []struct {
		name string
		code []coderef.Reference
	}{{"test_implementation", test.Code}, {"implementation_under_test", test.ImplementationUnderTest}} {
		for _, ref := range role.code {
			if resolve == nil || !resolve(ref) {
				reasons = append(reasons, "stale "+role.name+" source: "+ref.Location().String())
			}
		}
	}
	return executionUnique(reasons)
}
func ResolveBankTestIssues(ctx context.Context, doc Document, bank TestBank, test AutomatedTest, mapping ExecutionMapping, criterion string, resolver coverage.Resolver, head string) []string {
	return BankTestIssues(doc, bank, test, mapping, criterion, func(ref coderef.Reference) bool {
		if resolver == nil {
			return false
		}
		at := resolver.Resolve(ctx, ref, head)
		return at.Current() && !at.Provisional
	})
}
func (e Execution) Target(sagaID string) string {
	if e.Bank != nil {
		return BankTarget(sagaID, e.ID)
	}
	return ExecutionTarget(sagaID, e.Feature)
}
func (e Execution) Path() string {
	if e.Bank != nil {
		return BankPath(e.ID)
	}
	return ExecutionPath(e.Feature)
}
func (e Execution) Key() string {
	if e.Bank != nil {
		return e.ID
	}
	return e.Feature
}

// Preserve explicit empty documentation arrays on old banks while allowing a
// template-only bank to omit blocks altogether.
func (bank TestBank) MarshalJSON() ([]byte, error) {
	type plain TestBank
	value := struct {
		plain
		Blocks *[]ExecutionBlock `json:"blocks,omitempty"`
	}{plain: plain(bank)}
	if bank.Blocks != nil {
		value.Blocks = &bank.Blocks
	}
	return json.Marshal(value)
}

// Canonical product evidence remains a dependency of the case's implementations.
// Test-source evidence is implementation-specific; another platform's old test
// source does not override the explicitly authored bank source.
func canonicalProductIssues(doc Document, canonical *TestCase, mapping ExecutionMapping, criterion string, resolve func(coderef.Reference) bool) []string {
	issues := []string{}
	if canonical == nil || canonical.CurrentRevision == nil {
		return issues
	}
	pin, _ := qualityid.Revision(doc.SagaID, canonical.Identity.ID, canonical.CurrentRevision.ID)
	explicit := false
	for _, step := range canonical.CurrentRevision.Steps {
		explicit = explicit || len(step.Criteria) > 0
	}
	for _, evidence := range canonical.Evidence {
		eid, _ := qualityid.Evidence(doc.SagaID, canonical.Identity.ID, evidence.ID)
		if evidence.Role != EvidenceImplementationUnderTest || !executionContains(canonical.EvidenceHeads, eid) {
			continue
		}
		if len(evidence.Steps) > 0 {
			relevant := false
			for _, step := range canonical.CurrentRevision.Steps {
				if executionContains(evidence.Steps, step.ID) && (len(mapping.Steps) == 0 || executionContains(mapping.Steps, step.ID)) && (criterion == "" || !explicit || executionContains(step.Criteria, criterion)) {
					relevant = true
				}
			}
			if !relevant {
				continue
			}
		}
		if evidence.TestRevision != pin {
			issues = append(issues, "stale implementation_under_test definition pin: "+eid)
		}
		for _, ref := range evidence.Code {
			if resolve == nil || !resolve(ref) {
				issues = append(issues, "stale implementation_under_test source: "+ref.Location().String())
			}
		}
	}
	return executionUnique(issues)
}

func executionContains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
