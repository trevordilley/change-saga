package gitdiff

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/gitexec"
)

// Atom is the smallest independently coverable unit of a comparison. Kind
// discriminates the shape: a "line" atom always carries path, side, line, and
// content; an "event" atom always carries event. Content is emitted even when
// the changed line is empty, so a consumer can read it unconditionally instead
// of having to distinguish a blank line from an absent field.
//
// Ref is the atom's code location: an added line at the head commit, a
// deleted line at the merge-base, and a file event as the whole file on the
// side where it exists. Coverage asks whether some reference contains it.
type Atom struct {
	Key     string `json:"key"`
	Ref     string `json:"ref"`
	Kind    string `json:"kind"`
	Path    string `json:"path,omitempty"`
	Side    string `json:"side,omitempty"`
	Line    int    `json:"line,omitempty"`
	Content string `json:"content"`
	Event   string `json:"event,omitempty"`
	OldPath string `json:"old_path,omitempty"`
	NewPath string `json:"new_path,omitempty"`
}

// ChangeSet is a comparison of two commits' product code. BaseOID is the
// merge-base of the declared base and head, and HeadOID the head commit; the
// comparison is BaseOID..HeadOID excluding every .saga directory.
type ChangeSet struct {
	// Mode is observe or compare; see Range. An observed ChangeSet has no
	// atoms and its BaseOID is its HeadOID.
	Mode        string `json:"mode,omitempty"`
	Repository  string `json:"repository"`
	Base        string `json:"base"`
	Head        string `json:"head"`
	BaseOID     string `json:"base_oid"`
	HeadOID     string `json:"head_oid"`
	Atoms       []Atom `json:"atoms"`
	SagaChanges []Atom `json:"saga_changes"`
	// DisplayLines contains bounded unchanged context alongside changed atoms.
	// It is renderer-only: coverage and persisted diff identity continue to use
	// Atoms exclusively.
	DisplayLines []DisplayLine `json:"-"`
}

type DisplayLine struct {
	Kind    string
	Path    string
	OldLine int
	NewLine int
	Content string
	AtomKey string
	Event   string
	OldPath string
	NewPath string
}

type ReadOptions struct {
	// ExactBounds preserves already resolved base..head endpoints. Selected
	// preparation and frozen review ranges must not compute another merge-base.
	ExactBounds             bool
	AllowRepositoryMismatch bool
}

// Catalog is the bounded source-comparison identity and changed-file list used
// by review navigation. It deliberately contains no patch bodies or per-line
// atoms: opening Code can therefore enumerate files without constructing the
// complete comparison first.
type Catalog struct {
	Mode       string        `json:"mode,omitempty"`
	Repository string        `json:"repository"`
	Base       string        `json:"base"`
	Head       string        `json:"head"`
	BaseOID    string        `json:"base_oid"`
	HeadOID    string        `json:"head_oid"`
	Files      []FileSummary `json:"files"`
}

// FileSummary is the metadata Git can report without emitting a patch body.
// OldPath and NewPath preserve rename/copy identity; Path is the current path
// reviewers select (the new path when one exists).
type FileSummary struct {
	Path    string `json:"path"`
	OldPath string `json:"old_path,omitempty"`
	NewPath string `json:"new_path,omitempty"`
	Added   int    `json:"added"`
	Deleted int    `json:"deleted"`
	Binary  bool   `json:"binary,omitempty"`
}

type preparedComparison struct {
	repo, repository, base, head string
	baseOID, headOID, comparison string
}

func Read(ctx context.Context, fromDir, repositoryURI, base, head string) (ChangeSet, error) {
	return ReadWithOptions(ctx, fromDir, repositoryURI, base, head, ReadOptions{})
}

func ReadWithOptions(ctx context.Context, fromDir, repositoryURI, base, head string, options ReadOptions) (ChangeSet, error) {
	prepared, err := prepareComparison(ctx, fromDir, repositoryURI, base, head, options)
	if err != nil {
		return ChangeSet{}, err
	}
	// Twenty lines gives the renderer useful expandable context while keeping
	// large comparisons bounded. These lines are not coverage atoms.
	output, err := diffCommits(ctx, prepared.repo, []string{"-p", "--unified=20"}, prepared.baseOID, prepared.headOID)
	if err != nil {
		var exitErr *exec.ExitError
		if ok := errorAs(err, &exitErr); ok {
			return ChangeSet{}, fmt.Errorf("git diff: %s", strings.TrimSpace(string(exitErr.Stderr)))
		}
		return ChangeSet{}, fmt.Errorf("git diff: %w", err)
	}
	return changeSetFromPatch(output, prepared)
}

// ReadPaths is Read limited to the named paths. It resolves the same
// comparison identity and parses the same atoms; Git is simply asked for the
// patch of those paths rather than of every changed file. A reader that knows
// which files it could possibly care about — code references name their file —
// pays for those files alone.
func ReadPaths(ctx context.Context, fromDir, repositoryURI, base, head string, options ReadOptions, paths ...string) (ChangeSet, error) {
	if len(paths) == 0 {
		return ChangeSet{}, nil
	}
	prepared, err := prepareComparison(ctx, fromDir, repositoryURI, base, head, options)
	if err != nil {
		return ChangeSet{}, err
	}
	args := canonicalDiffArgs(prepared.repo, "--unified=20", prepared.comparison, "--")
	for _, path := range paths {
		args = append(args, ":(literal)"+path)
	}
	output, err := gitexec.CommandContext(ctx, args...).Output()
	if err != nil {
		var exitErr *exec.ExitError
		if ok := errorAs(err, &exitErr); ok {
			return ChangeSet{}, fmt.Errorf("git diff: %s", strings.TrimSpace(string(exitErr.Stderr)))
		}
		return ChangeSet{}, fmt.Errorf("git diff: %w", err)
	}
	return changeSetFromPatch(output, prepared)
}

// ReadCatalog resolves the exact same comparison identity as Read while asking
// Git only for NUL-delimited per-file statistics. Its memory use is therefore
// proportional to changed files rather than changed lines.
func ReadCatalog(ctx context.Context, fromDir, repositoryURI, base, head string) (Catalog, error) {
	return ReadCatalogWithOptions(ctx, fromDir, repositoryURI, base, head, ReadOptions{})
}

func ReadCatalogWithOptions(ctx context.Context, fromDir, repositoryURI, base, head string, options ReadOptions) (Catalog, error) {
	prepared, err := prepareComparison(ctx, fromDir, repositoryURI, base, head, options)
	if err != nil {
		return Catalog{}, err
	}
	output, err := diffCommits(ctx, prepared.repo, []string{"--numstat", "-z"}, prepared.baseOID, prepared.headOID)
	if err != nil {
		return Catalog{}, fmt.Errorf("read changed-file catalog: %w", err)
	}
	files, err := parseNumstat(output)
	if err != nil {
		return Catalog{}, err
	}
	product := make([]FileSummary, 0, len(files))
	for _, file := range files {
		hasSaga, hasProduct := classifyCatalogPaths(file)
		if hasSaga && !hasProduct {
			continue
		}
		if hasProduct {
			product = append(product, file)
		}
	}
	sort.Slice(product, func(i, j int) bool { return product[i].Path < product[j].Path })
	return Catalog{
		Repository: prepared.repository, Base: prepared.base, Head: prepared.head,
		BaseOID: prepared.baseOID, HeadOID: prepared.headOID, Files: product,
	}, nil
}

// ReadFile emits and parses only one catalog entry. The catalog supplies the
// already-hashed comparison identity, while both rename paths are passed to
// Git so the focused patch preserves the whole-comparison file identity.
func ReadFile(ctx context.Context, fromDir string, catalog Catalog, file FileSummary) (ChangeSet, error) {
	known := false
	for _, candidate := range catalog.Files {
		if candidate == file {
			known = true
			break
		}
	}
	if !known {
		return ChangeSet{}, fmt.Errorf("read file diff: file is not part of the source catalog")
	}
	repo, err := gitexec.TopLevel(ctx, fromDir)
	if err != nil {
		return ChangeSet{}, fmt.Errorf("locate Git repository: %w", err)
	}
	if err := VerifyRepository(ctx, repo, catalog.Repository); err != nil {
		return ChangeSet{}, err
	}
	comparison := catalog.BaseOID + ".." + catalog.HeadOID
	paths := make([]string, 0, 2)
	for _, candidate := range []string{file.OldPath, file.NewPath, file.Path} {
		if candidate != "" && !containsString(paths, candidate) {
			paths = append(paths, candidate)
		}
	}
	args := canonicalDiffArgs(repo, "--unified=20", comparison, "--")
	for _, filePath := range paths {
		args = append(args, ":(literal)"+filePath)
	}
	output, err := gitexec.CommandContext(ctx, args...).Output()
	if err != nil {
		return ChangeSet{}, fmt.Errorf("read file diff: %w", err)
	}
	return changeSetFromPatch(output, preparedComparison{
		repository: catalog.Repository, base: catalog.Base, head: catalog.Head,
		baseOID: catalog.BaseOID, headOID: catalog.HeadOID,
	})
}

func containsString(values []string, candidate string) bool {
	for _, value := range values {
		if value == candidate {
			return true
		}
	}
	return false
}

func changeSetFromPatch(output []byte, prepared preparedComparison) (ChangeSet, error) {
	atoms, displayLines, err := parse(output)
	if err != nil {
		return ChangeSet{}, err
	}
	result := ChangeSet{
		Repository: prepared.repository, Base: prepared.base, Head: prepared.head,
		BaseOID: prepared.baseOID, HeadOID: prepared.headOID, DisplayLines: displayLines,
	}
	for _, atom := range atoms {
		atom.Ref = result.Location(atom).String()
		hasSagaPath, hasProductPath := classifyAtomPaths(atom)
		if hasSagaPath {
			result.SagaChanges = append(result.SagaChanges, atom)
		}
		if hasProductPath {
			result.Atoms = append(result.Atoms, atom)
		}
	}
	return result, nil
}

func prepareComparison(ctx context.Context, fromDir, repositoryURI, base, head string, options ReadOptions) (preparedComparison, error) {
	repo, err := gitexec.TopLevel(ctx, fromDir)
	if err != nil {
		return preparedComparison{}, fmt.Errorf("locate Git repository: %w", err)
	}
	repositoryURI, err = coderef.CanonicalRepository(repositoryURI)
	if err != nil {
		return preparedComparison{}, fmt.Errorf("canonicalize declared repository: %w", err)
	}
	if !options.AllowRepositoryMismatch {
		if err := VerifyRepository(ctx, repo, repositoryURI); err != nil {
			return preparedComparison{}, err
		}
	}
	baseCommit, err := resolveRevision(ctx, repo, base)
	if err != nil {
		return preparedComparison{}, err
	}
	if head == "WORKTREE" {
		return preparedComparison{}, fmt.Errorf("head WORKTREE is not supported: code references pin commits, so commit the work and compare HEAD")
	}
	headCommit, err := resolveRevision(ctx, repo, head)
	if err != nil {
		return preparedComparison{}, err
	}
	mergeBase := baseCommit
	if !options.ExactBounds {
		mergeBase, err = resolveMergeBase(ctx, repo, baseCommit, headCommit)
		if err != nil {
			return preparedComparison{}, err
		}
	}
	return preparedComparison{
		repo: repo, repository: repositoryURI, base: base, head: head,
		baseOID: mergeBase, headOID: headCommit, comparison: mergeBase + ".." + headCommit,
	}, nil
}

// Location is the code location an atom occupies in the comparison: added
// lines and surviving files at the head commit, deleted lines and deleted
// files at the merge-base.
func (changes ChangeSet) Location(atom Atom) coderef.Location {
	if atom.Kind == "line" {
		commit := changes.HeadOID
		if atom.Side == "old" {
			commit = changes.BaseOID
		}
		return coderef.Location{Commit: commit, Path: atom.Path, Start: atom.Line, End: atom.Line}
	}
	if atom.Event == "delete" {
		return coderef.Location{Commit: changes.BaseOID, Path: atom.Path}
	}
	return coderef.Location{Commit: changes.HeadOID, Path: preferredPath(atom.NewPath, atom.Path)}
}

func parseNumstat(output []byte) ([]FileSummary, error) {
	fields := bytes.Split(output, []byte{0})
	files := make([]FileSummary, 0, len(fields))
	for index := 0; index < len(fields); {
		if len(fields[index]) == 0 {
			index++
			continue
		}
		columns := strings.SplitN(string(fields[index]), "\t", 3)
		index++
		if len(columns) != 3 {
			return nil, fmt.Errorf("parse changed-file catalog: malformed numstat record")
		}
		file := FileSummary{}
		var err error
		file.Added, file.Binary, err = parseNumstatCount(columns[0])
		if err != nil {
			return nil, err
		}
		var deletedBinary bool
		file.Deleted, deletedBinary, err = parseNumstatCount(columns[1])
		if err != nil {
			return nil, err
		}
		file.Binary = file.Binary || deletedBinary
		if columns[2] == "" {
			if index+1 >= len(fields) {
				return nil, fmt.Errorf("parse changed-file catalog: truncated rename record")
			}
			file.OldPath, file.NewPath = string(fields[index]), string(fields[index+1])
			file.Path = file.NewPath
			index += 2
		} else {
			file.Path = columns[2]
		}
		if file.Path == "" {
			return nil, fmt.Errorf("parse changed-file catalog: empty path")
		}
		files = append(files, file)
	}
	return files, nil
}

func parseNumstatCount(value string) (int, bool, error) {
	if value == "-" {
		return 0, true, nil
	}
	count, err := strconv.Atoi(value)
	if err != nil || count < 0 {
		return 0, false, fmt.Errorf("parse changed-file catalog: invalid count %q", value)
	}
	return count, false, nil
}

func classifyCatalogPaths(file FileSummary) (hasSaga, hasProduct bool) {
	for _, value := range []string{file.Path, file.OldPath, file.NewPath} {
		if value == "" {
			continue
		}
		if IsSagaPath(value) {
			hasSaga = true
		} else {
			hasProduct = true
		}
	}
	return hasSaga, hasProduct
}

var canonicalDiffConfig = []string{
	"-c", "core.quotePath=true",
	"-c", "diff.noprefix=false",
	"-c", "diff.srcPrefix=a/",
	"-c", "diff.dstPrefix=b/",
	"-c", "diff.submodule=short",
	"-c", "diff.algorithm=myers",
	"-c", "diff.indentHeuristic=false",
	"-c", "diff.renames=true",
	"-c", "diff.renameLimit=32767",
}

// canonicalDiffFlags fix everything a user's configuration could change.
// -O/dev/null disables diff.orderFile, which git diff honors and diff-tree
// ignores, so both print files in the same order.
var canonicalDiffFlags = []string{
	"-O/dev/null",
	"--no-color", "--no-ext-diff", "--no-textconv", "--submodule=short", "--ignore-submodules=none",
	"--src-prefix=a/", "--dst-prefix=b/", "--diff-algorithm=myers", "--no-indent-heuristic", "--inter-hunk-context=0", "--find-renames=50%",
}

func canonicalDiffArgs(repo string, specific ...string) []string {
	args := append(append([]string{}, canonicalDiffConfig...), "-C", repo, "diff")
	args = append(args, canonicalDiffFlags...)
	return append(args, specific...)
}

// diffCommits prints the canonical diff of two commits in format. Within a
// gitexec session every pair diffed with the same format and pathspec shares
// one diff-tree process, whose output is byte-for-byte what git diff prints;
// otherwise, or if that process cannot answer, it runs git diff itself.
func diffCommits(ctx context.Context, repo string, format []string, from, to string, pathspec ...string) ([]byte, error) {
	if !gitexec.NamesObjects(from, to) {
		return diffCommitsOnce(ctx, repo, format, from, to, pathspec...)
	}
	// Two commits fix both trees. Git also reads attributes from the checkout
	// (binary and -diff change the patch), so the answer is remembered for the
	// checkout's attribute files as they are now.
	key := append([]string{"diff", from, to, AttributesIdentity(repo)}, format...)
	return gitexec.StableDiff(ctx, repo, []string{from, to}, append(append(key, "--"), pathspec...), func() ([]byte, error) {
		return diffCommitsOnce(ctx, repo, format, from, to, pathspec...)
	})
}

// AttributesIdentity describes the checkout's top-level attribute files.
// Nested .gitattributes files are not consulted: a long-running process may
// show a diff cached before an uncommitted edit to one of them. Anything
// remembered from a diff of two commits read in repo, the checkout's top
// level, belongs under it too.
func AttributesIdentity(repo string) string {
	var identity strings.Builder
	for _, path := range []string{filepath.Join(repo, ".gitattributes"), infoAttributesPath(repo)} {
		if info, err := os.Stat(path); err == nil {
			fmt.Fprintf(&identity, "%d@%d;", info.Size(), info.ModTime().UnixNano())
		} else {
			identity.WriteString("-;")
		}
	}
	return identity.String()
}

// infoAttributesPath is the info/attributes file Git reads for the checkout
// whose top level is repo. In a linked worktree .git is a file naming the
// worktree's own Git directory, and info/ is shared from the repository's
// common directory, which that directory's commondir file names.
func infoAttributesPath(repo string) string {
	dotGit := filepath.Join(repo, ".git")
	gitDir := dotGit
	if info, err := os.Stat(dotGit); err == nil && !info.IsDir() {
		data, err := os.ReadFile(dotGit)
		if err != nil {
			return filepath.Join(dotGit, "info", "attributes")
		}
		line, _, _ := strings.Cut(string(data), "\n")
		named, ok := strings.CutPrefix(strings.TrimSpace(line), "gitdir:")
		if !ok {
			return filepath.Join(dotGit, "info", "attributes")
		}
		gitDir = strings.TrimSpace(named)
		if !filepath.IsAbs(gitDir) {
			gitDir = filepath.Join(repo, gitDir)
		}
	}
	if data, err := os.ReadFile(filepath.Join(gitDir, "commondir")); err == nil {
		common := strings.TrimSpace(string(data))
		if !filepath.IsAbs(common) {
			common = filepath.Join(gitDir, common)
		}
		gitDir = common
	}
	return filepath.Join(gitDir, "info", "attributes")
}

func diffCommitsOnce(ctx context.Context, repo string, format []string, from, to string, pathspec ...string) ([]byte, error) {
	treeArgs := append(append([]string{}, canonicalDiffConfig...), "diff-tree", "--stdin", "--no-commit-id", "-r")
	treeArgs = append(append(append(treeArgs, canonicalDiffFlags...), format...), "--")
	if output, ok := gitexec.DiffTree(ctx, repo, append(treeArgs, pathspec...), from, to); ok {
		return output, nil
	}
	args := canonicalDiffArgs(repo, append(append(append([]string{}, format...), from, to, "--"), pathspec...)...)
	return gitexec.CommandContext(ctx, args...).Output()
}

func classifyAtomPaths(atom Atom) (hasSaga, hasProduct bool) {
	for _, value := range []string{atom.Path, atom.OldPath, atom.NewPath} {
		if value == "" {
			continue
		}
		if IsSagaPath(value) {
			hasSaga = true
		} else {
			hasProduct = true
		}
	}
	return hasSaga, hasProduct
}

func resolveMergeBase(ctx context.Context, repo, base, head string) (string, error) {
	query := func() ([]byte, error) { return gitexec.CombinedOutput(ctx, "-C", repo, "merge-base", "--", base, head) }
	var output []byte
	var err error
	if gitexec.NamesObjects(base, head) {
		// Commit IDs fix their ancestry, so their merge-base never changes.
		output, err = gitexec.Stable(ctx, repo, []string{base, head}, []string{"merge-base", base, head}, query)
	} else {
		output, err = query()
	}
	if err != nil {
		return "", fmt.Errorf("resolve merge base for %s and %s: %s", base, head, strings.TrimSpace(string(output)))
	}
	mergeBase := strings.TrimSpace(string(output))
	if mergeBase == "" {
		return "", fmt.Errorf("resolve merge base for %s and %s: no common ancestor", base, head)
	}
	return mergeBase, nil
}

// VerifyRepository confirms the checkout identity when its file path or origin
// provides enough information to do so.
func VerifyRepository(ctx context.Context, repo, declared string) error {
	// A selected read tree borrows original settings and repository identity;
	// its temporary files/index are only the native comparison I/O root.
	identityRepo := gitexec.SettingsRepository(ctx, repo)
	if gitexec.IsCommittedReadTree(ctx, repo) {
		identityRepo = gitexec.CacheRepository(ctx, repo)
	}
	repo = gitexec.SettingsRepository(ctx, repo)
	declaredURL, _ := url.Parse(declared)
	if declaredURL.Scheme == "file" {
		declaredLocal, err := coderef.RepositoryFilePath(declared)
		if err != nil {
			return fmt.Errorf("resolve declared file repository: %w", err)
		}
		declaredPath, err := filepath.EvalSymlinks(declaredLocal)
		if err != nil {
			return fmt.Errorf("verify declared file repository: %w", err)
		}
		actualPath, err := filepath.EvalSymlinks(identityRepo)
		if err != nil {
			return fmt.Errorf("verify source checkout: %w", err)
		}
		if !samePath(declaredPath, actualPath) {
			return fmt.Errorf("source checkout %q does not match declared repository %q (use the explicit repository-mismatch override only when this checkout is known to be equivalent)", repo, declared)
		}
		return nil
	}
	remoteOutput, err := gitexec.ConfigOutput(ctx, repo, "remote", "get-url", "origin")
	if err != nil || strings.TrimSpace(string(remoteOutput)) == "" {
		return fmt.Errorf("source checkout has no origin and cannot be verified against declared repository %q (use the explicit repository-mismatch override only when this checkout is known to be equivalent)", declared)
	}
	actual, err := normalizeRemote(strings.TrimSpace(string(remoteOutput)), identityRepo)
	if err != nil {
		return fmt.Errorf("canonicalize source checkout origin: %w", err)
	}
	if !sameRepository(declared, actual) {
		return fmt.Errorf("source checkout origin %q does not match declared repository %q (use the explicit repository-mismatch override only when this checkout is known to be equivalent)", actual, declared)
	}
	return nil
}

func normalizeRemote(value, repo string) (string, error) {
	if at := strings.LastIndex(value, "@"); at >= 0 && !strings.Contains(value[:at], "://") {
		if colon := strings.Index(value[at:], ":"); colon > 0 {
			colon += at
			value = "ssh://" + value[at+1:colon] + "/" + value[colon+1:]
		}
	}
	if parsed, err := url.Parse(value); err == nil && parsed.IsAbs() {
		return coderef.CanonicalRepository(value)
	}
	if !filepath.IsAbs(value) {
		value = filepath.Join(repo, value)
	}
	abs, err := filepath.Abs(value)
	if err != nil {
		return "", err
	}
	return coderef.FileRepository(abs)
}

func sameRepository(left, right string) bool {
	leftURL, leftErr := url.Parse(left)
	rightURL, rightErr := url.Parse(right)
	if leftErr != nil || rightErr != nil {
		return false
	}
	if leftURL.Scheme == "file" || rightURL.Scheme == "file" || leftURL.Opaque != "" || rightURL.Opaque != "" {
		return left == right
	}
	leftPath := strings.TrimSuffix(strings.TrimSuffix(leftURL.Path, "/"), ".git")
	rightPath := strings.TrimSuffix(strings.TrimSuffix(rightURL.Path, "/"), ".git")
	return strings.EqualFold(leftURL.Hostname(), rightURL.Hostname()) && leftURL.Port() == rightURL.Port() && leftPath == rightPath
}

func samePath(left, right string) bool {
	if os.PathSeparator == '\\' {
		return strings.EqualFold(filepath.Clean(left), filepath.Clean(right))
	}
	return filepath.Clean(left) == filepath.Clean(right)
}

func resolveRevision(ctx context.Context, repo, revision string) (string, error) {
	if strings.TrimSpace(revision) == "" {
		return "", fmt.Errorf("Git revision cannot be empty")
	}
	if commit, ok := gitexec.ResolveCommit(ctx, repo, revision); ok {
		return commit, nil
	}
	output, err := gitexec.CombinedOutput(ctx, "-C", repo, "rev-parse", "--verify", "--end-of-options", revision+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("resolve Git revision %q: %s", revision, strings.TrimSpace(string(output)))
	}
	return strings.TrimSpace(string(output)), nil
}

// errorAs exists to keep the exec-specific error handling easy to test without
// exporting implementation details.
func errorAs(err error, target any) bool {
	switch value := target.(type) {
	case **exec.ExitError:
		exitErr, ok := err.(*exec.ExitError)
		if ok {
			*value = exitErr
		}
		return ok
	default:
		return false
	}
}

var hunkPattern = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)

func Parse(patch []byte) ([]Atom, error) {
	atoms, _, err := parse(patch)
	return atoms, err
}

func parse(patch []byte) ([]Atom, []DisplayLine, error) {
	scanner := bufio.NewScanner(bytes.NewReader(patch))
	// Binary patch lines can be long.
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	var atoms []Atom
	var displayLines []DisplayLine
	seen := map[string]bool{}
	var oldPath, newPath, renameFrom string
	var oldMode string
	var oldLine, newLine int
	inHunk := false
	fileHadAtom := false

	add := func(atom Atom) Atom {
		fileHadAtom = true
		atom.Key = Key(atom)
		if !seen[atom.Key] {
			seen[atom.Key] = true
			atoms = append(atoms, atom)
		}
		return atom
	}
	addEvent := func(event, path, oldPath, newPath string) {
		atom := add(Atom{Kind: "event", Event: event, Path: path, OldPath: oldPath, NewPath: newPath})
		displayLines = append(displayLines, DisplayLine{Kind: "event", Path: path, AtomKey: atom.Key, Event: event, OldPath: oldPath, NewPath: newPath})
	}
	flush := func() {
		if !fileHadAtom {
			path := preferredPath(newPath, oldPath)
			if path != "" {
				addEvent("modify", path, "", "")
			}
		}
	}

	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "diff --git "):
			flush()
			oldPath, newPath = parseDiffHeader(strings.TrimPrefix(line, "diff --git "))
			renameFrom = ""
			oldMode = ""
			fileHadAtom = false
			inHunk = false
		case strings.HasPrefix(line, "new file mode "):
			addEvent("add", preferredPath(newPath, oldPath), "", "")
			inHunk = false
		case strings.HasPrefix(line, "deleted file mode "):
			addEvent("delete", preferredPath(oldPath, newPath), "", "")
			inHunk = false
		case inHunk && strings.HasPrefix(line, "-"):
			atom := add(Atom{Kind: "line", Path: oldPath, Side: "old", Line: oldLine, Content: strings.TrimPrefix(line, "-")})
			displayLines = append(displayLines, DisplayLine{Kind: "old", Path: oldPath, OldLine: oldLine, Content: atom.Content, AtomKey: atom.Key})
			oldLine++
		case inHunk && strings.HasPrefix(line, "+"):
			atom := add(Atom{Kind: "line", Path: newPath, Side: "new", Line: newLine, Content: strings.TrimPrefix(line, "+")})
			displayLines = append(displayLines, DisplayLine{Kind: "new", Path: newPath, NewLine: newLine, Content: atom.Content, AtomKey: atom.Key})
			newLine++
		case inHunk && strings.HasPrefix(line, " "):
			displayLines = append(displayLines, DisplayLine{Kind: "context", Path: preferredPath(newPath, oldPath), OldLine: oldLine, NewLine: newLine, Content: strings.TrimPrefix(line, " ")})
			oldLine++
			newLine++
		case inHunk && strings.HasPrefix(line, "\\ No newline"):
			// This marker does not represent a changed source line.
		case strings.HasPrefix(line, "--- "):
			oldPath = parseHeaderPath(strings.TrimPrefix(line, "--- "), "a/")
			inHunk = false
		case strings.HasPrefix(line, "+++ "):
			newPath = parseHeaderPath(strings.TrimPrefix(line, "+++ "), "b/")
			inHunk = false
		case strings.HasPrefix(line, "rename from "):
			renameFrom = unquoteGitPath(strings.TrimPrefix(line, "rename from "))
			oldPath = renameFrom
			inHunk = false
		case strings.HasPrefix(line, "rename to "):
			to := unquoteGitPath(strings.TrimPrefix(line, "rename to "))
			newPath = to
			addEvent("rename", to, renameFrom, to)
			inHunk = false
		case strings.HasPrefix(line, "old mode "):
			oldMode = strings.TrimSpace(strings.TrimPrefix(line, "old mode "))
			inHunk = false
		case strings.HasPrefix(line, "new mode "):
			newMode := strings.TrimSpace(strings.TrimPrefix(line, "new mode "))
			event := "mode"
			if modeType(oldMode) != modeType(newMode) {
				event = "type-change"
			}
			addEvent(event, preferredPath(newPath, oldPath), "", "")
			inHunk = false
		case strings.HasPrefix(line, "GIT binary patch") || strings.HasPrefix(line, "Binary files "):
			path := preferredPath(newPath, oldPath)
			addEvent("binary", path, "", "")
			inHunk = false
		case strings.HasPrefix(line, "@@ "):
			match := hunkPattern.FindStringSubmatch(line)
			if match == nil {
				return nil, nil, fmt.Errorf("parse hunk header %q", line)
			}
			oldLine, _ = strconv.Atoi(match[1])
			newLine, _ = strconv.Atoi(match[3])
			inHunk = true
		default:
			inHunk = false
		}
	}
	flush()
	if err := scanner.Err(); err != nil {
		return nil, nil, fmt.Errorf("scan Git diff: %w", err)
	}
	atoms, displayLines = coalesceTypeChanges(atoms, displayLines)
	return atoms, displayLines, nil
}

// Git represents some same-path type transitions (notably regular file to
// symlink or Gitlink) as a deletion followed by an addition. They form one
// lifecycle transition, not two independently coverable file identities.
func coalesceTypeChanges(atoms []Atom, displayLines []DisplayLine) ([]Atom, []DisplayLine) {
	type pair struct{ add, delete int }
	pairs := map[string]pair{}
	for i, atom := range atoms {
		if atom.Kind != "event" || atom.Event != "add" && atom.Event != "delete" {
			continue
		}
		value := pairs[atom.Path]
		if atom.Event == "add" {
			value.add = i + 1
		} else {
			value.delete = i + 1
		}
		pairs[atom.Path] = value
	}
	replacements := map[string]Atom{}
	removed := map[string]bool{}
	for path, pair := range pairs {
		if pair.add == 0 || pair.delete == 0 {
			continue
		}
		replacement := Atom{Kind: "event", Event: "type-change", Path: path}
		replacement.Key = Key(replacement)
		replacements[path] = replacement
		removed[atoms[pair.add-1].Key] = true
		removed[atoms[pair.delete-1].Key] = true
	}
	if len(replacements) == 0 {
		return atoms, displayLines
	}
	result := make([]Atom, 0, len(atoms))
	emitted := map[string]bool{}
	for _, atom := range atoms {
		if replacement, ok := replacements[atom.Path]; ok && removed[atom.Key] {
			if !emitted[atom.Path] {
				result = append(result, replacement)
				emitted[atom.Path] = true
			}
			continue
		}
		result = append(result, atom)
	}
	lines := make([]DisplayLine, 0, len(displayLines))
	emitted = map[string]bool{}
	for _, line := range displayLines {
		if replacement, ok := replacements[line.Path]; ok && removed[line.AtomKey] {
			if !emitted[line.Path] {
				lines = append(lines, DisplayLine{Kind: "event", Path: line.Path, AtomKey: replacement.Key, Event: replacement.Event})
				emitted[line.Path] = true
			}
			continue
		}
		lines = append(lines, line)
	}
	return result, lines
}

func modeType(mode string) string {
	if len(mode) < 3 {
		return mode
	}
	return mode[:3]
}

func Key(atom Atom) string {
	if atom.Kind == "event" {
		return fmt.Sprintf("event:%s:%s:%s:%s", atom.Event, atom.Path, atom.OldPath, atom.NewPath)
	}
	return fmt.Sprintf("line:%s:%s:%d", atom.Path, atom.Side, atom.Line)
}

func IsSagaPath(path string) bool {
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		if strings.HasSuffix(part, ".saga") {
			return true
		}
	}
	return false
}

func parseHeaderPath(value, prefix string) string {
	if value == "/dev/null" {
		return ""
	}
	if tab := strings.IndexByte(value, '\t'); tab >= 0 {
		value = value[:tab]
	}
	value = unquoteGitPath(value)
	return strings.TrimPrefix(value, prefix)
}

func parseDiffHeader(value string) (string, string) {
	if strings.HasPrefix(value, `"`) {
		first, rest, ok := takeQuoted(value)
		if !ok {
			return "", ""
		}
		rest = strings.TrimSpace(rest)
		second, _, ok := takeQuoted(rest)
		if !ok {
			return "", ""
		}
		return strings.TrimPrefix(first, "a/"), strings.TrimPrefix(second, "b/")
	}
	var fallback int = -1
	for offset := 0; ; {
		separator := strings.Index(value[offset:], " b/")
		if separator < 0 {
			break
		}
		separator += offset
		fallback = separator
		oldPath := strings.TrimPrefix(value[:separator], "a/")
		newPath := strings.TrimPrefix(value[separator+1:], "b/")
		if oldPath == newPath {
			return oldPath, newPath
		}
		offset = separator + 1
	}
	if fallback < 0 {
		return "", ""
	}
	return strings.TrimPrefix(value[:fallback], "a/"), strings.TrimPrefix(value[fallback+1:], "b/")
}

func takeQuoted(value string) (string, string, bool) {
	if !strings.HasPrefix(value, `"`) {
		return "", value, false
	}
	escaped := false
	for i := 1; i < len(value); i++ {
		switch {
		case escaped:
			escaped = false
		case value[i] == '\\':
			escaped = true
		case value[i] == '"':
			unquoted, err := strconv.Unquote(value[:i+1])
			if err != nil {
				return "", value, false
			}
			return unquoted, value[i+1:], true
		}
	}
	return "", value, false
}

func unquoteGitPath(value string) string {
	if strings.HasPrefix(value, `"`) {
		if unquoted, err := strconv.Unquote(value); err == nil {
			return unquoted
		}
	}
	return value
}

func preferredPath(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
