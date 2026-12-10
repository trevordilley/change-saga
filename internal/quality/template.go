package quality

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/twentyideas/changesaga/internal/coderef"
	"io"
	"strings"
	"text/template"
)

// TemplateData is the documented, inert interpolation contract. Values come
// from authored mappings and selection; templates have no filesystem/exec API.
type TemplateData struct {
	Bank      TemplateBank    `json:"bank"`
	Against   string          `json:"against"`
	Head      string          `json:"head"`
	Complete  bool            `json:"complete"`
	Tests     []TemplateTest  `json:"tests"`
	Selectors []string        `json:"selectors"`
	Cases     []TemplateCase  `json:"cases"`
	Blocks    []TemplateBlock `json:"blocks"`
	Gaps      []TemplateGap   `json:"gaps"`
}
type TemplateBank struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Platform string `json:"platform"`
	Runtime  string `json:"runtime"`
}
type TemplateTest struct {
	AutomatedTest
	Current bool     `json:"current"`
	Issues  []string `json:"issues"`
}
type TemplateCase struct {
	TestCase string   `json:"test_case"`
	Title    string   `json:"title"`
	Stories  []string `json:"stories"`
	Criteria []string `json:"criteria"`
	Reasons  []string `json:"reasons"`
}
type TemplateBlock struct {
	ExecutionBlock
	Current       bool     `json:"current"`
	Issues        []string `json:"issues"`
	SelectedTests []string `json:"selected_tests"`
}
type TemplateGap struct {
	Code    string `json:"code"`
	Target  string `json:"target"`
	Message string `json:"message"`
}

const MaxTemplateBytes = 1 << 20
const MaxTemplateOutputBytes = 16 << 20

func parseBankTemplate(body string) (*template.Template, error) {
	if strings.TrimSpace(body) == "" || len(body) > MaxTemplateBytes {
		return nil, fmt.Errorf("bank template requires nonempty text of at most %d bytes", MaxTemplateBytes)
	}
	return template.New("bank").Option("missingkey=error").Funcs(template.FuncMap{
		"join":    strings.Join,
		"lines":   func(value string) []string { return strings.Split(value, "\n") },
		"json":    func(value any) (string, error) { b, err := json.Marshal(value); return string(b), err },
		"psquote": func(value string) string { return "'" + strings.ReplaceAll(value, "'", "''") + "'" },
		"shquote": func(value string) string { return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'" },
	}).Parse(body)
}

type boundedTemplateWriter struct{ bytes.Buffer }

func (w *boundedTemplateWriter) Write(p []byte) (int, error) {
	if len(p) > MaxTemplateOutputBytes-w.Len() {
		return 0, fmt.Errorf("bank template output exceeds %d bytes", MaxTemplateOutputBytes)
	}
	return w.Buffer.Write(p)
}
func (w *boundedTemplateWriter) WriteString(s string) (int, error) { return w.Write([]byte(s)) }
func RenderBankTemplate(body string, data TemplateData) (string, error) {
	parsed, err := parseBankTemplate(body)
	if err != nil {
		return "", err
	}
	var out boundedTemplateWriter
	if err = parsed.Execute(io.Writer(&out), data); err != nil {
		return "", err
	}
	return out.String(), nil
}
func ValidateBankTemplate(bank TestBank) error {
	if bank.Template == "" {
		return nil
	}
	data := TemplateData{Bank: TemplateBank{bank.ID, bank.Title, bank.Platform, bank.Runtime}, Complete: true, Tests: []TemplateTest{}, Selectors: []string{}, Cases: []TemplateCase{}, Blocks: []TemplateBlock{}, Gaps: []TemplateGap{}}
	for _, test := range bank.Tests {
		data.Tests = append(data.Tests, TemplateTest{AutomatedTest: test, Current: true, Issues: []string{}})
		if test.Selector != "" {
			data.Selectors = append(data.Selectors, test.Selector)
		}
		for _, mapping := range test.Cases {
			data.Cases = append(data.Cases, TemplateCase{TestCase: mapping.TestCase})
		}
	}
	for _, b := range bank.Blocks {
		data.Blocks = append(data.Blocks, TemplateBlock{ExecutionBlock: b, Current: true, Issues: []string{}, SelectedTests: []string{}})
	}
	// Exercise current and populated partial data. This catches common
	// binding mistakes hidden inside range/if branches; runtime errors still fail
	// exec atomically because arbitrary template conditions cannot be exhausted.
	samples := []TemplateData{data}
	partial := data
	partial.Complete = false
	partial.Gaps = []TemplateGap{{Code: "validation_sample", Target: "sample", Message: "sample"}}
	partial.Tests = []TemplateTest{{AutomatedTest: AutomatedTest{ID: "sample", Selector: "sample", Cases: []ExecutionMapping{{TestCase: "sample"}}}, Issues: []string{"sample"}}}
	partial.Cases = []TemplateCase{{TestCase: "sample", Stories: []string{"sample"}, Criteria: []string{"sample"}, Reasons: []string{"sample"}}}
	partial.Blocks = []TemplateBlock{{ExecutionBlock: ExecutionBlock{ID: "sample", Kind: "invocation", Prose: "sample", Shell: "sample", Cwd: ".", Needs: []string{"sample"}}, Issues: []string{"sample"}, SelectedTests: []string{"sample"}}}
	samples = append(samples, partial)
	for _, sample := range samples {
		if _, err := RenderBankTemplate(bank.Template, sample); err != nil {
			return fmt.Errorf("bank template: %w", err)
		}
	}

	return nil
}

// TemplateIssues assesses only explicitly declared output-template dependencies.
// Unrelated test source does not silently stale or refresh this authored recipe.
func TemplateIssues(bank TestBank, resolve func(coderef.Reference) bool) []string {
	issues := []string{}
	if bank.Template == "" {
		return []string{"missing authored bank output template"}
	}
	for _, ref := range bank.TemplateCode {
		if resolve == nil || !resolve(ref) {
			issues = append(issues, "stale template dependency: "+ref.Location().String())
		}
	}
	return issues
}
