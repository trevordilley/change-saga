package server

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/coverage"
	"github.com/twentyideas/changesaga/internal/currentrecord"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/gitexec"
	"github.com/twentyideas/changesaga/internal/inventoryview"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/snapshotcache"
)

// reviewSnapshot is the immutable, expensive half of the review application:
// the saga structure, source comparison, coverage result, and reverse indexes.
// Review records are deliberately absent from document. They live in a small
// review generation and are projected onto the structure without rebuilding
// any of these fields.
type reviewSnapshot struct {
	document         *saga.Saga
	validation       saga.Validation
	changes          gitdiff.ChangeSet
	report           coverage.Report
	diffErr          error
	provisional      bool
	coverageVisuals  []requirements.InventoryVisualInputs
	coverageDeferred bool
	coverageOnce     *sync.Once
	coverageFallback bool
	identity         string
	fileOrder        []string
	fileAtoms        map[string][]int
	fileLines        map[string][]int
	atomByKey        map[string]int
	atomPathByURI    map[string]string
	targetAtoms      map[string][]int
	targetOrder      []string
	targetFiles      map[string][]string
	targetFileAtoms  map[string]map[string][]int
	fileOwners       map[string][]string
	fileSummaries    map[string]FileDiffView
	fileCoverage     map[string]ManifestFileView
	locations        map[string]manifestTargetLocation
	mutationIndex    saga.MutationIndex

	// The actual native environment verified around this report's build.
	comparisonIdentity string
}

// snapshotCache owns the expensive structural/source generation. Reviews
// under ___reviews are read directly for each review surface, so recording an
// approval never rebuilds the comparison.
type snapshotCache struct {
	mutex sync.Mutex

	saga    string
	source  string
	current *reviewSnapshot

	building bool
	done     chan struct{}
	buildErr error

	// builds counts structural/source work.
	builds int
}

// snapshot returns a ready request generation. The ordinary in-process test
// and embedding path builds synchronously on a miss. ListenManaged starts the
// same build asynchronously, in which case requests receive nil while the
// explicit building response is served instead of waiting for a full page.
func (a *app) snapshot(ctx context.Context) *reviewSnapshot {
	current := a.captureSnapshot(ctx)
	if current == nil || !current.coverageDeferred {
		return current
	}
	// The cache has one current generation. Native readers settle its deferred
	// inventory check before receiving it; Describe readers capture it without
	// rendering. Replacement leaves in-flight raw captures immutable.
	var settled *reviewSnapshot
	current.coverageOnce.Do(func() {
		var err error
		settled, err = a.settleCoverageSnapshot(ctx, current)
		a.cache.mutex.Lock()
		defer a.cache.mutex.Unlock()
		if a.cache.current == current {
			if settled != nil && settled.provisional {
				a.cache.current = nil
				a.cache.buildErr = fmt.Errorf("coverage resolution is provisional")
			} else {
				a.cache.current, a.cache.buildErr = settled, err
			}
		}
	})
	if settled != nil {
		return settled
	}
	a.cache.mutex.Lock()
	defer a.cache.mutex.Unlock()
	if ready := a.cache.current; ready != nil && !ready.coverageDeferred {
		return ready
	}
	return nil
}

// captureSnapshot is the same native cache/readiness owner as snapshot, before
// inventory SVG consistency is rendered. Only Describe/capture callers use it;
// they must retain the paired checks and reject failed complete preparation.
func (a *app) captureSnapshot(ctx context.Context) *reviewSnapshot {
	a.cache.mutex.Lock()
	if a.cache.building {
		a.cache.mutex.Unlock()
		return nil
	}
	if current := a.cache.current; current != nil {
		sagaPrint, sourcePrint := a.fingerprints(ctx, current.document.Manifest)
		if sagaPrint != "" && sagaPrint == a.cache.saga && sourcePrint != "" && sourcePrint == a.cache.source {
			a.cache.mutex.Unlock()
			return current
		}
	}
	a.cache.current = nil
	a.cache.saga, a.cache.source = "", ""
	a.cache.building, a.cache.buildErr = true, nil
	a.cache.done = make(chan struct{})
	a.cache.mutex.Unlock()

	return a.finishSnapshotBuild(ctx)
}

func (a *app) settleCoverageSnapshot(ctx context.Context, current *reviewSnapshot) (*reviewSnapshot, error) {
	var checkErr error
	for _, visual := range current.coverageVisuals {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := visual.ValidateRendered(); err != nil {
			checkErr = err
			break
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if checkErr == nil {
		ready := *current
		ready.coverageDeferred, ready.coverageOnce = false, nil
		return &ready, nil
	}
	// LoadInventory historically ignored the entire inheritance contribution
	// when the inventory could not be validated. Keep that live report, without
	// turning it into successful immutable prepared output.
	resolver, err := coderesolve.New(ctx, a.sourceDir)
	if err != nil {
		return nil, err
	}
	defer resolver.Close()
	tracked := &settledResolver{resolver: resolver}
	bare := coverage.EvaluateInherited(ctx, current.document, nil, current.validation, current.changes, tracked)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ready := &reviewSnapshot{document: current.document, validation: current.validation,
		changes: current.changes, report: bare, provisional: tracked.provisional.Load(), coverageFallback: true,
		identity: current.identity, mutationIndex: current.mutationIndex}
	// indexComparison normalizes display paths in place. A raw capture may
	// still be reading the original generation concurrently.
	ready.changes.DisplayLines = append([]gitdiff.DisplayLine(nil), current.changes.DisplayLines...)
	ready.indexComparison()
	return ready, nil
}

// startSnapshotBuild makes cold-start work observable without blocking the
// listener. It returns false when a generation is already ready or building.
func (a *app) startSnapshotBuild(ctx context.Context, done func(error)) bool {
	a.cache.mutex.Lock()
	if a.cache.current != nil || a.cache.building {
		a.cache.mutex.Unlock()
		return false
	}
	a.cache.building, a.cache.buildErr = true, nil
	a.cache.done = make(chan struct{})
	a.cache.mutex.Unlock()
	go func() {
		// The request that started the build may finish first.
		ctx, end := gitexec.BeginDetached(ctx)
		defer end()
		result := a.finishSnapshotBuild(ctx)
		a.cache.mutex.Lock()
		err := a.cache.buildErr
		a.cache.mutex.Unlock()
		if result == nil && err == nil {
			err = fmt.Errorf("review cache build did not publish a generation")
		}
		if done != nil {
			done(err)
		}
	}()
	return true
}

// finishSnapshotBuild performs one structural/source build and atomically
// publishes both its immutable snapshot and the review generation observed
// alongside it. Callers must have changed cache.building from false to true.
func (a *app) finishSnapshotBuild(ctx context.Context) *reviewSnapshot {
	manifest, manifestErr := saga.ReadManifest(a.root)
	var before string
	if manifestErr == nil {
		before, manifestErr = a.sourceFingerprint(ctx, manifest)
	}
	built, err := a.loadComparison(ctx)
	var sagaPrint, sourcePrint string
	if err == nil {
		var attributes string
		top, contextErr := gitexec.TopLevel(ctx, a.sourceDir)
		if contextErr == nil {
			attributes, contextErr = gitdiff.ComparisonIdentity(ctx, top, built.changes.BaseOID, built.changes.HeadOID)
		}
		sagaPrint, sourcePrint = a.fingerprints(ctx, built.document.Manifest)
		captured := *built
		built = &captured
		if manifestErr != nil || contextErr != nil || before == "" || sourcePrint == "" || before != sourcePrint {
			// Keep the native report readable for this demand, but do not label
			// data built under an older/unknown environment with the later key.
			built.provisional = true
		} else {
			built.comparisonIdentity = attributes
		}
	}

	a.cache.mutex.Lock()
	defer a.cache.mutex.Unlock()
	a.cache.building = false
	if a.cache.done != nil {
		close(a.cache.done)
		a.cache.done = nil
	}
	a.cache.buildErr = err
	if err != nil {
		return nil
	}
	if !built.provisional {
		a.cache.saga, a.cache.source, a.cache.current = sagaPrint, sourcePrint, built
	} else {
		a.cache.buildErr = fmt.Errorf("coverage resolution is provisional")
	}
	return built
}

func (a *app) loadComparison(ctx context.Context) (*reviewSnapshot, error) {
	if a.comparisonLoader != nil {
		built, err := a.comparisonLoader(ctx)
		if err != nil {
			return nil, err
		}
		if built.mutationIndex.Root == "" {
			built.mutationIndex = saga.MutationIndexFromDocument(built.document)
		}
		return built, nil
	}
	return a.buildSnapshot(ctx)
}

// cachedCoverageTotals reads an already-published generation without starting
// or waiting for a build. The root shell can therefore report ready totals but
// stays bounded and responsive while the comparison index is cold.
func (a *app) cachedCoverageTotals() *coverageTotalsView {
	a.cache.mutex.Lock()
	defer a.cache.mutex.Unlock()
	current := a.cache.current
	if current == nil || current.diffErr != nil || current.coverageDeferred {
		return nil
	}
	return snapshotCoverageTotals(current)
}

// requestSnapshot is the shared cold-cache boundary for comparison endpoints.
// A managed server builds in the background, so these surfaces ask the browser
// to retry instead of blocking a request or misreporting a transient cold cache
// as a broken saga.
func (a *app) requestSnapshot(w http.ResponseWriter, r *http.Request) *reviewSnapshot {
	current := a.snapshot(r.Context())
	if current != nil {
		return current
	}
	if state, _ := a.snapshotState(); state == "building" {
		w.Header().Set("Retry-After", "1")
		http.Error(w, "Building review cache", http.StatusAccepted)
		return nil
	}
	http.Error(w, "The saga could not be loaded.", http.StatusInternalServerError)
	return nil
}

// snapshotState is intentionally tiny because it is used by the HTTP status
// path while the large generation does not exist yet.
func (a *app) snapshotState() (state string, err error) {
	a.cache.mutex.Lock()
	defer a.cache.mutex.Unlock()
	switch {
	case a.cache.building:
		return "building", nil
	case a.cache.current != nil:
		return "ready", nil
	case a.cache.buildErr != nil:
		return "error", a.cache.buildErr
	default:
		return "absent", nil
	}
}

// fingerprints describes only structural saga bytes and the source comparison.
// Review records have their own generation and are intentionally excluded.
func (a *app) fingerprints(ctx context.Context, manifest saga.Manifest) (sagaPrint, sourcePrint string) {
	var group sync.WaitGroup
	group.Add(1)
	go func() {
		defer group.Done()
		sagaPrint, _ = structuralFingerprint(a.root)
	}()
	if print, err := a.sourceFingerprint(ctx, manifest); err == nil {
		sourcePrint = print
	}
	group.Wait()
	return sagaPrint, sourcePrint
}

func (a *app) buildSnapshot(ctx context.Context) (*reviewSnapshot, error) {
	structural, validation, err := saga.Load(a.root)
	if err != nil {
		return nil, err
	}
	if !validation.Valid {
		return nil, fmt.Errorf("saga is structurally invalid; run change-saga validate")
	}
	built := &reviewSnapshot{document: structural, validation: validation, mutationIndex: saga.MutationIndexFromDocument(structural)}
	if a.generations == nil {
		_ = a.populateDerivedSnapshot(ctx, built)
		return built, nil
	}

	treePrint, sourcePrint := a.fingerprints(ctx, structural.Manifest)
	// The derived representation is disposable. Include its format in the
	// content key so a release that changes the on-disk shape builds a fresh
	// generation instead of opening an older generation and failing in place.
	key := snapshotcache.Key{Saga: a.root, Tree: derivedSnapshotFormat + "\x00" + treePrint, Source: sourcePrint}
	populated := false
	dir, _, buildErr := a.generations.Build(key, func(stage string) error {
		if err := a.populateDerivedSnapshot(ctx, built); err != nil {
			return err
		}
		after, err := a.sourceFingerprint(ctx, structural.Manifest)
		if err != nil || sourcePrint == "" || after != sourcePrint {
			built.provisional = true
			return fmt.Errorf("source comparison inputs changed during build")
		}
		if built.provisional || built.coverageFallback {
			return fmt.Errorf("coverage resolution is provisional")
		}
		populated = true
		return writeDerivedSnapshot(filepath.Join(stage, derivedSnapshotName), built)
	})
	if buildErr != nil {
		if built.provisional || built.coverageFallback {
			return built, nil
		}
		built.diffErr = buildErr
		return built, nil
	}
	if !populated {
		if err := readDerivedSnapshot(filepath.Join(dir, derivedSnapshotName), built); err != nil {
			built.diffErr = fmt.Errorf("read cached review index: %w", err)
		}
	}
	if key.Valid() {
		_ = a.generations.Prune(key, 3)
	}
	return built, nil
}

func (a *app) populateDerivedSnapshot(ctx context.Context, built *reviewSnapshot) error {
	a.cache.mutex.Lock()
	a.cache.builds++
	a.cache.mutex.Unlock()
	built.changes, built.diffErr = gitdiff.ReadRange(ctx, a.sourceDir, built.document.Manifest.Source.Repository, a.rng, gitdiff.ReadOptions{})
	if built.diffErr != nil {
		return built.diffErr
	}
	resolver, err := coderesolve.New(ctx, a.sourceDir)
	if err != nil {
		built.diffErr = err
		return err
	}
	defer resolver.Close()
	return a.populateCoverageReport(ctx, built, resolver)
}

func (a *app) populateCoverageReport(ctx context.Context, built *reviewSnapshot, resolver inventoryview.SelectionResolver, sources ...currentrecord.GitSource) error {
	tracked := &coverageSelectionResolver{SelectionResolver: resolver, settled: &settledResolver{resolver: resolver}}
	// Eligible Item selections inherit exactly their selected lines, as the
	// CLI's reports do. An unreadable inventory inherits nothing; it never
	// widens coverage.
	var inherited []coverage.InheritedReference
	if captured, err := requirements.CaptureInventory(a.root, built.document.Manifest.ID, sources...); err == nil {
		built.coverageVisuals = captured.Visuals
		built.coverageDeferred = len(captured.Visuals) > 0
		if built.coverageDeferred {
			built.coverageOnce = &sync.Once{}
		}
		inherited, _ = inventoryview.InheritedReferences(ctx, built.document, &captured.Inventory, built.changes.HeadOID, tracked)
	} else if len(sources) > 0 {
		return fmt.Errorf("required coverage inventory could not be loaded: %w", err)
	} else {
		built.coverageFallback = true
	}
	settled := tracked.settled
	built.report = coverage.EvaluateInherited(ctx, built.document, inherited, built.validation, built.changes, settled)
	built.provisional = built.provisional || settled.provisional.Load()
	digest := sha256.Sum256([]byte(built.changes.Repository + "\x00" + built.changes.BaseOID + "\x00" + built.changes.HeadOID))
	built.identity = hex.EncodeToString(digest[:16])
	built.indexComparison()
	return nil
}

func (s *reviewSnapshot) indexComparison() {
	s.targetAtoms = map[string][]int{}
	for index := range s.changes.Atoms {
		atom := &s.changes.Atoms[index]
		seen := map[string]bool{}
		for _, owner := range s.report.Ownership[atom.Key] {
			if !seen[owner.Target] {
				s.targetAtoms[owner.Target] = append(s.targetAtoms[owner.Target], index)
				seen[owner.Target] = true
			}
		}
	}
	s.fileAtoms = map[string][]int{}
	s.fileLines = map[string][]int{}
	s.atomByKey = make(map[string]int, len(s.changes.Atoms))
	s.atomPathByURI = make(map[string]string, len(s.changes.Atoms))
	renameTo := map[string]string{}
	for index := range s.changes.Atoms {
		atom := &s.changes.Atoms[index]
		if atom.Kind == "event" && atom.Event == "rename" && atom.OldPath != "" && atom.NewPath != "" {
			renameTo[atom.OldPath] = atom.NewPath
		}
	}
	for index := range s.changes.Atoms {
		atom := &s.changes.Atoms[index]
		path := atom.Path
		if path == "" {
			path = atom.NewPath
		}
		if renamed := renameTo[path]; renamed != "" {
			path = renamed
		}
		s.fileAtoms[path] = append(s.fileAtoms[path], index)
		s.atomByKey[atom.Key], s.atomPathByURI[atom.Ref] = index, path
	}
	for index := range s.changes.DisplayLines {
		line := &s.changes.DisplayLines[index]
		path := line.Path
		if renamed := renameTo[path]; renamed != "" {
			path = renamed
		}
		line.Path = path
		s.fileLines[path] = append(s.fileLines[path], index)
	}
	for path := range s.fileAtoms {
		s.fileOrder = append(s.fileOrder, path)
	}
	sort.Strings(s.fileOrder)
	s.fileSummaries = make(map[string]FileDiffView, len(s.fileOrder))
	s.fileCoverage = make(map[string]ManifestFileView, len(s.fileOrder))
	for _, path := range s.fileOrder {
		digest := sha256.Sum256([]byte(path))
		file := FileDiffView{ID: fmt.Sprintf("diff-%x", digest[:8]), Path: path, Ref: fileLocation(s.changes.BaseOID, s.changes.HeadOID, path, s.fileDeleted(path))}
		for _, index := range s.fileAtoms[path] {
			atom := &s.changes.Atoms[index]
			if atom.Side == "new" {
				file.Added++
			} else if atom.Side == "old" {
				file.Deleted++
			}
		}
		s.fileSummaries[path] = file
		coverageFile := ManifestFileView{Path: path, HasDiff: true}
		for _, index := range s.fileAtoms[path] {
			atom := &s.changes.Atoms[index]
			coverageFile.AtomCount++
			if atom.Kind == "event" {
				coverageFile.Events++
			} else if atom.Side == "old" {
				coverageFile.Deleted++
			} else {
				coverageFile.Added++
			}
			if len(s.report.Ownership[atom.Key]) == 0 {
				coverageFile.Uncovered++
			} else {
				coverageFile.Covered++
			}
		}
		s.fileCoverage[path] = coverageFile
	}
	s.locations = indexManifestTargets(s.document)
	s.fileOwners = map[string][]string{}
	for path, indexes := range s.fileAtoms {
		seen := map[string]bool{}
		for _, index := range indexes {
			atom := &s.changes.Atoms[index]
			for _, assignment := range s.report.Ownership[atom.Key] {
				seen[assignment.Target] = true
			}
		}
		for target := range seen {
			s.fileOwners[path] = append(s.fileOwners[path], target)
		}
		sort.SliceStable(s.fileOwners[path], func(i, j int) bool {
			left, leftOK := s.locations[s.fileOwners[path][i]]
			right, rightOK := s.locations[s.fileOwners[path][j]]
			if leftOK && rightOK && left.order != right.order {
				return left.order < right.order
			}
			return s.fileOwners[path][i] < s.fileOwners[path][j]
		})
	}
	for target := range s.targetAtoms {
		s.targetOrder = append(s.targetOrder, target)
	}
	sort.SliceStable(s.targetOrder, func(i, j int) bool {
		left, leftOK := s.locations[s.targetOrder[i]]
		right, rightOK := s.locations[s.targetOrder[j]]
		if leftOK && rightOK && left.order != right.order {
			return left.order < right.order
		}
		return s.targetOrder[i] < s.targetOrder[j]
	})
	s.targetFiles = make(map[string][]string, len(s.targetAtoms))
	s.targetFileAtoms = make(map[string]map[string][]int, len(s.targetAtoms))
	for target, indexes := range s.targetAtoms {
		byPath := map[string][]int{}
		for _, index := range indexes {
			path := effectiveAtomPath(s.changes.Atoms[index])
			byPath[path] = append(byPath[path], index)
		}
		paths := make([]string, 0, len(byPath))
		for path := range byPath {
			paths = append(paths, path)
		}
		sort.Strings(paths)
		s.targetFiles[target] = paths
		s.targetFileAtoms[target] = byPath
	}
}

const (
	// v6 rebuilds generations under verified before/after source context.
	derivedSnapshotFormat = "review-index-v6"
	derivedSnapshotName   = derivedSnapshotFormat + ".json.gz"
)

type persistedDerivedSnapshot struct {
	Version      int                                  `json:"version"`
	Changes      gitdiff.ChangeSet                    `json:"changes"`
	DisplayLines []gitdiff.DisplayLine                `json:"display_lines"`
	Report       coverage.Report                      `json:"report"`
	Ownership    map[string][]coverage.Assignment     `json:"ownership"`
	Visuals      []requirements.InventoryVisualInputs `json:"visuals"`
}

func writeDerivedSnapshot(path string, snapshot *reviewSnapshot) error {
	value := persistedDerivedSnapshot{
		Version: 3, Changes: snapshot.changes, DisplayLines: snapshot.changes.DisplayLines,
		Report: snapshot.report, Ownership: snapshot.report.Ownership, Visuals: snapshot.coverageVisuals,
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	compressed, err := gzip.NewWriterLevel(file, gzip.BestSpeed)
	if err != nil {
		_ = file.Close()
		return err
	}
	encoder := json.NewEncoder(compressed)
	if err := encoder.Encode(value); err != nil {
		_ = compressed.Close()
		_ = file.Close()
		return err
	}
	if err := compressed.Close(); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

func readDerivedSnapshot(path string, snapshot *reviewSnapshot) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	compressed, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer compressed.Close()
	var value persistedDerivedSnapshot
	if err := json.NewDecoder(compressed).Decode(&value); err != nil {
		return err
	}
	if value.Version != 3 {
		return fmt.Errorf("unsupported review index version %d", value.Version)
	}
	value.Changes.DisplayLines = value.DisplayLines
	value.Report.Ownership = value.Ownership
	snapshot.changes, snapshot.report = value.Changes, value.Report
	snapshot.coverageVisuals = value.Visuals
	snapshot.coverageDeferred = len(value.Visuals) > 0
	if snapshot.coverageDeferred {
		snapshot.coverageOnce = &sync.Once{}
	}
	snapshot.diffErr = nil
	digest := sha256.Sum256([]byte(snapshot.changes.Repository + "\x00" + snapshot.changes.BaseOID + "\x00" + snapshot.changes.HeadOID))
	snapshot.identity = hex.EncodeToString(digest[:16])
	snapshot.indexComparison()
	return nil
}

// structuralFingerprint hashes every saga entry except ___reviews. Recording
// an approval or comment therefore cannot select a new structural generation.
func structuralFingerprint(root string) (string, error) {
	return filteredTreeFingerprint(root, func(_ string, entry fs.DirEntry) (include, skip bool) {
		if entry.IsDir() && entry.Name() == saga.ReviewsDir {
			return false, true
		}
		return true, false
	})
}

// treeFingerprint keeps the historical helper contract for callers and tests
// that need the complete saga tree. Structural cache keys use the filtered
// variant above.
func treeFingerprint(root string) (string, error) {
	return filteredTreeFingerprint(root, func(string, fs.DirEntry) (bool, bool) { return true, false })
}

func filteredTreeFingerprint(root string, selectEntry func(string, fs.DirEntry) (include, skip bool)) (string, error) {
	digest := sha256.New()
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		include, skip := selectEntry(relative, entry)
		if skip && entry.IsDir() {
			return filepath.SkipDir
		}
		if !include {
			return nil
		}
		if entry.IsDir() {
			fmt.Fprintf(digest, "d\x00%s\x00", filepath.ToSlash(relative))
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		fmt.Fprintf(digest, "f\x00%s\x00%d\x00%d\x00", filepath.ToSlash(relative), info.Size(), info.ModTime().UnixNano())
		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

// sourceFingerprint identifies the exact comparison gitdiff.ReadRange would
// produce for the range the reviewer was opened with.
func (a *app) sourceFingerprint(ctx context.Context, manifest saga.Manifest) (string, error) {
	// Every request asks this to see whether the snapshot is still current.
	// While refs and configuration are unchanged the answers are remembered,
	// so the check costs a few small file reads instead of Git processes.
	remoteOutput, _ := gitexec.ConfigOutput(ctx, a.sourceDir, "config", "--get", "remote.origin.url")
	remote := strings.TrimSpace(string(remoteOutput))
	against := a.rng.Against
	if a.rng.Observe() {
		against = a.rng.HeadRevision()
	}
	base, err := resolveCommit(ctx, a.sourceDir, against)
	if err != nil {
		return "", err
	}
	head, err := resolveCommit(ctx, a.sourceDir, a.rng.HeadRevision())
	if err != nil {
		return "", err
	}
	top, err := gitexec.TopLevel(ctx, a.sourceDir)
	if err != nil {
		return "", err
	}
	attributes, err := gitdiff.ComparisonIdentity(ctx, top, base, head)
	if err != nil {
		return "", err
	}
	return a.rng.Mode() + "\x00" + manifest.Source.Repository + "\x00" + base + " " + head + "\x00" + remote + "\x00" + attributes, nil
}

// resolveCommit is what `git rev-parse --verify <revision>^{commit}` prints.
func resolveCommit(ctx context.Context, dir, revision string) (string, error) {
	if commit, ok := gitexec.ResolveCommit(ctx, dir, revision); ok {
		return commit, nil
	}
	return gitOutput(ctx, dir, "rev-parse", "--verify", "--quiet", "--end-of-options", revision+"^{commit}")
}

// gitOutput is what `git -C dir args...` prints, trimmed and asked once per
// request.
func gitOutput(ctx context.Context, dir string, args ...string) (string, error) {
	if len(args) == 2 && args[0] == "rev-parse" && args[1] == "--show-toplevel" {
		return gitexec.TopLevel(ctx, dir)
	}
	output, err := gitexec.Output(ctx, append([]string{"-C", dir}, args...)...)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

// fileDeleted reports whether the comparison deletes path.
func (s *reviewSnapshot) fileDeleted(path string) bool {
	for _, index := range s.fileAtoms[path] {
		if atom := &s.changes.Atoms[index]; atom.Kind == "event" && atom.Event == "delete" {
			return true
		}
	}
	return false
}
