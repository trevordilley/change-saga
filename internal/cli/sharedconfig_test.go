package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
)

func parseSharedConfig(t *testing.T, args []string) fragmentcache.SharedOptions {
	t.Helper()
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	value := registerSharedConfigFlags(flags)
	if err := flags.Parse(args); err != nil {
		t.Fatal(err)
	}
	got, err := effectiveSharedConfig(*value)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestSharedConfigCLIParsing(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want fragmentcache.SharedOptions
	}{
		{"local", nil, fragmentcache.SharedOptions{ReadTimeout: 250 * time.Millisecond}},
		{"read only", []string{"--shared-read-base", "https://CDN.example.com/project"}, fragmentcache.SharedOptions{ReadBase: "https://cdn.example.com/project/", ReadTimeout: 250 * time.Millisecond}},
		{"upload only", []string{"--shared-upload-bucket", "test-bucket", "--shared-upload-prefix", "project/views/", "--shared-upload-region", "us-west-2"}, fragmentcache.SharedOptions{UploadBucket: "test-bucket", UploadPrefix: "project/views", UploadRegion: "us-west-2", ReadTimeout: 250 * time.Millisecond}},
		{"independent", []string{"--shared-read-base", "https://cdn.example.com/read", "--shared-upload-bucket", "separate-bucket", "--shared-upload-prefix", "writes", "--shared-read-timeout", "75ms"}, fragmentcache.SharedOptions{ReadBase: "https://cdn.example.com/read/", UploadBucket: "separate-bucket", UploadPrefix: "writes", ReadTimeout: 75 * time.Millisecond}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseSharedConfig(t, tc.args); got != tc.want {
				t.Fatalf("got %#v; want %#v", got, tc.want)
			}
		})
	}
	query := flag.NewFlagSet("query", flag.ContinueOnError)
	query.SetOutput(io.Discard)
	registerOpenFlags(query)
	if query.Lookup("shared-read-base") != nil {
		t.Fatal("shared flags leaked into common query flags")
	}
}

func TestSharedConfigCLIRejectsInvalidBeforeStartup(t *testing.T) {
	for _, args := range [][]string{
		{"--shared-read-timeout", "0"}, {"--shared-read-timeout", "-1ms"}, {"--shared-read-timeout", "later"},
		{"--shared-read-base", "http://cdn.example.com"}, {"--shared-read-base", "https://user:secret@cdn.example.com"},
		{"--shared-upload-prefix", "orphan"}, {"--shared-upload-bucket", "bad/bucket"},
		{"--shared-upload-bucket", "test-bucket", "--shared-upload-prefix", "../unsafe"},
	} {
		for _, open := range []bool{false, true} {
			var out bytes.Buffer
			err := Serve(context.Background(), append(append([]string{}, args...), "/missing-saga"), &out, open)
			if err == nil || strings.Contains(err.Error(), "stat ") {
				t.Fatalf("did not reject config before startup: %v: %v", args, err)
			}
			if strings.Contains(out.String()+err.Error(), "user:secret") {
				t.Fatal("invalid URL credentials escaped into diagnostic")
			}
		}
	}
}

func TestSharedConfigDetachedArgsAndMatching(t *testing.T) {
	shared := parseSharedConfig(t, []string{"--shared-read-base", "https://cdn.example.com/read", "--shared-upload-bucket", "test-bucket", "--shared-upload-prefix", "write/", "--shared-upload-region", "us-west-2", "--shared-read-timeout", "90ms"})
	rng := gitdiff.Range{Against: "main", Head: "topic"}
	args := detachedServerArgs("/saga", "/repo", rng, shared, "127.0.0.1:0")
	if args[0] != "serve" || args[len(args)-1] != "/saga" {
		t.Fatalf("child args = %q", args)
	}
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr, repo := flags.String("addr", "", ""), flags.String("repo", "", "")
	opening := registerOpenFlags(flags)
	child := registerSharedConfigFlags(flags)
	if err := flags.Parse(args[1:]); err != nil {
		t.Fatal(err)
	}
	effective, err := effectiveSharedConfig(*child)
	if err != nil || effective != shared || opening.rng() != rng || *addr != "127.0.0.1:0" || *repo != "/repo" {
		t.Fatalf("child lost options: %#v, %v, %q", effective, err, args)
	}
	state := detachedServerState{Against: rng.Against, Head: rng.HeadRevision(), Shared: shared}
	if !detachedOpeningMatches(state, rng, shared) {
		t.Fatal("identical options must reuse")
	}
	for _, change := range []func(*fragmentcache.SharedOptions){
		func(v *fragmentcache.SharedOptions) { v.ReadBase = "https://other.example.com/" },
		func(v *fragmentcache.SharedOptions) { v.UploadBucket = "another-bucket" },
		func(v *fragmentcache.SharedOptions) { v.UploadPrefix = "another-prefix" },
		func(v *fragmentcache.SharedOptions) { v.UploadRegion = "eu-west-1" },
		func(v *fragmentcache.SharedOptions) { v.ReadTimeout = time.Second },
	} {
		changed := shared
		change(&changed)
		if detachedOpeningMatches(state, rng, changed) {
			t.Fatalf("changed settings must replace: %#v", changed)
		}
	}
	local := parseSharedConfig(t, nil)
	if !detachedOpeningMatches(detachedServerState{Head: "HEAD"}, gitdiff.Range{}, local) {
		t.Fatal("old local state must match effective defaults")
	}
}

func TestSharedConfigManagedReadinessAndStatusWithoutAWS(t *testing.T) {
	var remoteCalls atomic.Int32
	trap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		remoteCalls.Add(1)
		http.Error(w, "AWS must remain lazy", 500)
	}))
	defer trap.Close()
	// If accidentally loaded, fake malformed config must fail without reading
	// anything in the user's AWS directory or contacting a real cloud endpoint.
	dir := t.TempDir()
	badConfig := filepath.Join(dir, "bad-config")
	if err := os.WriteFile(badConfig, []byte("[malformed\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AWS_CONFIG_FILE", badConfig)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", badConfig)
	t.Setenv("AWS_PROFILE", "nonexistent-test-profile")
	for _, key := range []string{"AWS_ACCESS_KEY_ID", "AWS_ACCESS_KEY", "AWS_SECRET_ACCESS_KEY", "AWS_SECRET_KEY", "AWS_SESSION_TOKEN", "AWS_WEB_IDENTITY_TOKEN_FILE", "AWS_ROLE_ARN", "AWS_REGION", "AWS_DEFAULT_REGION", "AWS_CONTAINER_CREDENTIALS_RELATIVE_URI"} {
		t.Setenv(key, "")
	}
	t.Setenv("AWS_CONTAINER_CREDENTIALS_FULL_URI", trap.URL)
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	t.Setenv("CHANGE_SAGA_RUNTIME_DIR", t.TempDir())
	for _, tc := range []struct {
		name  string
		flags []string
		open  bool
	}{
		{"local", nil, false},
		{"read only", []string{"--shared-read-base", "https://cdn.invalid/project"}, false},
		{"upload without region or credentials", []string{"--shared-upload-bucket", "test-bucket", "--shared-upload-prefix", "write"}, false},
		{"open read only", []string{"--detach=false", "--shared-read-base", "https://cdn.invalid/project"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := newAuthoredSaga(t)
			statePath, err := detachedStatePath(root)
			if err != nil {
				t.Fatal(err)
			}
			t.Setenv(runtimeStateEnv, statePath)
			t.Setenv(runtimeTokenEnv, "test-private-token")
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			done := make(chan error, 1)
			go func() {
				done <- Serve(ctx, append(append([]string{"--addr", "127.0.0.1:0", "--open=false"}, tc.flags...), root), io.Discard, tc.open)
			}()
			defer func() {
				cancel()
				select {
				case err := <-done:
					if err != nil {
						t.Errorf("server exit: %v", err)
					}
				case <-time.After(3 * time.Second):
					t.Error("server did not stop/join")
				}
			}()
			var state detachedServerState
			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				state, err = readDetachedState(statePath)
				if err == nil && detachedServerActive(ctx, state) {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if err != nil || !detachedServerActive(ctx, state) {
				t.Fatalf("local/read-only readiness blocked: %v", err)
			}
			if state.Shared.ReadTimeout != 250*time.Millisecond {
				t.Fatalf("missing effective default: %#v", state.Shared)
			}
			private, err := os.ReadFile(statePath)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(private, []byte(`"shared"`)) {
				t.Fatal("private state omitted shared config")
			}
			var status bytes.Buffer
			if err := manageDetachedServers(ctx, "status", []string{"--json", root}, &status); err != nil {
				t.Fatal(err)
			}
			var public []detachedServerPublicState
			if err := json.Unmarshal(status.Bytes(), &public); err != nil || len(public) != 1 || public[0].Shared != state.Shared {
				t.Fatalf("public shared state mismatch: %s (%v)", &status, err)
			}
			for _, secret := range []string{"test-private-token", "shutdown_token", "AWS_", "nonexistent-test-profile"} {
				if bytes.Contains(status.Bytes(), []byte(secret)) {
					t.Fatalf("public state exposed %q", secret)
				}
			}
		})
	}
	if remoteCalls.Load() != 0 {
		t.Fatalf("startup contacted AWS %d times", remoteCalls.Load())
	}
}
