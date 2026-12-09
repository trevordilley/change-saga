package server

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/diagram"
	"github.com/twentyideas/changesaga/internal/requirements"
)

func TestStaticClosureTechnicalNativeAliasParity(t *testing.T) {
	root, repo := technicalFixture(t)
	commitServerDocumentation(t, root)
	inventory, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	for _, selected := range []struct{ kind, id string }{{"system", "flags"}, {"component", "store"}, {"component", "reader"}} {
		pin, err := inventory.Find("urn:change-saga:test:" + selected.kind + ":" + selected.id).CurrentContentDigest()
		if err != nil {
			t.Fatal(err)
		}
		owner := &app{root: root, sourceDir: repo, template: serverTemplate(t)}
		handler := newMux(owner)
		for _, rep := range []Representation{RepresentationFull, RepresentationHXKeptShell, RepresentationHXReplacementShell, RepresentationCore} {
			var bodies [][]byte
			var headers []map[string][]string
			var statuses []int
			for _, digest := range []string{pin, strings.Replace(pin, "sha256:", "sha256-", 1)} {
				raw := "/technical/" + selected.kind + "/" + selected.id + "?" + url.Values{"content_digest": {digest}}.Encode()
				request := httptest.NewRequest("GET", raw, nil)
				request.SetPathValue("kind", selected.kind)
				request.SetPathValue("id", selected.id)
				if rep != RepresentationFull {
					request.Header.Set("HX-Request", "true")
					request.Header.Set("HX-Target", "page")
					request.Header.Set("X-Saga-Shell", "old")
				}
				if rep == RepresentationHXKeptShell {
					shell, err := owner.shell(request)
					if err != nil {
						t.Fatal(err)
					}
					request.Header.Set("X-Saga-Shell", shell.ShellVersion)
				}
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, request)
				if response.Code != 200 {
					t.Fatal(raw, response.Code, response.Body.String())
				}
				body := response.Body.Bytes()
				if rep == RepresentationCore {
					model := technicalNativeProjection(t, root, repo, TechnicalPageArgs{Kind: DirectoryTechnicalRecord, RecordKind: selected.kind, ID: selected.id, ContentDigest: digest})
					core, name, err := composePage(RepresentationCore, model)
					if err != nil {
						t.Fatal(err)
					}
					var buffer bytes.Buffer
					if err = serverTemplate(t).ExecuteTemplate(&buffer, name, core); err != nil {
						t.Fatal(err)
					}
					body = buffer.Bytes()
				}

				bodies = append(bodies, body)
				headers = append(headers, response.Header())
				statuses = append(statuses, response.Code)
			}
			if !bytes.Equal(bodies[0], bodies[1]) || !reflect.DeepEqual(headers[0], headers[1]) || statuses[0] != statuses[1] {
				t.Fatalf("native consumed pin alias differs in %s", rep)
			}
		}
	}
	// Identity semantics for selectors remain exact until lookup (not ownership).
	for _, rep := range []Representation{RepresentationFull, RepresentationHXKeptShell, RepresentationHXReplacementShell, RepresentationCore} {
		a := StaticRequest{Path: "/technical/whiteboards/architecture", Representation: rep, Query: url.Values{"focus": {"first"}}}
		b := a
		b.Query = url.Values{"focus": {"second"}}
		ka, _ := a.Key()
		kb, _ := b.Key()
		if ka == kb {
			t.Fatal("distinct owned focus selectors collapsed")
		}
	}
}

func TestStaticClosureTechnicalFocusExactOwnersAndFallback(t *testing.T) {
	root, repo := technicalFixture(t)
	board := diagram.Document{Version: 1, Width: 600, Height: 300, Elements: []diagram.Element{{ID: "first", Kind: "node", Shape: "rect", Style: "normal", Label: "First", Width: 180, Height: 100}, {ID: "second", Kind: "node", Shape: "rect", Style: "normal", Label: "Second", X: 250, Width: 180, Height: 100}}}
	if _, err := requirements.PublishWhiteboard(t.Context(), root, "test", "architecture", "", "", "Focus owners", board); err != nil {
		t.Fatal(err)
	}
	targets := requirements.DeprecationTargets{Root: root, SagaID: "test"}
	for _, element := range []string{"first", "second"} {
		pin, err := targets.Pin("urn:change-saga:test:whiteboard:architecture", element)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = requirements.AddDeprecation(root, "test", requirements.AddDeprecationInput{ID: element, DeprecationDefinition: requirements.DeprecationDefinition{Reason: "Keep exact focused native selection", Scope: "content", Target: pin}}); err != nil {
			t.Fatal(err)
		}
	}
	commitServerDocumentation(t, root)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/a.git")
	registry := NewStaticRouteRegistry()
	var exact []StaticRequest
	err := ReadSelectedSnapshot(t.Context(), technicalPreparedSelection(root), func(ctx context.Context, selected SelectedSnapshot) error {
		d, err := CaptureSelectedTechnicalPages(ctx, selected)
		if err != nil {
			return err
		}
		producer := d.PageProducer(PageShellData{SagaID: "test", SagaTitle: "Focus", ShellVersion: "selected"})
		return d.EnumerateReadSurfaces(ctx, selected.View, func(c CatalogSurface) error {
			args, ok := c.Request.CanonicalArgs.(TechnicalPageArgs)
			if !ok || args.ID != "architecture" {
				return nil
			}
			for _, r := range PageShellRepresentations(c.Request, PageStaticReadOnly) {
				spec, err := producer.DescribeSurface(ctx, selected.View, r)
				if err != nil {
					return err
				}
				if err = registry.Register(spec, producer); err != nil {
					return err
				}
				request, err := NativeStaticRequest(r)
				if err != nil {
					return err
				}
				if err = registry.Bind(request, r); err != nil {
					return err
				}
				if request.Representation == RepresentationFull {
					exact = append(exact, request)
				}
			}
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	focuses := map[string]bool{}
	for _, request := range exact {
		focuses[request.Query.Get("focus")] = true
		resolved, err := registry.Resolve(request)
		if err != nil {
			t.Fatal(err)
		}
		logical, _ := NativeStaticRequest(resolved)
		a, _ := request.Key()
		b, _ := logical.Key()
		if a != b {
			t.Fatal("exact focused owner did not win", a, b)
		}
	}
	if !focuses["first"] || !focuses["second"] || !focuses[""] {
		t.Fatal("real current+focused deprecation owners missing", focuses)
	}
	arbitrary := StaticRequest{Path: "/technical/whiteboards/architecture", Representation: RepresentationFull, Query: url.Values{"focus": {"browser-only"}}}
	resolved, err := registry.Resolve(arbitrary)
	if err != nil {
		t.Fatal(err)
	}
	logical, _ := NativeStaticRequest(resolved)
	if logical.Query.Get("focus") != "" || arbitrary.Query.Get("focus") != "browser-only" {
		t.Fatal("fallback changed original focus or selected a different exact owner")
	}
	owner := &app{root: root, sourceDir: repo, template: serverTemplate(t)}
	handler := newMux(owner)
	for _, rep := range []Representation{RepresentationFull, RepresentationHXKeptShell, RepresentationHXReplacementShell, RepresentationCore} {
		var previous []byte
		var previousHeaders http.Header
		for _, focus := range []string{"", "first", "second", "browser-only"} {
			request := httptest.NewRequest("GET", "/technical/whiteboards/architecture?focus="+focus, nil)
			request.SetPathValue("board", "architecture")
			if rep != RepresentationFull {
				request.Header.Set("HX-Request", "true")
				request.Header.Set("HX-Target", "page")
				request.Header.Set("X-Saga-Shell", "old")
			}
			if rep == RepresentationHXKeptShell {
				shell, err := owner.shell(request)
				if err != nil {
					t.Fatal(err)
				}
				request.Header.Set("X-Saga-Shell", shell.ShellVersion)
			}
			r := httptest.NewRecorder()
			handler.ServeHTTP(r, request)
			if r.Code != 200 {
				t.Fatal(r.Code)
			}
			body := r.Body.Bytes()
			if rep == RepresentationCore {
				model := technicalNativeProjection(t, root, repo, TechnicalPageArgs{Kind: DirectoryWhiteboardDetail, ID: "architecture", Focus: focus})
				core, name, err := composePage(rep, model)
				if err != nil {
					t.Fatal(err)
				}
				var b bytes.Buffer
				if err = serverTemplate(t).ExecuteTemplate(&b, name, core); err != nil {
					t.Fatal(err)
				}
				body = b.Bytes()
			}
			if previous != nil && (!bytes.Equal(previous, body) || !reflect.DeepEqual(previousHeaders, r.Header())) {
				t.Fatalf("native focus parity differs rep=%s focus=%s bodyEqual=%t headersBefore=%v headersAfter=%v firstBodyDifference=%s", rep, focus, bytes.Equal(previous, body), previousHeaders, r.Header(), staticAliasDifference(previous, body))
			}
			previous = body
			previousHeaders = r.Header()
		}
	}
	if os.Getenv("STATIC_DOCUMENT_PLAYWRIGHT_PACKAGE") != "" {
		output := closureOutput(t)
		_, err := ExportStatic(t.Context(), technicalPreparedSelection(root), StaticExportOptions{Output: output, BasePath: "/published/", CacheRoot: t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}
		if err = os.RemoveAll(repo); err != nil {
			t.Fatal(err)
		}
		if report, err := VerifyStaticExport(t.Context(), output); err != nil || !report.Complete {
			t.Fatalf("source-free technical publication: %v %+v", err, report)
		}
		evidence := os.Getenv("STATIC_CLOSURE_BROWSER_OUTPUT")
		if evidence == "" {
			evidence = t.TempDir()
		} else {
			evidence = filepath.Join(evidence, "technical")
		}
		if err = os.MkdirAll(evidence, 0700); err != nil {
			t.Fatal(err)
		}
		command := exec.CommandContext(t.Context(), "node", "staticclosure_technical_probe.mjs", output, evidence)
		log, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("actual static technical focus: %v\n%s", err, log)
		}
		t.Log(string(log))
	}

	for _, request := range []StaticRequest{{Path: "/api/whiteboard-element", Representation: RepresentationInspector, Query: url.Values{"focus": {"first"}}}, {Path: "/technical/unknown/a", Representation: RepresentationFull, Query: url.Values{"content_digest": {"sha256:" + strings.Repeat("a", 64)}}}} {
		if len(staticTechnicalPageFallbacks(request)) != 0 {
			t.Fatal("unproved fallback", request)
		}
	}
}

func staticAliasDifference(a, b []byte) string {
	limit := min(len(a), len(b))
	for i := 0; i < limit; i++ {
		if a[i] != b[i] {
			start := max(0, i-100)
			return string(a[start:min(len(a), i+150)]) + "\nVERSUS\n" + string(b[start:min(len(b), i+150)])
		}
	}
	return "same prefix"
}
