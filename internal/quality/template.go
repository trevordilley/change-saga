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
	Bank          TemplateBank
	Against, Head string
	Complete      bool
	Tests         []TemplateTest
	Selectors     []string
	Cases         []TemplateCase
	Blocks        []TemplateBlock
	Gaps          []TemplateGap
}
type TemplateBank struct{ ID, Title, Platform, Runtime string }
type TemplateTest struct {
	AutomatedTest
	Current bool     `json:"current"`
	Issues  []string `json:"issues"`
}
type TemplateCase struct {
	TestCase, Title            string
	Stories, Criteria, Reasons []string
}
type TemplateBlock struct {
	ExecutionBlock
	Current               bool
	Issues, SelectedTests []string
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
	_, err := RenderBankTemplate(bank.Template, data)
	if err != nil {
		return fmt.Errorf("bank template: %w", err)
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
