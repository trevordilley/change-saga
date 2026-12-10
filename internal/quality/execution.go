package quality

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/qualityid"
	"github.com/twentyideas/changesaga/internal/store"
)

// Execution is current, Git-owned documentation. Blocks are read in authored
// order; there is no scheduler, execution state, environment store, or result.
// Each document is one shell session rooted at the source checkout. Cwd is a
// per-block subshell; shell state otherwise persists between blocks.
type Execution struct {
	Schema   string           `json:"$schema"`
	Version  int              `json:"version"`
	Title    string           `json:"title"`
	Blocks   []ExecutionBlock `json:"blocks"`
	Feature  string           `json:"-"`
	ID       string           `json:"-"`
	Platform string           `json:"-"`
	Bank     *TestBank        `json:"-"`
}

type ExecutionBlock struct {
	ID             string              `json:"id"`
	Kind           string              `json:"kind"`            // instructions, setup, invocation, cleanup
	Prose          string              `json:"prose,omitempty"` // Markdown, including links to external instructions
	Shell          string              `json:"shell,omitempty"` // POSIX shell, inert until a person uses the emitted script
	Cwd            string              `json:"cwd,omitempty"`   // source-checkout relative; empty inherits the session cwd
	Tests          []ExecutionMapping  `json:"tests,omitempty"`
	AutomatedTests []string            `json:"automated_tests,omitempty"`
	Needs          []string            `json:"needs,omitempty"` // earlier blocks to include; original array order is authoritative
	Code           []coderef.Reference `json:"code,omitempty"`  // exact dependencies of this block only
}

type ExecutionMapping struct {
	TestCase     string   `json:"test_case"`
	Steps        []string `json:"steps,omitempty"`
	TestRevision string   `json:"test_revision"` // exact content pin, never refreshed on reads
}

func ExecutionTarget(sagaID, feature string) string {
	return "urn:change-saga:" + sagaID + ":quality-execution:" + feature
}
func ExecutionPath(feature string) string {
	return filepath.ToSlash(filepath.Join("___features", feature+".feature", RootDir, "execution.json"))
}

func loadExecution(doc *Document, feature applayout.Feature) error {
	if feature.ID == "" {
		return nil
	}
	path := filepath.Join(feature.Dir, RootDir, "execution.json")
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("execution must be a regular file")
	}
	var value Execution
	if err := readStrictJSON(path, &value); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := ValidateExecution(value, doc.SagaID); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	value.Feature = feature.ID
	doc.Executions = append(doc.Executions, value)
	return nil
}

func ValidateExecution(value Execution, sagaID string) error {
	if value.Schema != ExecutionSchemaURL || value.Version != Version || strings.TrimSpace(value.Title) == "" {
		return fmt.Errorf("execution requires its schema, version 5 and title")
	}
	if value.Blocks == nil || len(value.Blocks) > MaxStepsPerRevision {
		return fmt.Errorf("execution requires a bounded blocks array")
	}
	seen := map[string]bool{}
	for _, b := range value.Blocks {
		if value.Bank == nil && len(b.AutomatedTests) > 0 {
			return fmt.Errorf("automated_tests mappings require a project test bank")
		}
		if !qualityid.ValidID(b.ID) || seen[b.ID] {
			return fmt.Errorf("execution block %q requires a unique stable id", b.ID)
		}
		seenNeeds := map[string]bool{}
		for _, need := range b.Needs {
			if seenNeeds[need] {
				return fmt.Errorf("block %s repeats prerequisite %s", b.ID, need)
			}
			seenNeeds[need] = true
			if !seen[need] {
				return fmt.Errorf("block %s needs an earlier block, got %q", b.ID, need)
			}
		}
		if len(b.Needs) > MaxStepsPerRevision {
			return fmt.Errorf("too many block dependencies")
		}
		seen[b.ID] = true
		switch b.Kind {
		case "instructions", "setup", "invocation", "cleanup":
		default:
			return fmt.Errorf("block %s: invalid kind", b.ID)
		}
		if strings.TrimSpace(b.Prose) == "" && strings.TrimSpace(b.Shell) == "" {
			return fmt.Errorf("block %s requires prose or shell", b.ID)
		}
		if b.Kind == "instructions" && b.Shell != "" {
			return fmt.Errorf("instructions block %s cannot have shell", b.ID)
		}
		if b.Cwd != "" && b.Cwd != "." {
			if err := coderef.ValidatePath(b.Cwd); err != nil {
				return fmt.Errorf("block %s cwd: %w", b.ID, err)
			}
		}
		if len(b.Tests) > MaxTestCases || len(b.Code) > MaxReferencesPerRecord {
			return fmt.Errorf("block %s exceeds reference limits", b.ID)
		}
		if b.Kind != "invocation" && len(b.Tests) > 0 {
			return fmt.Errorf("only invocation blocks map test cases")
		}
		if b.Kind == "invocation" && len(b.Tests) == 0 {
			return fmt.Errorf("invocation %s requires explicit tests", b.ID)
		}
		mapped := map[string]bool{}
		for _, m := range b.Tests {
			ref, err := qualityid.Parse(m.TestCase)
			if err != nil || ref.Kind != qualityid.KindTestCase || ref.SagaID != sagaID || mapped[m.TestCase] {
				return fmt.Errorf("block %s: invalid or duplicate test_case %q", b.ID, m.TestCase)
			}
			stepIDs := map[string]bool{}
			for _, id := range m.Steps {
				if !qualityid.ValidID(id) || stepIDs[id] {
					return fmt.Errorf("invalid mapped canonical step")
				}
				stepIDs[id] = true
			}
			mapped[m.TestCase] = true
			if !currentrecord.ValidDigest(m.TestRevision) {
				return fmt.Errorf("block %s: test_revision must be an exact test content digest", b.ID)
			}
		}
		for _, ref := range b.Code {
			if err := coderef.Validate(ref); err != nil {
				return err
			}
		}
	}
	return nil
}

// SetExecution replaces only this feature's current document under the ordinary
// Saga mutation lock. It retains authored pins verbatim, including stale pins.
func SetExecution(root, feature string, value Execution, dryRun bool) (MutationResult, error) {
	if feature == "" {
		return MutationResult{}, fmt.Errorf("legacy execution requires a feature; use a project test bank")
	}
	var result MutationResult
	if dryRun {
		doc, err := Load(root)
		if err != nil {
			return result, err
		}
		if _, err = doc.feature(feature); err != nil {
			return result, err
		}
		if err = ValidateExecution(value, doc.SagaID); err != nil {
			return result, err
		}
		return singleResult(ExecutionTarget(doc.SagaID, feature), ExecutionPath(feature), nil, false), nil
	}
	err := mutate(root, func(doc *Document) error {
		f, err := doc.feature(feature)
		if err != nil {
			return err
		}
		if err := ValidateExecution(value, doc.SagaID); err != nil {
			return err
		}
		result = singleResult(ExecutionTarget(doc.SagaID, feature), ExecutionPath(feature), nil, false)
		var rollback dirRollback
		dir, err := rollback.ensure(doc.Root, filepath.Join(filepath.FromSlash(f.Rel), RootDir))
		if err != nil {
			rollback.undo()
			return err
		}
		if err := store.WriteJSON(filepath.Join(dir, "execution.json"), value, false); err != nil {
			rollback.undo()
			return err
		}
		return nil
	})
	return result, err
}

// ExecutionIssues is shared by selection, query, status and the native reader.
// The caller resolves code with the existing exact-source currency machinery.
// A mapping changes currency only with its own test or block dependencies.
func ExecutionIssues(doc Document, e Execution, b ExecutionBlock, resolve func(coderef.Reference) bool) map[string][]string {
	issues := map[string][]string{}
	codeIssues := []string{}
	for _, ref := range b.Code {
		if resolve == nil || !resolve(ref) {
			codeIssues = append(codeIssues, "stale execution dependency: "+ref.Location().String())
		}
	}
	issues[""] = codeIssues
	for _, m := range b.Tests {
		reasons := append([]string{}, codeIssues...)
		var test *TestCase
		for i := range doc.TestCases {
			if doc.TestCases[i].CurrentRevision != nil && doc.TestCases[i].CurrentRevision.TestCase == m.TestCase {
				test = &doc.TestCases[i]
				break
			}
		}
		if test == nil {
			reasons = append(reasons, "missing or conflicted test definition")
		} else {
			pin, _ := qualityid.Revision(doc.SagaID, test.Identity.ID, test.CurrentRevision.ID)
			if m.TestRevision != pin {
				reasons = append(reasons, "execution mapping pins an earlier test definition")
			}
			if test.CurrentLifecycle == nil || test.CurrentLifecycle.State == StateRetired || test.CurrentLifecycle.State == StateDeprecated {
				reasons = append(reasons, "test lifecycle is inactive or unresolved")
			}
		}
		issues[m.TestCase] = executionUnique(append(issues[m.TestCase], reasons...))
	}
	return issues
}

// ExecutionCurrency evaluates a document once, composing only declared block
// prerequisites and shared setup/instructions/cleanup. It does not treat an
// unrelated invocation's test pin as a dependency of its siblings.
func ExecutionCurrency(doc Document, e Execution, resolve func(coderef.Reference) bool) map[string]map[string][]string {
	result := map[string]map[string][]string{}
	for _, b := range e.Blocks {
		issues := ExecutionIssues(doc, e, b, resolve)
		if e.Bank != nil {
			for _, id := range b.AutomatedTests {
				if test := e.Bank.FindTest(id); test != nil {
					for _, m := range test.Cases {
						reasons := BankTestIssues(doc, *e.Bank, *test, m, "", func(coderef.Reference) bool { return true })
						issues[m.TestCase] = executionUnique(append(issues[m.TestCase], reasons...))
					}
				}
			}
		}
		inherited := []string{}
		for _, need := range b.Needs {
			for _, why := range result[need] {
				inherited = append(inherited, why...)
			}
		}
		issues[""] = executionUnique(append(issues[""], inherited...))
		for _, m := range b.Tests {
			issues[m.TestCase] = executionUnique(append(issues[m.TestCase], inherited...))
		}
		result[b.ID] = issues
	}
	shared := []string{}
	for _, b := range e.Blocks {
		if b.Kind != "invocation" {
			shared = append(shared, result[b.ID][""]...)
		}
	}
	shared = executionUnique(shared)
	for _, b := range e.Blocks {
		if b.Kind == "invocation" {
			for _, m := range b.Tests {
				result[b.ID][m.TestCase] = executionUnique(append(result[b.ID][m.TestCase], shared...))
			}
		}
	}
	return result
}
func executionUnique(values []string) []string {
	set := map[string]bool{}
	for _, v := range values {
		set[v] = true
	}
	result := []string{}
	for v := range set {
		result = append(result, v)
	}
	sort.Strings(result)
	return result
}
func ResolveExecutionCurrency(ctx context.Context, doc Document, e Execution, resolver coverage.Resolver, head string) map[string]map[string][]string {
	return ExecutionCurrency(doc, e, func(ref coderef.Reference) bool {
		if resolver == nil {
			return false
		}
		at := resolver.Resolve(ctx, ref, head)
		return at.Current() && !at.Provisional
	})
}
