package artifactcache

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

func TestArtifactRecordsResumeVerifyAndPreservePublicationOrder(t *testing.T) {
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	options := fragmentcache.SharedOptions{UploadBucket: "artifact-test"}
	for _, key := range []string{"objects/sha256:first", "hosted/view/routes/ready.json", "hosted/view/index.html"} {
		r, e := fragmentcache.NewSharedPublishRecord(key, "text/plain", []byte(key))
		if e != nil {
			t.Fatal(e)
		}
		if e = r.Publish(ctx, options, s); e != nil {
			t.Fatal(e)
		}
	}
	if e = s.Save(map[string]any{"complete": false}, nil); e != nil {
		t.Fatal(e)
	}
	reopened, e := OpenManifest(s.Root())
	if e != nil {
		t.Fatal(e)
	}
	if e = reopened.Verify(ctx); e != nil {
		t.Fatal(e)
	}
	if python, err := exec.LookPath("python3"); err == nil {
		result, err := exec.Command(python, filepath.Join(s.Root(), "inspect_saga.py"), "--verify").CombinedOutput()
		if err != nil {
			t.Fatalf("bundled Python inspector: %v: %s", err, result)
		}
	}
	records := reopened.Records()
	if len(records) != 3 || records[0].Key != "objects/sha256:first" || records[2].Key != "hosted/view/index.html" {
		t.Fatal(records)
	}
	// Same portable directory can be copied to a differently named location.
	copyDir := t.TempDir()
	for _, dir := range []string{"blobs", "records"} {
		if e = os.Mkdir(filepath.Join(copyDir, dir), 0700); e != nil {
			t.Fatal(e)
		}
		entries, _ := os.ReadDir(filepath.Join(s.Root(), dir))
		for _, f := range entries {
			b, _ := os.ReadFile(filepath.Join(s.Root(), dir, f.Name()))
			if e = os.WriteFile(filepath.Join(copyDir, dir, f.Name()), b, 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
	b, _ := os.ReadFile(filepath.Join(s.Root(), "manifest.json"))
	_ = os.WriteFile(filepath.Join(copyDir, "manifest.json"), b, 0600)
	copied, e := OpenManifest(copyDir)
	if e != nil {
		t.Fatal(e)
	}
	if e = copied.Verify(ctx); e != nil {
		t.Fatal(e)
	}
	same, _ := fragmentcache.NewSharedPublishRecord(records[0].Key, "text/plain", []byte(records[0].Key))
	if e = same.Publish(ctx, options, copied); e != nil {
		t.Fatal(e)
	}
	conflict, _ := fragmentcache.NewSharedPublishRecord(records[0].Key, "text/plain", []byte("different"))
	if e = conflict.Publish(ctx, options, copied); e == nil {
		t.Fatal("overwrote immutable artifact")
	}
	r := httptest.NewRecorder()
	copied.Handler().ServeHTTP(r, httptest.NewRequest(http.MethodGet, "http://localhost/hosted/view/index.html", nil))
	if r.Code != 200 || r.Body.String() != "hosted/view/index.html" {
		t.Fatal(r)
	}
}

func TestArtifactLargeLegacyManifestReopensAndCompacts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "manifest.json")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteString(`{"version":1,"report":{},"records":[]}`)
	if err != nil {
		t.Fatal(err)
	}
	padding := bytes.Repeat([]byte(" "), 1<<20)
	for range 65 {
		if _, err = f.Write(padding); err != nil {
			t.Fatal(err)
		}
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := OpenManifest(dir)
	if err != nil {
		t.Fatal("previously emitted large manifest cannot resume", err)
	}
	if err = s.Save(map[string]bool{"complete": false}, nil); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() > 1<<20 {
		t.Fatal("manifest was not compacted", info, err)
	}
	if _, err = OpenManifest(dir); err != nil {
		t.Fatal(err)
	}
}

func TestArtifactRejectsOversizedManifestBeforeReading(t *testing.T) {
	path := filepath.Join(t.TempDir(), "manifest.json")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.Truncate(maxManifestBytes + 1); err != nil {
		t.Fatal(err)
	}
	f.Close()
	_, err = OpenManifest(filepath.Dir(path))
	if err == nil || !strings.Contains(err.Error(), "manifest exceeds") {
		t.Fatal(err)
	}
}

func TestArtifactDirectoryRoutesInBothInspectors(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"hosted/view/index.html", "hosted/view/technical/index.html"} {
		if err = s.put(key, "text/html", []byte(key)); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.Save(map[string]any{}, nil); err != nil {
		t.Fatal(err)
	}
	check := func(base string) {
		t.Helper()
		for path, body := range map[string]string{"/hosted/view/": "hosted/view/index.html", "/hosted/view/technical": "hosted/view/technical/index.html", "/hosted/view/technical/": "hosted/view/technical/index.html", "/hosted/view/unpublished": ""} {
			client := http.Client{Timeout: 3 * time.Second}
			r, err := client.Get(base + path)
			if err != nil {
				t.Fatal(err)
			}
			b, err := io.ReadAll(r.Body)
			r.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			if body == "" {
				if r.StatusCode != 404 {
					t.Fatal("missing route substituted", r.StatusCode)
				}
				continue
			}
			if r.StatusCode != 200 || string(b) != body {
				t.Fatalf("%s: %d %q", path, r.StatusCode, b)
			}
		}
	}
	server := httptest.NewServer(s.Handler())
	defer server.Close()
	check(server.URL)
	if python, err := exec.LookPath("python3"); err == nil {
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, python, filepath.Join(s.Root(), "inspect_saga.py"), "--port", "0")
		pipe, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err = cmd.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() { cancel(); _ = cmd.Wait() }()
		scan := bufio.NewScanner(pipe)
		if !scan.Scan() {
			t.Fatal("Python inspector did not start", scan.Err())
		}
		var addr string
		if _, err = fmt.Sscanf(scan.Text(), "Artifact inspection: %s", &addr); err != nil {
			t.Fatal(scan.Text(), err)
		}
		check(strings.TrimSuffix(addr, "/"))
	}
}
func TestArtifactDetectsCorruptionAndRejectsEscapingRecords(t *testing.T) {
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	if e = s.put("hosted/a", "text/html", []byte("hello")); e != nil {
		t.Fatal(e)
	}
	if e = s.Save(map[string]bool{"complete": true}, nil); e != nil {
		t.Fatal(e)
	}
	record := s.Records()[0]
	if e = os.WriteFile(filepath.Join(s.Root(), "blobs", record.SHA256), []byte("wrong"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = s.Verify(t.Context()); e == nil {
		t.Fatal("corrupt bytes verified")
	}
	for _, key := range []string{"../escape", "/absolute", "a/../b", "a\\b"} {
		if e = s.put(key, "text/plain", nil); e == nil {
			t.Fatal(key)
		}
	}
	// A transport lookup never leaves this artifact or follows a live URL.
	request := httptest.NewRequest("GET", "https://example.test/hosted/a", nil)
	if _, e = s.RoundTrip(request); e == nil {
		t.Fatal("foreign origin accepted")
	}
	request = httptest.NewRequest("GET", "https://artifact.invalid/missing", nil)
	response, e := s.RoundTrip(request)
	if e != nil || response.StatusCode != 404 {
		t.Fatal(response, e)
	}
	defer response.Body.Close()
	_, _ = io.ReadAll(response.Body)
}

func TestArtifactMigratesLegacyInspectorWithoutShadowingPython(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := os.ReadFile("testdata/legacy_inspector.txt")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(s.Root(), "inspect.py"), legacy, 0600); err != nil {
		t.Fatal(err)
	}
	if err = s.Save(map[string]bool{"complete": false}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(s.Root(), "inspect.py")); !os.IsNotExist(err) {
		t.Fatal("legacy helper still shadows Python inspect")
	}
	if python, err := exec.LookPath("python3"); err == nil {
		if output, err := exec.Command(python, filepath.Join(s.Root(), "inspect_saga.py"), "--verify").CombinedOutput(); err != nil {
			t.Fatalf("migrated helper: %v: %s", err, output)
		}
	}
}

func TestArtifactInspectorServesFontsToOpaqueFrames(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = s.put("hosted/fonts/example.ttf", "font/ttf", []byte("font")); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("GET", "http://localhost/hosted/fonts/example.ttf", nil)
	request.Header.Set("Origin", "null")
	response := httptest.NewRecorder()
	s.Handler().ServeHTTP(response, request)
	if response.Code != 200 || response.Header().Get("Access-Control-Allow-Origin") != "null" || response.Body.String() != "font" {
		t.Fatal("sandboxed frame cannot load native font", response)
	}
	request.Header.Set("Origin", "https://other.example")
	response = httptest.NewRecorder()
	s.Handler().ServeHTTP(response, request)
	if response.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("unexpected foreign-origin inspection access")
	}

}
