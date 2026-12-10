package fragmentcache

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
)

func TestSharedConfigBackgroundFactoryLazy(t *testing.T) {
	calls := 0
	load := func(context.Context, ...func(*config.LoadOptions) error) (aws.Config, error) {
		calls++
		return aws.Config{}, nil
	}
	if _, err := NormalizeSharedOptions(SharedOptions{ReadBase: "https://cdn.example.com/project"}); err != nil {
		t.Fatal(err)
	}
	for _, options := range []SharedOptions{{}, {ReadBase: "https://cdn.example.com/project"}} {
		if _, err := newBackgroundS3Client(context.Background(), options, load); !errors.Is(err, ErrSharedUploadDisabled) {
			t.Fatal(err)
		}
	}
	upload := SharedOptions{UploadBucket: "test-bucket"}
	if _, err := newBackgroundS3Client(context.Background(), upload, load); !errors.Is(err, ErrSharedUploadContext) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := newBackgroundS3Client(ctx, upload, load); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("loaded AWS configuration %d times before background work", calls)
	}
}

func TestSharedConfigBackgroundErrors(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	for _, tc := range []struct {
		name          string
		cfg           aws.Config
		loadErr, want error
	}{
		{"config", aws.Config{}, fmt.Errorf("provider secret must not escape"), ErrSharedUploadConfig},
		{"region", aws.Config{}, nil, ErrSharedUploadRegion},
		{"invalid profile region", aws.Config{Region: "invalid region"}, nil, ErrSharedUploadRegion},
		{"credentials absent", aws.Config{Region: "us-west-2"}, nil, ErrSharedUploadCredentials},
		{"credentials empty", aws.Config{Region: "us-west-2", Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) { return aws.Credentials{}, nil })}, nil, ErrSharedUploadCredentials},
		{"credentials failure", aws.Config{Region: "us-west-2", Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{}, fmt.Errorf("provider secret must not escape")
		})}, nil, ErrSharedUploadCredentials},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := newBackgroundS3Client(ctx, SharedOptions{UploadBucket: "test-bucket"}, func(context.Context, ...func(*config.LoadOptions) error) (aws.Config, error) {
				return tc.cfg, tc.loadErr
			})
			if !errors.Is(err, tc.want) || strings.Contains(err.Error(), "secret") {
				t.Fatalf("got %v; want %v", err, tc.want)
			}
		})
	}
}

func TestSharedConfigBackgroundValidatesBeforeDiscovery(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	load := func(context.Context, ...func(*config.LoadOptions) error) (aws.Config, error) {
		calls++
		return aws.Config{}, nil
	}
	for _, options := range []SharedOptions{
		{UploadBucket: "invalid/bucket"},
		{UploadPrefix: "orphan"},
		{UploadBucket: "test-bucket", UploadPrefix: "../escape"},
		{UploadBucket: "test-bucket", ReadBase: "https://user:secret@cdn.example.com/"},
		{UploadBucket: "test-bucket", ReadTimeout: -time.Second},
	} {
		if _, err := newBackgroundS3Client(ctx, options, load); err == nil {
			t.Fatalf("factory admitted invalid options: %#v", options)
		}
	}
	if calls != 0 {
		t.Fatalf("invalid direct factory call loaded AWS configuration %d times", calls)
	}
}

func TestSharedConfigBackgroundCancellationAfterCredentials(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	_, err := newBackgroundS3Client(ctx, SharedOptions{UploadBucket: "test-bucket"}, func(context.Context, ...func(*config.LoadOptions) error) (aws.Config, error) {
		return aws.Config{Region: "us-west-2", Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			cancel()
			return aws.Credentials{AccessKeyID: "FAKE", SecretAccessKey: "FAKE"}, nil
		})}, nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("factory completed after cancellation: %v", err)
	}
}

// Exercise the real SDK chain against only temporary fake profile/config files.
// No user credential files are read and no cloud operation is made.
func TestSharedConfigBackgroundProfileAndRegion(t *testing.T) {
	for _, key := range []string{"AWS_ACCESS_KEY_ID", "AWS_ACCESS_KEY", "AWS_SECRET_ACCESS_KEY", "AWS_SECRET_KEY", "AWS_SESSION_TOKEN", "AWS_REGION", "AWS_DEFAULT_REGION", "AWS_WEB_IDENTITY_TOKEN_FILE", "AWS_ROLE_ARN", "AWS_CONTAINER_CREDENTIALS_RELATIVE_URI", "AWS_CONTAINER_CREDENTIALS_FULL_URI"} {
		t.Setenv(key, "")
	}
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	dir := t.TempDir()
	configFile, credentialsFile := filepath.Join(dir, "config"), filepath.Join(dir, "credentials")
	if err := os.WriteFile(configFile, []byte("[profile selected]\nregion = eu-west-1\n[default]\nregion = us-east-1\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(credentialsFile, []byte("[selected]\naws_access_key_id = FAKE_TEST_KEY\naws_secret_access_key = FAKE_TEST_SECRET\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AWS_CONFIG_FILE", configFile)
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", credentialsFile)
	t.Setenv("AWS_PROFILE", "selected")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	for _, explicit := range []string{"", "ap-southeast-2"} {
		client, err := NewBackgroundS3Client(ctx, SharedOptions{UploadBucket: "test-bucket", UploadRegion: explicit})
		if err != nil {
			t.Fatal(err)
		}
		want := explicit
		if want == "" {
			want = "eu-west-1"
		}
		if client.Options().Region != want {
			t.Fatalf("region = %q, want %q", client.Options().Region, want)
		}
		credentials, err := client.Options().Credentials.Retrieve(ctx)
		if err != nil || credentials.AccessKeyID != "FAKE_TEST_KEY" {
			t.Fatalf("profile selection failed: %v", err)
		}
	}
}

func TestSharedConfigBackgroundCancellation(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { close(started); <-r.Context().Done() }))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := newBackgroundS3Client(ctx, SharedOptions{UploadBucket: "test-bucket"}, func(context.Context, ...func(*config.LoadOptions) error) (aws.Config, error) {
			return aws.Config{Region: "us-west-2", Credentials: aws.CredentialsProviderFunc(func(ctx context.Context) (aws.Credentials, error) {
				req, _ := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
				response, err := server.Client().Do(req)
				if response != nil {
					response.Body.Close()
				}
				return aws.Credentials{}, err
			})}, nil
		})
		result <- err
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("fake credential HTTP did not start")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("credential resolution ignored cancellation")
	}
}
