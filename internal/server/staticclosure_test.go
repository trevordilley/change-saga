package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/prototypes"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
	"golang.org/x/net/html"
)

func closureExport(t *testing.T, selection SnapshotSelection) string {
	t.Helper()
	output := closureOutput(t)
	cache := t.TempDir()
	if t.Name() == "TestStaticClosureAdversarialNativeBundle" && os.Getenv("STATIC_CLOSURE_RETAINED_RECEIPT") != "" {
		cache = closureRetainedReceipt(t).Cache
	}
	report, err := ExportStatic(t.Context(), selection, StaticExportOptions{Output: output, BasePath: "/published/", CacheRoot: cache})
	if err != nil {
		_, validation, _ := saga.LoadNarrative(selection.SagaRoot)
		if !validation.Valid {
			t.Logf("native validation: %+v", validation.Issues)
		}
		var failure *StaticClosureError
		if errors.As(err, &failure) {
			report := failure.Report
			if len(report.Issues) > 15 {
				report.Issues = report.Issues[:15]
			}
			data, _ := json.MarshalIndent(report, "", "  ")
			t.Fatalf("%v\n%s", err, data)
		}
		t.Fatal(err)
	}
	t.Logf("actual export prepared=%d reused=%d currentNativeRenderer=%+v", report.Prepared, report.Reused, narrativeRenderer())
	return output
}

func closureOutput(t *testing.T) string {
	t.Helper()
	base := os.Getenv("STATIC_CLOSURE_PRESERVE_OUTPUT")
	if base == "" {
		return filepath.Join(t.TempDir(), "publication")
	}
	if err := os.MkdirAll(base, 0700); err != nil {
		t.Fatal(err)
	}
	parent, err := os.MkdirTemp(base, strings.ReplaceAll(t.Name(), "/", "-")+"-")
	if err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(parent, "publication")
	t.Logf("preserved actual standalone publication=%s", output)
	return output
}
func closurePublication(t *testing.T, output string) staticExportPublication {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(output, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var p staticExportPublication
	if err = json.Unmarshal(body, &p); err != nil {
		t.Fatal(err)
	}
	return p
}
func closureVerify(t *testing.T, output string) StaticClosureReport {
	t.Helper()
	report, err := VerifyStaticExport(t.Context(), output)
	if err != nil {
		if len(report.Issues) > 15 {
			report.Issues = report.Issues[:15]
		}
		data, _ := json.MarshalIndent(report, "", "  ")
		t.Fatalf("%v\n%s", err, data)
	}
	return report
}
func closureBody(t *testing.T, output string, e StaticRequestEntry) []byte {
	t.Helper()
	if e.AssetPayload != nil {
		return e.AssetPayload.Bytes
	}
	name, ok := staticClosureFile("/published/", e.ObjectURL)
	if !ok {
		t.Fatal("nonportable object", e.ObjectURL)
	}
	body, err := os.ReadFile(filepath.Join(output, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// Real admitted authored evidence: >200 changed files, >200 source rows and
// independent item offset chains. No synthetic catalog or invented cursor.
func staticClosureLargeFixture(t *testing.T, files int) (serverReviewFixture, SnapshotSelection) {
	t.Helper()
	if files > 0 && os.Getenv("STATIC_CLOSURE_RETAINED_RECEIPT") != "" {
		receipt := closureRetainedReceipt(t)
		if files != 205 || receipt.Files != 205 || receipt.Rows != 430 {
			t.Fatal("retained evidence does not name the unchanged205-file/430-row fixture")
		}
		head := strings.TrimSpace(serverGit(t, receipt.Repository, "rev-parse", "HEAD"))
		base := strings.TrimSpace(serverGit(t, receipt.Repository, "rev-parse", "main"))
		if head != receipt.Head || base != receipt.Base || strings.TrimSpace(serverGit(t, receipt.Repository, "status", "--porcelain")) != "" {
			t.Fatal("retained fixture OIDs or authored source state changed")
		}
		names, err := os.ReadDir(filepath.Join(receipt.Repository, "tree"))
		if err != nil || len(names) != files {
			t.Fatal("retained authored file inventory changed", err)
		}
		rows, err := os.ReadFile(filepath.Join(receipt.Repository, "large.txt"))
		if err != nil || bytes.Count(rows, []byte("\n")) != receipt.Rows {
			t.Fatal("retained native source rows changed", err)
		}
		for n := range receipt.Rows {
			if !bytes.Contains(rows, []byte(fmt.Sprintf("native row %03d\n", n))) {
				t.Fatal("retained native source row missing", n)
			}
		}
		t.Logf("retained exact authored fixture source=%s base=%s owner=%s cache=%s; ordinary current renderer=%+v", head, base, receipt.Saga, receipt.Cache, narrativeRenderer())
		rng := SelectedRange{ID: "pr-7", Base: base, Head: head, Exact: true}
		selection := SnapshotSelection{SagaRoot: receipt.Saga, SagaRevision: head, SourceRepository: receipt.Repository, SourceRevision: head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}, ReviewRanges: []SelectedRange{rng}, Comparison: &SelectedRange{Base: base, Head: head, Exact: true}}
		return serverReviewFixture{root: receipt.Saga, repo: receipt.Repository, head: head}, selection
	}
	var f serverReviewFixture
	var selection SnapshotSelection
	if files > 0 {
		f = newServerReviewFixture(t)
		base := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "main"))
		selection = SnapshotSelection{SagaRoot: f.root, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/acme/app.git"}, ReviewRanges: []SelectedRange{{ID: "pr-7", Base: base, Head: f.head, Exact: true}}}
	} else {
		f, selection, _ = reviewItemFixture(t, 430, 58, func(int) int { return 1 })
	}
	for i := range files {
		writeServerFile(t, filepath.Join(f.repo, fmt.Sprintf("tree/f%03d.txt", i)), fmt.Sprintf("native file %03d\n", i))
	}
	var rows strings.Builder
	for i := range 430 {
		fmt.Fprintf(&rows, "native row %03d\n", i)
	}
	writeServerFile(t, filepath.Join(f.repo, "large.txt"), rows.String())
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Native finite files and rows")
	source := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	document := mustReviewDocument(t, f.root)
	slide := document.FindReview("pr-7").Deck.Slides[0]
	first := slide.Items[0]
	// A second authored Item has a different offset chain, not a shared cursor.
	secondTarget := saga.ReviewItemTarget("app", "pr-7", "queue", "second")
	name, _ := saga.FlatItemFilename(slide.Target, secondTarget, 1)
	writeServerJSON(t, filepath.Join(document.FindReview("pr-7").Deck.Directory, name), saga.ItemManifest{Version: saga.DeckRecordVersion, ID: "second", Rank: 1, SlideID: "queue", Kind: "node", Label: "Second independent selection", Description: "Another native selection.", Selector: saga.LandmarkSelector{Type: "element", ElementID: "second"}, Record: "urn:change-saga:app:feature:" + serverFeature})
	var refs []coderef.Reference
	// Retain distinct exact native saved reference ranges from the first item.
	old, err := os.ReadFile(filepath.Join(document.FindReview("pr-7").Deck.Directory, saga.FlatEvidenceFilename(first.Target, "queue")))
	if err != nil {
		t.Fatal(err)
	}
	var code saga.CodeFile
	if err = json.Unmarshal(old, &code); err != nil {
		t.Fatal(err)
	}
	refs = append(refs, code.References[:min(33, len(code.References))]...)
	writeServerJSON(t, filepath.Join(document.FindReview("pr-7").Deck.Directory, saga.FlatEvidenceFilename(secondTarget, "queue")), saga.CodeFile{Version: saga.CurrentVersion, References: refs})
	slide.ReadingOrder = append(slide.ReadingOrder, "second")
	writeServerJSON(t, filepath.Join(f.root, filepath.FromSlash(slide.Path)), slide.SlideManifest)
	visual, err := os.ReadFile(filepath.Join(slide.Directory, slide.Entrypoint))
	if err != nil {
		t.Fatal(err)
	}
	writeServerFile(t, filepath.Join(slide.Directory, slide.Entrypoint), strings.Replace(string(visual), "</svg>", `<rect id="second" x="5" width="4" height="4"/></svg>`, 1))
	// Exact source pin for the large source body goes through the ordinary author.
	fragment := filepath.Join(serverFeatureDir(f.root), "large.fragment")
	writeServerFile(t, filepath.Join(fragment, "fragment.json"), `{"version":2,"id":"large","title":"Large native code","media_type":"text/markdown","entrypoint":"content.md"}`)
	writeServerFile(t, filepath.Join(fragment, "content.md"), "Loading is ordinary authored prose. No truncation or failure is implied.\n")
	writeServerFile(t, filepath.Join(fragment, saga.CodeDirName, "large.json"), codeRecordJSON(t, f.repo, [2]string{(coderef.Location{Commit: source, Path: "large.txt", Start: 1, End: 430}).String(), "Every native row."}))
	if _, err := prototypes.AddExternal(f.root, "app", prototypes.AddExternalInput{Feature: serverFeature, ID: "external", Title: "Explicit external", State: prototypes.StateReady, URL: "https://example.test/no-network-needed"}); err != nil {
		t.Fatal(err)
	}
	serverGit(t, f.repo, "add", ".")
	serverGit(t, f.repo, "commit", "-qm", "Independent native item selections")
	head := strings.TrimSpace(serverGit(t, f.repo, "rev-parse", "HEAD"))
	selection.SagaRevision = head
	selection.SourceRevision = head
	selection.SourceRepository = f.repo
	selection.Comparison = &SelectedRange{Base: selection.ReviewRanges[0].Base, Head: head, Exact: true}
	selection.ReviewRanges[0].Head = head
	return f, selection
}

type staticClosureRetainedReceipt struct {
	Repository string `json:"fixture"`
	Saga       string `json:"saga"`
	Cache      string `json:"cache"`
	Head       string `json:"source_head"`
	Base       string `json:"comparison_base"`
	Files      int    `json:"authored_tree_files"`
	Rows       int    `json:"source_rows"`
}

func closureRetainedReceipt(t *testing.T) staticClosureRetainedReceipt {
	t.Helper()
	body, err := os.ReadFile(os.Getenv("STATIC_CLOSURE_RETAINED_RECEIPT"))
	if err != nil {
		t.Fatal(err)
	}
	var receipt staticClosureRetainedReceipt
	if err = json.Unmarshal(body, &receipt); err != nil || receipt.Repository == "" || receipt.Saga == "" || receipt.Cache == "" || receipt.Head == "" || receipt.Base == "" {
		t.Fatal("invalid explicitly retained fixture receipt", err)
	}
	return receipt
}

func TestStaticClosureAdversarialNativeBundle(t *testing.T) {
	started := time.Now()
	f, selection := staticClosureLargeFixture(t, 205)
	t.Logf("stage fixture admitted elapsed=%s authoredFiles=205 sourceRows=430", time.Since(started))
	exportStarted := time.Now()
	output := closureExport(t, selection)
	t.Logf("stage actual standalone ExportStatic completed elapsed=%s total=%s", time.Since(exportStarted), time.Since(started))
	p := closurePublication(t, output)
	report := closureVerify(t, output)
	if report.NativeReads < 205 || report.ParsedReads == 0 || !report.Complete {
		t.Fatal(report)
	}
	if !strings.Contains(strings.Join(report.ExternalLinks, "\n"), "https://example.test/no-network-needed") {
		t.Fatal("external prototype not disclosed")
	}
	// Compare every selected native lazy page to the real handler before removing
	// both roots. Read all pages, not only anchors or first window.
	owner := &app{root: f.root, sourceDir: f.repo, rng: gitdiff.Range{Against: selection.Comparison.Base, Head: selection.Comparison.Head}, template: serverTemplate(t)}
	native := newMux(owner)
	offsets := map[string][]int{}
	rowPages := 0
	var late StaticRequestEntry
	var passive StaticRequestEntry
	for _, e := range p.Requests.Entries {
		if e.Request.Path == "/api/file-diff" && e.Request.Query.Get("file") == "large.txt" || strings.HasSuffix(e.Request.Path, "/item-diffs") {
			raw := e.Request.Path
			if q := e.Request.Query.Encode(); q != "" {
				raw += "?" + q
			}
			request := httptest.NewRequest("GET", raw, nil)
			request.Header.Set("X-Change-Saga-Async", "true")
			response := httptest.NewRecorder()
			native.ServeHTTP(response, request)
			if response.Code != 200 || !bytes.Equal(response.Body.Bytes(), closureBody(t, output, e)) {
				t.Fatalf("native continuation parity %s: %d", e.Key, response.Code)
			}
			if strings.HasSuffix(e.Request.Path, "/item-diffs") {
				offset := 0
				fmt.Sscan(e.Request.Query.Get("offset"), &offset)
				offsets[e.Request.Query.Get("target")] = append(offsets[e.Request.Query.Get("target")], offset)
				if offset > 0 {
					late = e
				}
			} else {
				rowPages++
				if e.Request.Query.Get("cursor") != "" {
					late = e
				}
			}
		}
		if e.Request.Representation == RepresentationAsset && e.AssetPayload == nil && !strings.HasPrefix(e.Request.Path, "/app") && passive.Key == "" {
			passive = e
		}
	}
	for target, values := range offsets {
		sort.Ints(values)
		_ = target
	}
	closureReconstructNative(t, output, p)
	t.Logf("stage native parity and reconstruction completed elapsed=%s", time.Since(started))
	if len(offsets) != 2 || rowPages < 3 || late.Key == "" {
		t.Fatalf("native continuation fixture insufficient offsets=%v rows=%d", offsets, rowPages)
	}
	if err := os.RemoveAll(f.repo); err != nil {
		t.Fatal(err)
	}
	closureVerify(t, output)
	server := httptest.NewServer(http.StripPrefix("/published/", http.FileServer(http.Dir(output))))
	defer server.Close()
	// Headerless HTTP crawl includes every concrete late lazy read and packaged
	// artifact. It needs no Change Saga listener, source or request headers.
	for _, a := range p.Artifacts {
		response, err := http.Get(server.URL + "/published/" + a.File)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != 200 {
			t.Fatalf("headerless %s: %d", a.File, response.StatusCode)
		}
	}
	t.Run("deleted-late-continuation", func(t *testing.T) { closureCorrupt(t, output, late, false) })
	if passive.Key != "" {
		t.Run("tampered-asset", func(t *testing.T) { closureCorrupt(t, output, passive, true) })
	} else {
		t.Fatal("passive asset fixture missing")
	}
	t.Run("missing-supported-route", func(t *testing.T) {
		mutated := p
		mutated.Requests.Entries = append([]StaticRequestEntry{}, p.Requests.Entries...)
		for i, e := range mutated.Requests.Entries {
			if e.Key == late.Key {
				mutated.Requests.Entries = append(mutated.Requests.Entries[:i], mutated.Requests.Entries[i+1:]...)
				break
			}
		}
		closureRejectPublication(t, output, mutated, "missing-request")
	})
	t.Run("removed-HX-with-full-present", func(t *testing.T) {
		mutated := p
		mutated.Requests.Entries = append([]StaticRequestEntry{}, p.Requests.Entries...)
		for i, e := range mutated.Requests.Entries {
			if e.Request.Path == "/reviews/pr-7" && e.Request.Representation == RepresentationHXReplacementShell {
				mutated.Requests.Entries = append(mutated.Requests.Entries[:i], mutated.Requests.Entries[i+1:]...)
				break
			}
		}
		closureRejectPublication(t, output, mutated, "page-representation")
	})
	t.Run("invalid-metadata", func(t *testing.T) {
		mutated := p
		mutated.Native.Objects = append([]StaticManifestObject{}, p.Native.Objects...)
		mutated.Native.Objects[0].Descriptor.Status = 202
		closureRejectPublication(t, output, mutated, "native-manifest")
	})
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") != "" {
		evidence := os.Getenv("STATIC_CLOSURE_BROWSER_OUTPUT")
		if evidence == "" {
			evidence = t.TempDir()
		}
		if err := os.MkdirAll(evidence, 0700); err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), "node", "staticclosure_probe.mjs", output, evidence, "files")
		log, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("standalone lazy browser: %v\n%s", err, log)
		}
		t.Log(string(log))
	}
	t.Logf("standalone artifacts=%d native reads=%d parsed reads=%d independent item offsets=%v code pages=%d", report.Artifacts, report.NativeReads, report.ParsedReads, offsets, rowPages)
}
func closureCorrupt(t *testing.T, output string, e StaticRequestEntry, tamper bool) {
	t.Helper()
	name, _ := staticClosureFile("/published/", e.ObjectURL)
	file := filepath.Join(output, filepath.FromSlash(name))
	original, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	defer os.WriteFile(file, original, 0644)
	if tamper {
		err = os.WriteFile(file, append(bytes.Clone(original), []byte("tampered")...), 0644)
	} else {
		err = os.Remove(file)
	}
	if err != nil {
		t.Fatal(err)
	}
	report, err := VerifyStaticExport(t.Context(), output)
	if err == nil || report.Complete {
		t.Fatal("corrupt required body accepted")
	}
	found := false
	for _, i := range report.Issues {
		if i.Source == e.Key && i.Reference == e.ObjectURL {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing exact source/key diagnostic: %v", report.Issues)
	}
}
func closureRejectPublication(t *testing.T, output string, p staticExportPublication, code string) {
	t.Helper()
	report, err := verifyStaticClosure(t.Context(), p, func(name string) ([]byte, error) { return os.ReadFile(filepath.Join(output, filepath.FromSlash(name))) })
	if err == nil || report.Complete {
		t.Fatal("corrupt manifest accepted")
	}
	for _, i := range report.Issues {
		if i.Code == code {
			return
		}
	}
	t.Fatalf("missing diagnostic %s: %v", code, report.Issues)
}

func TestStaticClosureSavedPrototypePinsAndNestedSections(t *testing.T) {
	selection, repo, pin := selectedAssetsFixture(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/app.git")
	nested := filepath.Join(serverFeatureDir(selection.SagaRoot), "outer.chapter", "inner")
	writeServerFile(t, filepath.Join(filepath.Dir(nested), "chapter.json"), `{"version":2,"id":"outer","title":"Outer"}`)
	writeServerFile(t, filepath.Join(nested, "section.json"), `{"version":2,"id":"inner","title":"Inner"}`)
	writeServerFile(t, filepath.Join(nested, "deep.fragment", "fragment.json"), `{"version":2,"id":"deep","title":"Deep lazy narrative","media_type":"text/markdown","entrypoint":"content.md"}`)
	writeServerFile(t, filepath.Join(nested, "deep.fragment", "content.md"), "Nested native reading.\n")
	serverGit(t, repo, "add", ".")
	serverGit(t, repo, "commit", "-qm", "Nested authored native sections")
	selection.SagaRevision = strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
	output := closureExport(t, selection)
	p := closurePublication(t, output)
	if p.Native.AnchorIndex == nil || len(p.Navigation.Resources) < 4 {
		t.Fatal("saved native asset/anchor receipt missing")
	}
	native := newMux(&app{root: selection.SagaRoot, sourceDir: repo, template: serverTemplate(t)})
	sectionSeen, fragmentSeen := false, false
	for _, entry := range p.Requests.Entries {
		if entry.Request.Path == "/api/section" && entry.Request.Query.Get("target") == "urn:change-saga:capture:chapter:outer" || entry.Request.Path == "/api/fragment" && entry.Request.Query.Get("target") == "urn:change-saga:capture:fragment:deep" {
			raw := entry.Request.Path + "?" + entry.Request.Query.Encode()
			response := httptest.NewRecorder()
			native.ServeHTTP(response, httptest.NewRequest("GET", raw, nil))
			if response.Code != 200 || !bytes.Equal(response.Body.Bytes(), closureBody(t, output, entry)) {
				t.Fatal("nested native section/fragment closure differs", entry.Key, response.Code)
			}
			if entry.Request.Path == "/api/section" {
				sectionSeen = true
			} else {
				fragmentSeen = true
			}
		}
	}
	if !sectionSeen || !fragmentSeen {
		t.Fatal("nested lazy section/fragment reads omitted")
	}

	if err := os.RemoveAll(repo); err != nil {
		t.Fatal(err)
	}
	first := closureVerify(t, output)
	second := closureVerify(t, output)
	if !reflect.DeepEqual(first, second) {
		t.Fatal("closure report is nondeterministic")
	}
	assetChecked := false
	for _, entry := range p.Requests.Entries {
		if entry.Request.Representation == RepresentationAsset && entry.AssetPayload == nil && strings.HasPrefix(entry.Request.Path, "/p/") {
			closureCorrupt(t, output, entry, true)
			assetChecked = true
			break
		}
	}
	if !assetChecked {
		t.Fatal("saved source passive asset tamper fixture missing")
	}
	t.Run("missing-HX-with-full-present", func(t *testing.T) {
		altered := closureClonePublication(t, p)
		for i, entry := range altered.Requests.Entries {
			if entry.Request.Path == "/features/core" && entry.Request.Representation == RepresentationHXReplacementShell {
				altered.Requests.Entries = append(altered.Requests.Entries[:i], altered.Requests.Entries[i+1:]...)
				break
			}
		}
		closureRejectPublication(t, output, altered, "page-representation")
	})
	t.Run("query-contract", func(t *testing.T) {
		altered := closureClonePublication(t, p)
		altered.Requests.QueryNames["/api/section"] = []string{}
		closureRejectPublication(t, output, altered, "query-contract")
	})
	t.Run("shell-descriptor", func(t *testing.T) {
		altered := closureClonePublication(t, p)
		altered.HTMX.Shells[0].Output = fragmentcache.DigestOutput([]byte("unrelated body"))
		closureRejectPublication(t, output, altered, "shell-receipt")
	})
	t.Run("unemitted-inline-style-receipt", func(t *testing.T) {
		altered := closureClonePublication(t, p)
		altered.Navigation.Styles = append(altered.Navigation.Styles, StaticNavigationStyle{Original: "unemitted native style", Delivery: "invented delivery"})
		closureRejectPublication(t, output, altered, "inline-font-receipt")
	})
	css := -1
	for i, resource := range p.PackageResources {
		if resource.Asset.Class == AssetNative && resource.Kind == StaticPackageFontCSS {
			css = i
			break
		}
	}
	if css < 0 {
		t.Fatal("native compiled stylesheet lacks admitted font adaptation")
	}
	t.Run("removed-native-css-font-adaptation", func(t *testing.T) {
		altered := closureClonePublication(t, p)
		altered.PackageResources[css].FontAdaptation = nil
		closureRejectPublication(t, output, altered, "css-font-receipt")
	})
	t.Run("native-css-font-input", func(t *testing.T) {
		altered := closureClonePublication(t, p)
		altered.PackageResources[css].FontAdaptation.Input = fragmentcache.InputKey("sha256:" + strings.Repeat("1", 64))
		closureRejectPublication(t, output, altered, "css-font-receipt")
	})
	t.Run("native-css-font-output", func(t *testing.T) {
		altered := closureClonePublication(t, p)
		altered.PackageResources[css].FontAdaptation.Output = fragmentcache.DigestOutput([]byte("unrelated fonts"))
		closureRejectPublication(t, output, altered, "css-font-output")
	})
	for _, mutation := range []struct {
		name, code string
		edit       func(string) (string, error)
	}{
		{"resealed-native-css-font-bytes", "css-font-bytes", func(text string) (string, error) {
			return staticCSSReplace(text, func(value string) (string, error) {
				if strings.HasPrefix(value, "data:font/ttf;base64,") {
					return "data:font/ttf;base64,AA==", nil
				}
				return value, nil
			})
		}},
		{"resealed-native-css-nonfont-bytes", "css-font-transform", func(text string) (string, error) {
			return text + "\nbody{opacity:.01}\n", nil
		}},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			altered := closureClonePublication(t, p)
			resource := altered.PackageResources[css]
			file, ok := staticClosureFile(p.BasePath, resource.Path)
			if !ok {
				t.Fatal("nonportable CSS delivery")
			}
			body, err := os.ReadFile(filepath.Join(output, filepath.FromSlash(file)))
			if err != nil {
				t.Fatal(err)
			}
			text, encoding, err := decodeStaticFontText(body, "text/css", false)
			if err != nil {
				t.Fatal(err)
			}
			text, err = mutation.edit(text)
			if err != nil {
				t.Fatal(err)
			}
			changed, err := encoding.encode(text)
			if err != nil || bytes.Equal(body, changed) {
				t.Fatal("actual consumed CSS font mutation missing", err)
			}
			digest := fragmentcache.DigestOutput(changed)
			altered.PackageResources[css].FontAdaptation.Output = digest
			for i := range altered.Navigation.Resources {
				if altered.Navigation.Resources[i].Path == resource.Path {
					altered.Navigation.Resources[i].Output = digest
				}
			}
			for i := range altered.Projections {
				if altered.Projections[i].Path == resource.Path {
					altered.Projections[i].Descriptor.Output = digest
				}
			}
			for i := range altered.Artifacts {
				if altered.Artifacts[i].File == file {
					altered.Artifacts[i].Digest = digest
				}
			}
			// Consistently edited delivery digests cannot waive the exact font
			// bytes or the allowed transformation of unchanged native CSS inputs.
			report, err := verifyStaticClosure(t.Context(), altered, func(name string) ([]byte, error) {
				if name == file {
					return changed, nil
				}
				return os.ReadFile(filepath.Join(output, filepath.FromSlash(name)))
			})
			if err == nil || report.Complete {
				t.Fatal("resealed wrong consumed font accepted")
			}
			for _, issue := range report.Issues {
				if issue.Code == mutation.code {
					return
				}
			}
			t.Fatal("missing independent CSS transformation diagnostic", mutation.code, report.Issues)
		})
	}

	for _, resource := range p.Navigation.Resources {
		if strings.Contains(resource.Path, repo) || strings.Contains(resource.ResourceURL, repo) {
			t.Fatal("runtime borrowed source locator")
		}
	}
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") != "" {
		evidence := os.Getenv("STATIC_CLOSURE_BROWSER_OUTPUT")
		if evidence == "" {
			evidence = t.TempDir()
		} else {
			evidence = filepath.Join(evidence, "prototypes")
		}
		if err := os.MkdirAll(evidence, 0700); err != nil {
			t.Fatal(err)
		}
		command := exec.CommandContext(t.Context(), "node", "staticclosure_prototype_probe.mjs", output, evidence, pin)
		log, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("actual saved prototype readiness/wrapper: %v\n%s", err, log)
		}
		t.Log(string(log))
	}
}

// Parser-only adversaries retain real owned entries. Emitted URLs never gain
// ownership just because a prefix/endpoint exists in the route inventory.
func TestStaticClosureEmittedReadsDoNotInferOwners(t *testing.T) {
	r := StaticRequest{Path: "/api/history", Representation: RepresentationAsync, Query: url.Values{"target": {"urn:change-saga:app:feature:a"}}}
	key, _ := r.Key()
	v := &staticClosureVerifier{ctx: context.Background(), p: staticExportPublication{BasePath: "/published/"}, entries: map[string]StaticRequestEntry{key: {Key: key, Request: r}}, files: map[string][]byte{}, external: map[string]bool{}}
	v.parseHTML("owned-shell", "/", []byte(`<p>Loading and truncation are harmless prose.</p><div hidden data-history-href="/api/history?target=urn:change-saga:app:feature:a"></div><template><div data-history-href="/api/history?target=urn:change-saga:app:feature:missing"></div></template><code data-history-open="change-saga /original/source">inert CLI</code><svg><use href="#i-link"/></svg>`), true)
	if v.report.ParsedReads != 1 || len(v.report.Issues) != 1 || !strings.Contains(v.report.Issues[0].Reference, "missing") {
		t.Fatal(v.report)
	}
}

func TestStaticClosureKnownNativeUsageLimit(t *testing.T) {
	root, repo := technicalFixture(t)
	const target = "urn:change-saga:test:component:store"
	inventory, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	record := inventory.Find(target)
	pin := saga.DocumentationLink{Target: target, Revision: requirements.ContentPin(target, record.CurrentRevision.ID)}
	board := diagram.Document{Version: 1, Width: 2100, Height: 2100}
	for n := range 201 {
		board.Elements = append(board.Elements, diagram.Element{ID: fmt.Sprintf("use-%03d", n), Kind: "node", Shape: "rect", Style: "normal", Label: fmt.Sprintf("Use %03d", n), X: float64(n%15) * 140, Y: float64(n/15) * 140, Width: 120, Height: 90, Documentation: &pin})
	}
	if _, err = requirements.PublishWhiteboard(t.Context(), root, "test", "usage-owners", "", "", "Declared native owners", board); err != nil {
		t.Fatal(err)
	}
	head := commitServerDocumentation(t, root)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/a.git")
	selection := SnapshotSelection{SagaRoot: root, SourceRepository: repo, SagaRevision: head, SourceRevision: head, Repository: fragmentcache.Namespace{Kind: fragmentcache.PortableNamespace, ID: "https://example.test/a.git"}}
	native := httptest.NewRecorder()
	newMux(&app{root: root, sourceDir: repo, template: serverTemplate(t)}).ServeHTTP(native, httptest.NewRequest("GET", "/api/technical-usages?target="+url.QueryEscape(target), nil))
	if native.Code != 200 || !bytes.Contains(native.Body.Bytes(), []byte("2 more uses are not listed here.")) {
		t.Fatal("real native201-owner overflow fixture did not retain native diagnostic", native.Code)
	}
	output := closureExport(t, selection)
	p := closurePublication(t, output)
	var selected StaticRequestEntry
	for _, e := range p.Requests.Entries {
		if e.Request.Path == "/api/technical-usages" && e.Request.Query.Get("target") == target {
			selected = e
		}
	}
	if selected.Key == "" || !bytes.Equal(closureBody(t, output, selected), native.Body.Bytes()) {
		t.Fatal("native limit immutable bytes changed")
	}
	// The actual browser interaction first materializes the element action bar,
	// then opens this exact appearance's saved definition and lazy usage panel.
	// Check both captured bodies against the live native owner before cleanup.
	handler := newMux(&app{root: root, sourceDir: repo, template: serverTemplate(t)})
	actionSeen, definitionSeen := false, false
	for _, entry := range p.Requests.Entries {
		action := entry.Request.Path == "/api/whiteboard-element" && entry.Request.Query.Get("board") == "usage-owners" && entry.Request.Query.Get("element") == "use-000"
		definition := entry.Request.Path == "/api/documentation" && entry.Request.Query.Get("target") == target && entry.Request.Query.Get("item") == "urn:change-saga:test:whiteboard:usage-owners:element:use-000"
		if !action && !definition {
			continue
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest("GET", entry.Request.Path+"?"+entry.Request.Query.Encode(), nil))
		if response.Code != entry.Response.Status || !bytes.Equal(response.Body.Bytes(), closureBody(t, output, entry)) || response.Header().Get("Content-Type") != entry.Response.MediaType {
			t.Fatal("exact native inspector/action parity differs", entry.Key, response.Code)
		}
		actionSeen, definitionSeen = actionSeen || action, definitionSeen || definition
	}
	if !actionSeen || !definitionSeen {
		t.Fatal("native element action/definition selection missing")
	}
	if err = os.RemoveAll(repo); err != nil {
		t.Fatal(err)
	}
	report := closureVerify(t, output)
	found := false
	for _, limit := range report.NativeLimits {
		if limit.Target == target {
			found = true
			if limit.Total != 202 || limit.Displayed != 200 || limit.Captured != 202 || limit.QueryLimit != 500 || limit.Depth != 1 {
				t.Fatal(limit)
			}
		}
	}
	if !found {
		t.Fatal("native limit not explicitly disclosed")
	}
	altered := p
	altered.NativeLimits = append([]StaticClosureNativeLimit{}, p.NativeLimits...)
	for i := range altered.NativeLimits {
		if altered.NativeLimits[i].Target == target {
			altered.NativeLimits[i].QueryLimit = 999
		}
	}
	closureRejectPublication(t, output, altered, "native-limit")
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") != "" {
		evidence := os.Getenv("STATIC_CLOSURE_BROWSER_OUTPUT")
		if evidence == "" {
			evidence = t.TempDir()
		} else {
			evidence = filepath.Join(evidence, "inspectors")
		}
		if err := os.MkdirAll(evidence, 0700); err != nil {
			t.Fatal(err)
		}
		command := exec.CommandContext(t.Context(), "node", "staticclosure_inspector_probe.mjs", output, evidence)
		log, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("actual static hidden inspector reads: %v\n%s", err, log)
		}
		t.Log(string(log))
	}

}

func TestStaticClosureURLCoordinatesAndTerminalWindows(t *testing.T) {
	for _, test := range []struct{ raw, want string }{{"/published/a%20b/caf%C3%A9.txt", "a b/café.txt"}, {"/published/literal%2520.txt", "literal%20.txt"}, {"/published/%252F.txt", "%2F.txt"}} {
		got, ok := staticClosureFile("/published/", test.raw)
		if !ok || got != test.want {
			t.Fatal(test, got, ok)
		}
	}
	for _, raw := range []string{"/published/a%2fb.txt", "/published/%2e%2e/x", "/published/a%5cb.txt"} {
		if _, ok := staticClosureFile("/published/", raw); ok {
			t.Fatal("unsafe escaped artifact", raw)
		}
	}
	request := StaticRequest{Path: "/reviews/pr-7", Representation: RepresentationFull}
	key, _ := request.Key()
	v := &staticClosureVerifier{ctx: context.Background(), p: staticExportPublication{BasePath: "/reviews/"}, entries: map[string]StaticRequestEntry{key: {Key: key, Request: request}}, files: map[string][]byte{}, external: map[string]bool{}}
	v.parseHTML("native-root", "/", []byte(`<a href="/reviews/pr-7">Review</a>`), true)
	if len(v.report.Issues) != 0 || v.report.ParsedReads != 1 {
		t.Fatal("native prefix was stripped from unchanged object", v.report)
	}
	e := StaticRequestEntry{Key: "terminal", Request: StaticRequest{Path: "/api/code", Representation: RepresentationAsync}, Response: StaticRouteResponse{MediaType: "text/html", Headers: []fragmentcache.Header{{Name: fragmentcache.HeaderName("X-Change-Saga-Total"), Value: "205"}, {Name: fragmentcache.HeaderName("X-Change-Saga-Returned"), Value: "200"}, {Name: fragmentcache.HeaderName("X-Change-Saga-Has-More"), Value: "false"}}}}
	v.verifyContinuation(e, nil)
	if len(v.report.Issues) != 1 || v.report.Issues[0].Code != "continuation-terminal" {
		t.Fatal("false early terminal accepted", v.report)
	}
}

func closureReconstructNative(t *testing.T, output string, p staticExportPublication) {
	t.Helper()
	for _, route := range []string{"/api/code", "/api/file-diff"} {
		var first *StaticRequestEntry
		for i := range p.Requests.Entries {
			e := &p.Requests.Entries[i]
			if e.Request.Path != route || e.Request.Query.Get("cursor") != "" || e.Request.Query.Get("target") != "" || e.Request.Query.Get("ref") != "" || e.Request.Query.Get("view") != "" {
				continue
			}
			if route == "/api/file-diff" && e.Request.Query.Get("file") != "large.txt" {
				continue
			}
			if route == "/api/code" && e.Request.Query.Get("file") != "" {
				continue
			}
			first = e
			break
		}
		if first == nil {
			t.Fatal("native chain missing", route)
		}
		var collected []string
		visited := map[string]bool{}
		entry := first
		for entry != nil {
			if visited[entry.Key] {
				t.Fatal("native cursor cycle", entry.Key)
			}
			visited[entry.Key] = true
			body := closureBody(t, output, *entry)
			doc, _ := html.Parse(bytes.NewReader(body))
			var walk func(*html.Node)
			walk = func(n *html.Node) {
				if n.Type == html.ElementNode {
					a := closureAttrs(n)
					if route == "/api/code" {
						if name := a["data-tree-path"]; strings.HasPrefix(name, "tree/f") {
							collected = append(collected, name)
						}
					} else if n.Data == "code" && strings.Contains(a["class"], "code-line") {
						if text := closureText(n); strings.HasPrefix(text, "native row ") {
							collected = append(collected, text)
						}
					}
				}
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					walk(c)
				}
			}
			walk(doc)
			next := ""
			for _, h := range entry.Response.Headers {
				if string(h.Name) == "X-Change-Saga-Next-Cursor" {
					next = h.Value
				}
			}
			entry = nil
			if next != "" {
				for i := range p.Requests.Entries {
					e := &p.Requests.Entries[i]
					if e.Request.Path == first.Request.Path && e.Request.Query.Get("cursor") == next && e.Request.Query.Get("file") == first.Request.Query.Get("file") && e.Request.Query.Get("view") == first.Request.Query.Get("view") {
						entry = e
						break
					}
				}
				if entry == nil {
					t.Fatal("native late continuation missing", route)
				}
			}
		}
		var expected []string
		if route == "/api/code" {
			for i := range 205 {
				expected = append(expected, fmt.Sprintf("tree/f%03d.txt", i))
			}
		} else {
			for i := range 430 {
				expected = append(expected, fmt.Sprintf("native row %03d", i))
			}
		}
		if !reflect.DeepEqual(collected, expected) {
			t.Fatalf("native %s chain order/count=%d want%d (pages%d)", route, len(collected), len(expected), len(visited))
		}
	}
}

func TestStaticClosureIndependentNativeItemContinuations(t *testing.T) {
	f, selection := staticClosureLargeFixture(t, 0)
	output := closureExport(t, selection)
	p := closurePublication(t, output)
	offsets := map[string][]int{}
	var late StaticRequestEntry
	native := newMux(&app{root: f.root, sourceDir: f.repo, rng: gitdiff.Range{Against: selection.Comparison.Base, Head: selection.Comparison.Head}, template: serverTemplate(t)})
	for _, e := range p.Requests.Entries {
		if !strings.HasSuffix(e.Request.Path, "/item-diffs") {
			continue
		}
		offset := 0
		fmt.Sscan(e.Request.Query.Get("offset"), &offset)
		offsets[e.Request.Query.Get("target")] = append(offsets[e.Request.Query.Get("target")], offset)
		raw := e.Request.Path + "?" + e.Request.Query.Encode()
		r := httptest.NewRecorder()
		native.ServeHTTP(r, httptest.NewRequest("GET", raw, nil))
		if r.Code != 200 || !bytes.Equal(r.Body.Bytes(), closureBody(t, output, e)) {
			t.Fatal("native independent item page differs", e.Key)
		}
		if offset > 0 {
			late = e
		}
	}
	var counts []int
	for _, chain := range offsets {
		sort.Ints(chain)
		counts = append(counts, len(chain))
	}
	sort.Ints(counts)
	if !reflect.DeepEqual(counts, []int{2, 3}) {
		t.Fatalf("actual independent native item offsets: %v", offsets)
	}
	if err := os.RemoveAll(f.repo); err != nil {
		t.Fatal(err)
	}
	closureVerify(t, output)
	closureCorrupt(t, output, late, false)
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") != "" {
		evidence := os.Getenv("STATIC_CLOSURE_BROWSER_OUTPUT")
		if evidence == "" {
			evidence = t.TempDir()
		} else {
			evidence = filepath.Join(evidence, "items")
		}
		if err := os.MkdirAll(evidence, 0700); err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), "node", "staticclosure_probe.mjs", output, evidence, "items")
		log, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("native item browser: %v\n%s", err, log)
		}
		t.Log(string(log))
	}
	t.Logf("native independent offset order: %v", offsets)
}

func TestStaticClosureFileTreeRequiresExactLazySelection(t *testing.T) {
	full := StaticRequest{Path: "/", Representation: RepresentationFull}
	fullKey, _ := full.Key()
	code := StaticRequest{Path: "/api/code", Representation: RepresentationAsync, Query: url.Values{"file": {"present.go"}}}
	codeKey, _ := code.Key()
	v := &staticClosureVerifier{ctx: context.Background(), p: staticExportPublication{BasePath: "/published/"}, entries: map[string]StaticRequestEntry{fullKey: {Key: fullKey, Request: full}, codeKey: {Key: codeKey, Request: code}}, files: map[string][]byte{}, external: map[string]bool{}}
	v.parseHTML("native-code-catalog", "/api/code", []byte(`<a data-tree-file data-tree-path="present.go" href="/?view=code&amp;file=present.go">Present</a><a data-tree-file data-tree-path="missing.go" href="/?view=code&amp;file=missing.go">Missing</a>`), true)
	if len(v.report.Issues) != 1 || v.report.Issues[0].Reference != "/api/code?file=missing.go" || !strings.Contains(v.report.Issues[0].Detail, "data-tree-file") {
		t.Fatal("full root link hid missing lazy selected-file read", v.report)
	}
}

func TestStaticClosureWhiteboardActionsRequireExactLazySelection(t *testing.T) {
	const pin = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	request := StaticRequest{Path: "/api/whiteboard-element", Representation: RepresentationInspector, Query: url.Values{"board": {"owners"}, "content_digest": {pin}, "element": {"use-000"}}}
	key, err := request.Key()
	if err != nil {
		t.Fatal(err)
	}
	makeVerifier := func() *staticClosureVerifier {
		return &staticClosureVerifier{ctx: t.Context(), p: staticExportPublication{BasePath: "/published/"}, entries: map[string]StaticRequestEntry{}, files: map[string][]byte{}, external: map[string]bool{}}
	}
	body := []byte(`<section data-whiteboard-view><svg><g tabindex="0" data-whiteboard-element="use-000" data-whiteboard-board="owners" data-whiteboard-content-digest="` + pin + `"></g></svg></section>`)
	v := makeVerifier()
	v.parseHTML("native-board", "/technical/whiteboards/owners", body, true)
	if len(v.report.Issues) != 1 || !strings.Contains(v.report.Issues[0].Reference, "/api/whiteboard-element?") {
		t.Fatal("missing exact lazy element action read not detected", v.report)
	}
	v = makeVerifier()
	v.entries[key] = StaticRequestEntry{Key: key, Request: request}
	v.parseHTML("native-board", "/technical/whiteboards/owners", body, true)
	if len(v.report.Issues) != 0 || v.report.ParsedReads != 1 {
		t.Fatal("exact declared element action read rejected", v.report)
	}
	v.report = StaticClosureReport{}
	v.parseHTML("saved-native-board", "/technical/whiteboards/owners", bytes.Replace(body, []byte("data-whiteboard-view"), []byte(`data-whiteboard-view data-whiteboard-historical="true"`), 1), true)
	if len(v.report.Issues) != 1 || !strings.Contains(v.report.Issues[0].Reference, "saved=1") {
		t.Fatal("saved selection silently substituted current element action", v.report)
	}
	q := url.Values{"target": {"urn:change-saga:test:component:store"}, "content_digest": {pin}, "relationship": {"edge"}}
	documentation := StaticRequest{Path: "/api/documentation", Representation: RepresentationInspector, Query: q}
	docKey, _ := documentation.Key()
	v = makeVerifier()
	v.entries[docKey] = StaticRequestEntry{Key: docKey, Request: documentation}
	v.parseHTML("native-bound-node", "/technical/erd/model", []byte(`<svg><g tabindex="0" data-binding="true" data-documentation-target="urn:change-saga:test:component:store" data-documentation-revision="`+pin+`" data-source-relationship="edge"></g></svg>`), true)
	if len(v.report.Issues) != 1 || !strings.Contains(v.report.Issues[0].Reference, "/api/diagram-annotation?") {
		t.Fatal("exact definition does not imply its lazy annotation strip exists", v.report)
	}
}

func TestStaticClosureDeprecationDetailRequiresExactRead(t *testing.T) {
	const pin = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	request, err := NativeStaticRequest(DeprecationReadRequest(DeprecationReadArgs{Deprecation: "legacy", ContentDigest: pin}))
	if err != nil {
		t.Fatal(err)
	}
	key, err := request.Key()
	if err != nil {
		t.Fatal(err)
	}
	url := request.Path + "?" + request.Query.Encode()
	body := []byte(`<div hidden><button data-deprecation-detail="` + strings.ReplaceAll(url, "&", "&amp;") + `">Read exact saved deprecation</button></div>`)
	v := &staticClosureVerifier{ctx: t.Context(), p: staticExportPublication{BasePath: "/published/"}, entries: map[string]StaticRequestEntry{}, files: map[string][]byte{}, external: map[string]bool{}}
	v.parseHTML("native-deprecation", "/deprecations", body, true)
	if len(v.report.Issues) != 1 || v.report.Issues[0].Reference != url {
		t.Fatal("literal deprecation detail was not required", v.report)
	}
	v.report = StaticClosureReport{}
	v.entries[key] = StaticRequestEntry{Key: key, Request: request}
	v.parseHTML("native-deprecation", "/deprecations", body, true)
	if len(v.report.Issues) != 0 || v.report.ParsedReads != 1 {
		t.Fatal("exact declared deprecation detail rejected", v.report)
	}
	v.report = StaticClosureReport{}
	v.parseHTML("native-deprecation", "/deprecations", bytes.ReplaceAll(body, []byte(strings.Repeat("a", 64)), []byte(strings.Repeat("b", 64))), true)
	if len(v.report.Issues) != 1 {
		t.Fatal("different deprecation pin silently substituted", v.report)
	}
}

func TestStaticClosureHistoryGuidanceKeepsOriginalInertLocator(t *testing.T) {
	f := savedHistoryFixture(t)
	output := closureExport(t, f.selection)
	p := closurePublication(t, output)
	commands := 0
	for _, entry := range p.Requests.Entries {
		if strings.Contains(entry.Request.Path, f.repo) || strings.Contains(entry.ObjectURL, f.repo) {
			t.Fatal("runtime lookup borrowed original source checkout")
		}
		if entry.Request.Path != "/api/history" {
			continue
		}
		doc, _ := html.Parse(bytes.NewReader(closureBody(t, output, entry)))
		var walk func(*html.Node)
		walk = func(n *html.Node) {
			if n.Type == html.ElementNode {
				for _, a := range n.Attr {
					if a.Key == "data-history-open" && closureText(n) != "" {
						command := closureText(n)
						commands++
						if !strings.Contains(command, f.root) {
							t.Fatalf("native inert history guidance lost original locator: %s", command)
						}
					}
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
		walk(doc)
	}
	if commands == 0 {
		t.Fatal("actual native history CLI guidance was not exercised")
	}
	if err := os.RemoveAll(f.repo); err != nil {
		t.Fatal(err)
	}
	report := closureVerify(t, output)
	if !report.Complete {
		t.Fatal(report)
	}
	t.Logf("verified%d original inert history commands after both roots removed", commands)
}

func closureClonePublication(t *testing.T, p staticExportPublication) staticExportPublication {
	t.Helper()
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var copy staticExportPublication
	if err = json.Unmarshal(data, &copy); err != nil {
		t.Fatal(err)
	}
	return copy
}
