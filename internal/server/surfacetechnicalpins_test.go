package server

import (
	"bytes"
	"context"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

func TestPreparedTechnicalOwnsEveryNativeRevisionLink(t *testing.T) {
	root, repo, _ := dataModelFixture(t)
	serverGit(t, repo, "remote", "add", "origin", "https://example.test/a.git")
	commitServerDocumentation(t, root)
	inventory, err := requirements.LoadInventory(root, "test")
	if err != nil {
		t.Fatal(err)
	}
	type expectedPage struct {
		args TechnicalPageArgs
		href string
		body []byte
	}
	var expected []expectedPage
	shell := PageShellData{SagaID: "test", SagaTitle: "Assessments", ShellVersion: "owned"}
	native := newMux(&app{root: root, sourceDir: repo, template: serverTemplate(t)})
	for _, kind := range []string{requirements.KindERDOverlay, requirements.KindERD, requirements.KindDataEntity, "component", "system"} {
		for _, record := range inventory.Records {
			if record.Kind != kind {
				continue
			}
			for _, revision := range record.Revisions {
				pin := saga.DocumentationLink{Target: record.Target, Revision: requirements.ContentPin(record.Target, revision.ID)}
				href := technicalPinHref(pin, inventory)
				u, err := url.Parse(href)
				if err != nil || href == "" {
					t.Fatal("native revision link missing", pin, err)
				}
				rr := httptest.NewRecorder()
				native.ServeHTTP(rr, httptest.NewRequest("GET", href, nil))
				if rr.Code != 200 {
					t.Fatalf("native saved link %s: %d %s", href, rr.Code, rr.Body.String())
				}
				args := TechnicalPageArgs{Kind: DirectoryTechnicalRecord, RecordKind: kind, ID: record.Identity.ID, ContentDigest: u.Query().Get("content_digest")}
				model := technicalNativeProjection(t, root, repo, args)
				expectedShell := shell
				expectedShell.PageTitle = pageTitle(model)
				expectedShell.apply(model)
				view, name, err := composePage(RepresentationCore, model)
				if err != nil {
					t.Fatal(err)
				}
				var body bytes.Buffer
				if err := serverTemplate(t).ExecuteTemplate(&body, name, view); err != nil {
					t.Fatal(err)
				}
				expected = append(expected, expectedPage{args, href, bytes.Clone(body.Bytes())})
			}
		}
	}
	pages, _, _ := captureTechnicalTest(t, root)
	for _, page := range expected {
		if _, err := pages.Content(TechnicalPageRequest(page.args)); err != nil {
			t.Fatalf("actual native revision link has no captured owner: %s: %v", page.href, err)
		}
	}
	if err := os.RemoveAll(repo); err != nil {
		t.Fatal(err)
	}
	producer := pages.PageProducer(shell)
	for _, page := range expected {
		for _, request := range PageShellRepresentations(TechnicalPageRequest(page.args), PageStaticReadOnly) {
			if request.Representation != RepresentationCore {
				continue
			}
			spec, err := producer.DescribeSurface(context.Background(), CapturedViewContext{}, request)
			if err != nil {
				t.Fatal(err)
			}
			ready, err := (SurfacePreparer{Producer: producer}).PrepareSurface(t.Context(), spec)
			if err != nil || !bytes.Equal(ready.Body, page.body) {
				i := 0
				for i < min(len(ready.Body), len(page.body)) && ready.Body[i] == page.body[i] {
					i++
				}
				t.Logf("first difference at %d: captured=%q native=%q", i, ready.Body[max(0, i-80):min(len(ready.Body), i+200)], page.body[max(0, i-80):min(len(page.body), i+200)])
				t.Fatalf("saved native page differs after source removal: %s: %v", page.href, err)
			}
		}
	}
	missing := expected[0].args
	missing.ContentDigest = "sha256:" + strings.Repeat("0", 64)
	if _, err := pages.Content(TechnicalPageRequest(missing)); err == nil {
		t.Fatal("uncaptured saved revision substituted current content")
	}
	t.Logf("captured and rendered %d exact native revision links after source removal", len(expected))
}
