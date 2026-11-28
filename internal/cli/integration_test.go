package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/gitdiff"

	"github.com/twentyideas/changesaga/internal/saga"
)

func TestAuthoringLoopAgainstGitDiff(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	git(t, repo, "init", "-b", "main")
	git(t, repo, "config", "user.name", "Test Author")
	git(t, repo, "config", "user.email", "test@example.test")
	git(t, repo, "remote", "add", "origin", "https://example.test/acme/app.git")
	writeFile(t, filepath.Join(repo, "README.md"), "base\n")
	git(t, repo, "add", "README.md")
	git(t, repo, "commit", "-m", "base")
	git(t, repo, "checkout", "-b", "feature")
	writeFile(t, filepath.Join(repo, "app.go"), "package app\n\nconst Ready = true\n")
	git(t, repo, "add", "app.go")
	git(t, repo, "commit", "-m", "feature")

	root := filepath.Join(t.TempDir(), "pr-1.saga")
	var output bytes.Buffer
	if err := Init(context.Background(), []string{"--repo", repo, "--repository", "https://example.test/acme/app.git", "--title", "Feature", root}, &output); err != nil {
		t.Fatal(err)
	}
	bootstrap, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatalf("read reviewer bootstrap: %v", err)
	}
	for _, expected := range []string{
		"Review this Change Saga",
		"change-saga open",
		"ask the user",
		"change-saga query overview",
		"change-saga query mappings",
		"change-saga query claims",
		"code diff independently",
		"All-atoms-mapped detects omissions only",
	} {
		if !strings.Contains(string(bootstrap), expected) {
			t.Errorf("reviewer bootstrap omitted %q", expected)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "___overview")); !os.IsNotExist(err) {
		t.Fatalf("init wrote an overview part; each is a gap until authored: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "overview.fragment")); !os.IsNotExist(err) {
		t.Fatalf("init wrote report content at the app root: %v", err)
	}
	writeFile(t, filepath.Join(overviewFragment(root), "content.md"), "# Feature {#feature}\n\nThe change at a glance.\n")
	addTestApp(t, root)
	if err := AddChapter(context.Background(), []string{"--feature", testFeature, "--title", "Backend behavior", root, "backend"}, &output); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(testFeatureDir(root), "backend.chapter", "overview.fragment")); !os.IsNotExist(err) {
		t.Fatalf("a new chapter must not scaffold an empty fragment: %v", err)
	}
	if !strings.Contains(output.String(), "add-fragment --section backend") {
		t.Fatalf("add-chapter did not point at writing the chapter's content:\n%s", output.String())
	}
	assertValid(t, root)
	if err := AddSection(context.Background(), []string{"--feature", testFeature, "--title", "Request flow", root, "backend.chapter/request-flow"}, &output); err != nil {
		t.Fatal(err)
	}
	report, err := buildReport(context.Background(), root, repo, gitdiff.Range{Against: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if report.Summary.Total != 4 || report.Complete {
		t.Fatalf("expected an uncovered add event and three lines: %#v", report.Summary)
	}
	output.Reset()
	if err := Cover(context.Background(), []string{"--against", "main", "--repo", repo, "--target", "___overview/description.fragment", "--path", "app.go", "--side", "new", "--lines", "1-3", root}, &output); err != nil {
		t.Fatal(err)
	}
	if err := Cover(context.Background(), []string{"--against", "main", "--repo", repo, "--target", "___overview/description.fragment", "--path", "app.go", "--file", root}, &output); err != nil {
		t.Fatal(err)
	}
	report, err = buildReport(context.Background(), root, repo, gitdiff.Range{Against: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if !report.Complete || report.Summary.Covered != 4 {
		t.Fatalf("expected complete report: %#v", report)
	}
	if len(report.Targets) != 1 || !strings.Contains(report.Targets[0].Target, ":fragment:") {
		t.Fatalf("coverage should belong to a fragment: %#v", report.Targets)
	}
	if err := AddFragment(context.Background(), []string{"--feature", testFeature, "--section", ".", "--type", "html", "--title", "Interactive flow", root}, &output); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(testFeatureDir(root), "interactive-flow.fragment", "index.html"), `<!doctype html><title>Flow</title><p id="flow">Interactive behavior</p>`)
	packageDir := filepath.Join(t.TempDir(), "demo")
	writeFile(t, filepath.Join(packageDir, "index.html"), `<script src="app.js"></script>`)
	writeFile(t, filepath.Join(packageDir, "app.js"), `document.body.append('interactive')`)
	if err := AddFragment(context.Background(), []string{"--feature", testFeature, "--section", ".", "--type", "html", "--title", "Bundled demo", "--source", packageDir, root}, &output); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(testFeatureDir(root), "bundled-demo.fragment", "app.js")); err != nil {
		t.Fatalf("fragment package dependency was not copied: %v", err)
	}
	document, validation, err := saga.Load(root)
	if err != nil || !validation.Valid {
		t.Fatalf("authored saga should load: validation=%#v err=%v", validation, err)
	}
	if len(document.Section.Children) != 1 || document.Section.Children[0].Kind != "chapter" || len(document.Section.Children[0].Children) != 1 {
		t.Fatalf("chapter hierarchy was not authored: %#v", document.Section.Children)
	}
}

func TestInstallSkillPrintsPortableRoutedAuthoringContract(t *testing.T) {
	t.Parallel()
	var output bytes.Buffer
	if err := InstallSkill(nil, &output); err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(output.String()), " ")
	for _, expected := range []string{
		"project-local agent skill", "Do not create a Change Saga as part of installation", "existing PR templates",
		"Author the thing submitted for human review, not the review verdict",
		"Direct raw-data editing and merging are explicitly allowed.", "CLI writers are conveniences",
		"persisted schema", "Validate, render and inspect",
		"do not refuse, stall", "even when an equivalent CLI command exists", "partial checker coverage do not block",
		"Git owns documentation history", "Ambiguous legacy content stops normalization",
		"Preserve provenance", "Keep evidence exact", "coverage as an omission check, not proof",
		"Do not preload every reference", "stories and provenance", "overview and terms",
		"diagrams and evidence", "integration and recovery", "CI rules", "Format quick reference",
		"reasonable maintainer expectation", "exact evidence", "Do not manufacture novelty",
		"system context", "state machine", "entity-relationship", "Silhouette", "Contact sheet",
		"Requirement citations are immutable provenance records", "Git retains earlier values",
		"Preserve both contributions, stale relations, and explicit work conflicts",
		"definition maturity is `unknown`, `proposed`, or `accepted`",
		"implementation evidence is `unknown`, `absent`, `partial`, or `present`",
		"Evidence availability never proves", "Edit current documentation", "carries the current values of both axes forward",
		"first inspect the code diff independently", "Never turn an AI result into a human decision",
	} {
		if !strings.Contains(text, expected) {
			t.Errorf("install-skill output omitted %q", expected)
		}
	}
	for _, forbidden := range []string{"Read real Saga metadata only through", "Make Saga mutations only through public CLI", "Never glob, grep, or read metadata files", "use only public CLI mutations", "the supported replace/remove commands; do not hand-edit it", "Do not compare prose, SVG, HTML, or raw metadata bytes"} {
		if strings.Contains(text, forbidden) {
			t.Errorf("shipped authoring contract reinstated a CLI-only restriction: %s", forbidden)
		}
	}
	for _, platformPath := range []string{".claude/", ".opencode/", ".codex/"} {
		if strings.Contains(text, platformPath) {
			t.Errorf("install-skill hard-coded agent path %q", platformPath)
		}
	}
	if err := InstallSkill([]string{"unexpected"}, &output); err == nil {
		t.Fatal("install-skill accepted positional arguments")
	}
}

func TestSpecJSONExposesPurposeFitVisualFormsAndAudits(t *testing.T) {
	t.Parallel()
	var output bytes.Buffer
	if err := Spec([]string{"--json"}, &output); err != nil {
		t.Fatal(err)
	}
	var contract map[string]any
	if err := json.Unmarshal(output.Bytes(), &contract); err != nil {
		t.Fatal(err)
	}
	authoring, ok := contract["authoring"].(map[string]any)
	if !ok || authoring["direct_raw_data_edits"] != true || authoring["cli_writers_required"] != false || authoring["ai_may_resolve_merge_conflicts"] != true || authoring["missing_cli_operation_blocks_authoring"] != false || !strings.Contains(fmt.Sprint(authoring["after_edit"]), "render") || !strings.Contains(fmt.Sprint(authoring["schema_discovery"]), "persisted") {
		t.Fatalf("spec must expose schema-aware raw authoring and post-edit verification: %#v", authoring)
	}
	deck, ok := contract["implementation_deck"].(map[string]any)
	if !ok {
		t.Fatalf("spec omitted implementation deck contract: %#v", contract)
	}
	forms, ok := deck["visual_forms"].(map[string]any)
	if !ok || forms["data-flow"] == nil || forms["state-machine"] == nil || forms["entity-relationship"] == nil || forms["failure-path"] == nil {
		t.Fatalf("spec omitted purpose-fit visual forms: %#v", forms)
	}
	audits, ok := deck["composition_audits"].([]any)
	if !ok || len(audits) != 4 || audits[2] != "surprise" {
		t.Fatalf("spec omitted composition audits: %#v", deck["composition_audits"])
	}
	surprise, ok := deck["surprise_contract"].(map[string]any)
	if !ok || !strings.Contains(fmt.Sprint(surprise["preferred_expression"]), "callout Item") || !strings.Contains(fmt.Sprint(surprise["grounding"]), "never manufactured novelty") {
		t.Fatalf("spec omitted reviewer-surprise guidance: %#v", surprise)
	}
}

func TestInitRequiresPortableRepositoryOrExplicitLocalOptIn(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	git(t, repo, "init", "-b", "main")
	git(t, repo, "config", "user.name", "Test Author")
	git(t, repo, "config", "user.email", "test@example.test")
	writeFile(t, filepath.Join(repo, "README.md"), "base\n")
	git(t, repo, "add", ".")
	git(t, repo, "commit", "-m", "base")
	var output bytes.Buffer
	root := filepath.Join(t.TempDir(), "portable.saga")
	if err := Init(context.Background(), []string{"--repo", repo, root}, &output); err == nil || !strings.Contains(err.Error(), "portable --repository") {
		t.Fatalf("Init without origin should require a deliberate identity: %v", err)
	}
	if err := Init(context.Background(), []string{"--repo", repo, "--allow-local-repository", root}, &output); err != nil {
		t.Fatal(err)
	}
	document, _, err := saga.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(document.Manifest.Source.Repository, "file://") {
		t.Fatalf("local opt-in did not record a file URI: %q", document.Manifest.Source.Repository)
	}
}

func TestRepositoryDiscoveryCanonicalizesCredentialsAndChecksMismatch(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	git(t, repo, "init", "-b", "main")
	git(t, repo, "remote", "add", "origin", "https://user:secret@EXAMPLE.TEST/acme/app.git/")
	repository, _, err := discoverRepository(context.Background(), repo, "")
	if err != nil {
		t.Fatal(err)
	}
	if repository != "https://example.test/acme/app.git" || strings.Contains(repository, "user") || strings.Contains(repository, "secret") {
		t.Fatalf("origin was not safely canonicalized: %q", repository)
	}
	if _, _, err := discoverRepository(context.Background(), repo, "https://example.test/other/repo.git"); err == nil {
		t.Fatal("mismatched declared repository was accepted")
	}
	overridden, _, err := discoverRepository(context.Background(), repo, "https://example.test/other/repo.git", false, true)
	if err != nil || overridden != "https://example.test/other/repo.git" {
		t.Fatalf("explicit mismatch override failed: %q %v", overridden, err)
	}
}

func TestNormalizeRepositoryURIStripsSCPUser(t *testing.T) {
	t.Parallel()
	got, err := normalizeRepositoryURI("git@example.test:acme/app.git", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got != "ssh://example.test/acme/app.git" {
		t.Fatalf("normalized repository = %q", got)
	}
}

func TestRepositoryDiscoveryRequiresOptInForLocalOrigin(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	git(t, repo, "init", "-b", "main")
	localOrigin := t.TempDir()
	git(t, repo, "remote", "add", "origin", localOrigin)
	if _, _, err := discoverRepository(context.Background(), repo, ""); err == nil || !strings.Contains(err.Error(), "local file repository") {
		t.Fatalf("local origin was persisted without opt-in: %v", err)
	}
	repository, _, err := discoverRepository(context.Background(), repo, "", true)
	if err != nil || !strings.HasPrefix(repository, "file://") {
		t.Fatalf("local origin opt-in failed: %q %v", repository, err)
	}
}

// A reference is pinned in the repository it is authored from; a location
// whose commit that checkout does not have cannot be digested and is refused
// before anything is written.
func TestCoverRejectsReferenceAbsentFromRepository(t *testing.T) {
	t.Parallel()
	root, repo := coveredSaga(t)
	var output bytes.Buffer
	err := Cover(context.Background(), []string{"--against", "main", "--repo", repo, "--ref", strings.Repeat("a", 40) + ":internal/service/handler.go", root}, &output)
	if err == nil {
		t.Fatal("a reference to a commit absent from the repository was accepted")
	}
	if names := diffRecords(t, filepath.Join(root, saga.CodeDirName)); len(names) != 0 {
		t.Fatalf("a refused reference left records: %v", names)
	}
	head := strings.TrimSpace(git(t, repo, "rev-parse", "HEAD"))
	err = Cover(context.Background(), []string{"--against", "main", "--repo", repo, "--ref", head + ":internal/service/missing.go", root}, &output)
	if err == nil || !strings.Contains(err.Error(), "does not exist at commit") {
		t.Fatalf("a reference to a missing file was accepted: %v", err)
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = gitClockEnv(t)
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
	return string(output)
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
