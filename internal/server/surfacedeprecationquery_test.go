package server

import (
	"context"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/requirements"
)

func TestPreparedDeprecationStaticQueryRejectsUnknownKeys(t *testing.T) {
	for _, q := range []url.Values{{"target": {"a"}, "unknown": {"x"}}, {"target": {"a"}, "compact": {"1"}, "unknown": {"x"}}} {
		if _, e := DeprecationReadRequestFromQuery(q); e == nil {
			t.Fatal("static route admitted unknown semantic key")
		}
		if _, e := DeprecationReadRequest(DeprecationReadArgsFromQuery(q)).canonical(); e == nil {
			t.Fatal("legacy factory silently discarded unknown semantic key")
		}
	}
}

func TestPreparedDeprecationNativeRepeatEchoAndLiteralForms(t *testing.T) {
	root, repo, head, target := deprecationReadFixture(t)
	digest := currentServerBoardPin(t, root, "systems")
	var queries []url.Values
	var selections []DeprecationReadArgs
	for _, code := range []bool{false, true} {
		for _, compact := range []string{"", "0", "1"} {
			for _, children := range []string{"", "0", "1"} {
				q := url.Values{"target": {target, "urn:change-saga:test:whiteboard:other"}, "ref": {"", head + ":kinds.go"}, "file": {"", "ignored.go"}, "content_digest": {digest, "unused-second-digest"}, "deprecation": {"content", "code"}, "children": {children, "1"}, "compact": {compact, "1"}}
				if code {
					q["ref"] = []string{head + ":kinds.go", head + ":other.go"}
					q["file"] = []string{"ignored.go", "tail.go"}
				}
				r, e := DeprecationReadRequestFromQuery(q)
				if e != nil {
					t.Fatal(e)
				}
				queries = append(queries, q)
				selections = append(selections, r.CanonicalArgs.(DeprecationReadArgs))
			}
		}
	}
	var dataset *DeprecationReadDataset
	e := ReadSelectedSnapshot(context.Background(), deprecationSelection(root, head), func(ctx context.Context, s SelectedSnapshot) error {
		var e error
		dataset, e = CaptureSelectedDeprecationReads(ctx, s, mustSelectedDocument(t, s.SagaRoot), selections)
		return e
	})
	if e != nil {
		t.Fatal(e)
	}
	native := &app{root: root, sourceDir: repo, template: serverTemplate(t)}
	for n, q := range queries {
		request, e := DeprecationReadRequestFromQuery(q)
		if e != nil {
			t.Fatal(e)
		}
		spec, e := dataset.DescribeSurface(context.Background(), CapturedViewContext{}, request)
		if e != nil {
			t.Fatal(e)
		}
		ready, e := (SurfacePreparer{Producer: dataset}).PrepareSurface(context.Background(), spec)
		if e != nil {
			t.Fatal(e)
		}
		assertNativeDeprecationResponse(t, ready.SurfaceResponse, nativeDeprecationResponse(t, native, selections[n]))
		if q.Get("compact") == "1" {
			text := string(ready.Body)
			// Encode preserves each admitted repeated sequence in the native detail URL.
			for _, want := range []string{"children=" + url.QueryEscape(q.Get("children")) + "&amp;children=1", strings.ReplaceAll(url.Values{"file": q["file"]}.Encode(), "&", "&amp;"), strings.ReplaceAll(url.Values{"ref": q["ref"]}.Encode(), "&", "&amp;"), "target=" + url.QueryEscape(target) + "&amp;target=" + url.QueryEscape("urn:change-saga:test:whiteboard:other")} {
				if !strings.Contains(text, want) {
					t.Fatalf("native repeated/literal echo missing %s: %s", want, text)
				}
			}
			if strings.Contains(text, "compact=") || strings.Contains(text, "deprecation=content") {
				t.Fatal("native compact/ID link replacement changed")
			}
		}
	}
}

func TestPreparedDeprecationExactLFCRUnicodeCodeFilenames(t *testing.T) {
	for _, test := range []struct {
		label, name string
		provisional bool
	}{{"LF", "line\nfeed.go", true}, {"CR", "carriage\rreturn.go", true}, {"Unicode", "café/队列.go", false}} {
		t.Run(test.label, func(t *testing.T) {
			root, repo, _, target := deprecationReadFixture(t)
			source := []byte("package exact\n\nvar Value = \"preserve bytes\"\n")
			writeServerFile(t, filepath.Join(repo, test.name), string(source))
			serverGit(t, repo, "add", "--", test.name)
			serverGit(t, repo, "commit", "-m", "Exact native filename")
			sourceCommit := strings.TrimSpace(serverGit(t, repo, "rev-parse", "HEAD"))
			reference := coderef.Reference{Commit: sourceCommit, Path: test.name, Digest: coderef.DigestBytes(source)}
			targets := requirements.DeprecationTargets{Root: root, SagaID: "test"}
			pin, e := targets.Pin(target, "")
			if e != nil {
				t.Fatal(e)
			}
			if _, e = requirements.AddDeprecation(root, "test", requirements.AddDeprecationInput{ID: "exact-name", RevisionID: "r1", EventID: "active", DeprecationDefinition: requirements.DeprecationDefinition{Scope: "code", Reason: "Exact code filename", Target: pin, Code: []coderef.Reference{reference}}}); e != nil {
				t.Fatal(e)
			}
			head := commitServerDocumentation(t, root)
			original, e := coderesolve.New(context.Background(), repo)
			if e != nil {
				t.Fatal(e)
			}
			defer original.Close()
			nativeResolution := original.Resolve(context.Background(), reference, head)
			if nativeResolution.Provisional != test.provisional {
				t.Fatalf("native eligibility changed for %q: %+v", test.name, nativeResolution)
			}
			var requests []SurfaceRequest
			var selections []DeprecationReadArgs
			for _, compact := range []bool{false, true} {
				for _, parameter := range []string{"ref", "file"} {
					q := url.Values{}
					if parameter == "ref" {
						q.Set("ref", head+":"+test.name)
					} else {
						q.Set("file", test.name)
					}
					if compact {
						q.Set("compact", "1")
					}
					request, e := DeprecationReadRequestFromQuery(q)
					if e != nil {
						t.Fatal(e)
					}
					args := request.CanonicalArgs.(DeprecationReadArgs)
					if args.File != test.name && args.Reference != head+":"+test.name {
						t.Fatal("exact filename was trimmed or normalized")
					}
					requests = append(requests, request)
					selections = append(selections, args)
				}
			}
			var dataset *DeprecationReadDataset
			e = ReadSelectedSnapshot(context.Background(), deprecationSelection(root, head), func(ctx context.Context, s SelectedSnapshot) error {
				resolver, _, close, e := (PinnedCodeSurfaceProducer{SourceRoot: s.SourceRoot}).codeContext(ctx, s.View)
				if e != nil {
					return e
				}
				defer close()
				selectedResolution := resolver.Resolve(ctx, reference, head)
				if selectedResolution.Provisional != nativeResolution.Provisional || selectedResolution.State != nativeResolution.State || selectedResolution.Location != nativeResolution.Location || selectedResolution.Reason != nativeResolution.Reason {
					return fmt.Errorf("selected filename facts differ from original native resolver")
				}
				dataset, e = CaptureSelectedDeprecationReads(ctx, s, mustSelectedDocument(t, s.SagaRoot), selections)
				if test.provisional {
					// The native line-delimited cat-file reader cannot resolve these object
					// names. Preserve its exact facts and refuse durable eligibility; do not
					// invent a second loader or publish a provisional diagnostic as success.
					if e == nil || dataset != nil {
						return fmt.Errorf("native provisional filename produced durable inputs")
					}
					if !strings.Contains(e.Error(), "provisional") {
						return e
					}
					return nil
				}
				return e
			})
			if e != nil {
				t.Fatal(e)
			}
			native := &app{root: root, sourceDir: repo, rng: gitdiff.Range{Head: head}, template: serverTemplate(t)}
			for _, request := range requests {
				expected := nativeDeprecationResponse(t, native, request.CanonicalArgs.(DeprecationReadArgs))
				if expected.Code != 200 || !strings.Contains(expected.Body.String(), "Exact code filename") {
					t.Fatal("native exact filename annotation disappeared")
				}
				if test.provisional {
					continue
				}
				spec, e := dataset.DescribeSurface(context.Background(), CapturedViewContext{}, request)
				if e != nil {
					t.Fatal(e)
				}
				ready, e := (SurfacePreparer{Producer: dataset}).PrepareSurface(context.Background(), spec)
				if e != nil {
					t.Fatal(e)
				}
				assertNativeDeprecationResponse(t, ready.SurfaceResponse, expected)
			}
		})
	}
}
