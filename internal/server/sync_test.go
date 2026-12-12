package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/artifactcache"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

func artifactHome(t *testing.T, s *artifactcache.Store, context fragmentcache.ContextKey) (SharedHostedReadyReceipt, StaticRequestEntry) {
	t.Helper()
	for _, r := range s.Records() {
		if !bytes.Contains([]byte(r.Key), []byte("/routes/")) {
			continue
		}
		b, _, e := s.Read(r.Key)
		if e != nil {
			t.Fatal(e)
		}
		var receipt SharedHostedReadyReceipt
		if json.Unmarshal(b, &receipt) != nil || receipt.Context != context || receipt.Key != "native-full /" {
			continue
		}
		for _, entry := range receipt.Entries {
			if entry.Key == receipt.Key {
				return receipt, entry
			}
		}
	}
	t.Fatal("native HOME Ready receipt not published")
	return SharedHostedReadyReceipt{}, StaticRequestEntry{}
}
func TestSyncPortableArtifactResumeAcrossCheckoutAndInspect(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	commit := strings.TrimSpace(serverGit(t, a.sourceDir, "rev-parse", "HEAD"))
	artifact := t.TempDir()
	options := SyncOptions{SagaRoot: a.root, Repository: a.sourceDir, Commit: commit, RepositoryID: "example.test/portable", Output: artifact, Duration: 30 * time.Second, MaxPasses: 1}
	report, e := Sync(t.Context(), options, io.Discard)
	if e != nil {
		t.Fatal(e)
	}
	if report.Passes != 1 || report.Progress.Context == "" {
		t.Fatal(report)
	}
	var live struct {
		Commit string `json:"commit"`
		State  string `json:"state"`
		Pass   int    `json:"pass"`
	}
	liveBytes, err := os.ReadFile(filepath.Join(artifact, "progress.json"))
	if err != nil || json.Unmarshal(liveBytes, &live) != nil || live.Commit != commit || live.State != report.State || live.Pass != report.Passes {
		t.Fatalf("terminal progress differs from native preparation: %s, %v", liveBytes, err)
	}
	s, e := artifactcache.OpenManifest(artifact)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Verify(t.Context()); e != nil {
		t.Fatal(e)
	}
	_, home := artifactHome(t, s, report.Progress.Context)
	recorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(recorder, httptest.NewRequest("GET", home.ObjectURL, nil))
	if recorder.Code != 200 || fragmentcache.DigestOutput(recorder.Body.Bytes()) != home.Descriptor.Output {
		t.Fatal("inspection does not serve exact prepared native bytes")
	}
	// A distinct checkout and empty native cache reuse portable records through
	// the existing expected-input SharedReader, not through copied local paths.
	clone := filepath.Join(t.TempDir(), "different-checkout")
	serverGit(t, a.sourceDir, "clone", "--quiet", "--no-local", a.sourceDir, clone)
	serverGit(t, clone, "remote", "set-url", "origin", "https://example.test/app.git")
	t.Setenv(fragmentcache.DirEnv, t.TempDir())
	options.Repository = clone
	options.SagaRoot = filepath.Join(clone, filepath.Base(a.root))
	again, e := Sync(t.Context(), options, io.Discard)
	if e != nil {
		t.Fatal(e)
	}
	if again.Progress.Context != report.Progress.Context {
		t.Fatalf("checkout path changed portable context: %s != %s", again.Progress.Context, report.Progress.Context)
	}
	reopened, e := artifactcache.OpenManifest(artifact)
	if e != nil {
		t.Fatal(e)
	}
	_, second := artifactHome(t, reopened, again.Progress.Context)
	if second.ExpectedInput != home.ExpectedInput || second.Descriptor.Output != home.Descriptor.Output {
		t.Fatal("portable artifact changed native HOME identity")
	}
}
func TestSyncBudgetProducesHonestPartialBundle(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	artifact := t.TempDir()
	commit := strings.TrimSpace(serverGit(t, a.sourceDir, "rev-parse", "HEAD"))
	report, e := Sync(t.Context(), SyncOptions{SagaRoot: a.root, Repository: a.sourceDir, Commit: commit, RepositoryID: "example.test/partial", Output: artifact, Duration: time.Nanosecond}, io.Discard)
	if e != nil {
		t.Fatal(e)
	}
	if report.Complete || report.State != "partial" {
		t.Fatal(report)
	}
	s, e := artifactcache.OpenManifest(artifact)
	if e != nil {
		t.Fatal(e)
	}
	var recorded SyncReport
	if json.Unmarshal(s.Report(), &recorded) != nil || recorded.Complete {
		t.Fatal("partial artifact claimed completion")
	}
}

func TestSyncRejectsSymlinkedAuthoredOutput(t *testing.T) {
	a, _, _ := watchNarrativeFixture(t)
	link := filepath.Join(t.TempDir(), "authoring-alias")
	if err := os.Symlink(a.root, link); err != nil {
		t.Skip(err)
	}
	output := filepath.Join(link, "generated")
	_, err := Sync(t.Context(), SyncOptions{SagaRoot: a.root, Repository: a.sourceDir, Commit: strings.TrimSpace(serverGit(t, a.sourceDir, "rev-parse", "HEAD")), RepositoryID: "example.test/guard", Output: output, Duration: time.Nanosecond}, io.Discard)
	if err == nil {
		t.Fatal("artifact written through an alias into authored Saga")
	}
	if _, err := os.Stat(filepath.Join(output, "manifest.json")); !os.IsNotExist(err) {
		t.Fatal("authored Saga received generated artifact metadata")
	}
}
