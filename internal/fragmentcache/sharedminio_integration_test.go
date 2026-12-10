package fragmentcache

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// This opt-in test uses actual MinIO plus the harness's TLS nginx gateway.
// Normal go test never contacts Docker or loads AWS configuration for this test.
func TestSharedMinIOLocalIntegration(t *testing.T) {
	if os.Getenv("CHANGE_SAGA_SHARED_MINIO_INTEGRATION") != "1" {
		t.Skip("opt in with dev/shared-minio/smoke.sh")
	}
	for name, want := range map[string]string{
		"AWS_ENDPOINT_URL_S3":       "http://127.0.0.1:18090",
		"AWS_ACCESS_KEY_ID":         "changesaga-local-only",
		"AWS_SECRET_ACCESS_KEY":     "changesaga-local-only-secret",
		"AWS_EC2_METADATA_DISABLED": "true", "AWS_REGION": "us-east-1",
	} {
		if os.Getenv(name) != want {
			t.Fatalf("local isolation guard: %s must match harness value", name)
		}
	}
	for _, name := range []string{"AWS_CONFIG_FILE", "AWS_SHARED_CREDENTIALS_FILE"} {
		data, err := os.ReadFile(os.Getenv(name))
		if err != nil || len(data) != 0 {
			t.Fatalf("%s must name an isolated empty file", name)
		}
	}
	if os.Getenv("SSL_CERT_FILE") == "" {
		t.Fatal("command-local SSL_CERT_FILE is required")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	unit, descriptor, body := sharedPublishFixture(t)
	// Compare storage bytes with the native local store, independently of the
	// shared publisher's in-memory record encoding.
	native, _, _ := localStore(t)
	contextID := contextKey(t, identityContext())
	if err := native.Publish(contextID, descriptor, body); err != nil {
		t.Fatal(err)
	}
	objectKey, _ := SharedObjectKey(descriptor.Output)
	descriptorKey, _ := SharedDescriptorKey(descriptor.Input)
	entryKey, _ := SharedEntryKey(contextID, descriptor.Surface)
	expectedKeys := []string{objectKey, descriptorKey, entryKey}
	nativePaths := []string{native.objectPath(descriptor.Output), native.descriptorPath(descriptor.Input), native.entryPath(contextID, descriptor.Surface)}
	for i, record := range unit.records {
		exact, err := os.ReadFile(nativePaths[i])
		if err != nil || record.key != expectedKeys[i] || !bytes.Equal(record.body, exact) {
			t.Fatalf("shared record %d diverges from native key/order/bytes", i)
		}
	}
	prefix := fmt.Sprintf("integration/run-%d", time.Now().UnixNano())
	if supplied := os.Getenv("CHANGE_SAGA_SHARED_MINIO_PREFIX"); supplied != "" {
		if !regexp.MustCompile(`^integration/[a-z0-9-]+$`).MatchString(supplied) {
			t.Fatal("unsafe harness prefix")
		}
		prefix = supplied
	}
	options := SharedOptions{UploadBucket: "change-saga-local-objects", UploadPrefix: prefix, UploadRegion: "us-east-1"}

	// Crucial production path: no injected client, endpoint resolver or path-style
	// option. The accepted SDK factory must honor AWS_ENDPOINT_URL_S3 itself.
	if err := unit.Publish(ctx, options, nil); err != nil {
		t.Fatalf("accepted nil-client SDK upload to loopback MinIO failed: %v", err)
	}
	client, err := NewBackgroundS3Client(ctx, options)
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range unit.records {
		got, err := client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(options.UploadBucket), Key: aws.String(prefix + "/" + record.key)})
		if err != nil {
			t.Fatal(err)
		}
		actual, readErr := io.ReadAll(got.Body)
		got.Body.Close()
		if readErr != nil || !bytes.Equal(actual, record.body) || aws.ToString(got.ContentType) != record.media {
			t.Fatalf("MinIO changed native bytes/media for %s", record.key)
		}
	}
	t.Log("accepted nil-client factory: signed upload + exact native object/descriptor/entry bytes verified")

	// macOS Go uses its platform verifier and does not read SSL_CERT_FILE.
	// Load that command-local CA explicitly through the reader's existing
	// transport argument; hostname/chain verification remain fully enabled.
	ca, err := os.ReadFile(os.Getenv("SSL_CERT_FILE"))
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		t.Fatal("invalid command-local CA")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	defer transport.CloseIdleConnections()
	reader, err := NewSharedReader(SharedOptions{ReadBase: "https://127.0.0.1:18443/shared/" + prefix + "/", ReadTimeout: 5 * time.Second}, transport)
	if err != nil {
		t.Fatal(err)
	}
	for _, prefetch := range []bool{false, true} {
		got := reader.Lookup(ctx, descriptor.Input, descriptor.Surface, descriptor.Renderer, nil)
		if prefetch {
			got = reader.Prefetch(ctx, identityContext(), descriptor.Input, descriptor.Surface, descriptor.Renderer, nil)
		}
		if got.Outcome != SharedReadHit || got.Err != nil || got.PersistenceCandidate == nil ||
			!bytes.Equal(got.Fragment.Body, body) || !reflect.DeepEqual(got.Fragment.Descriptor, descriptor) {
			t.Fatalf("verified HTTPS roundtrip prefetch=%v: outcome=%s err=%v", prefetch, got.Outcome, got.Err)
		}
	}
	if _, err := NewSharedReader(SharedOptions{ReadBase: "http://127.0.0.1:18080/shared/"}, nil); err == nil {
		t.Fatal("production shared reader accepted cleartext")
	}
	untrusted, err := NewSharedReader(SharedOptions{ReadBase: "https://127.0.0.1:18443/shared/" + prefix + "/", ReadTimeout: time.Second},
		&http.Transport{TLSClientConfig: &tls.Config{RootCAs: x509.NewCertPool(), MinVersion: tls.VersionTLS12}})
	if err != nil {
		t.Fatal(err)
	}
	if got := untrusted.Lookup(ctx, descriptor.Input, descriptor.Surface, descriptor.Renderer, nil); got.Outcome != SharedReadUnavailable {
		t.Fatal("untrusted CA unexpectedly accepted", got.Outcome)
	}
	t.Log("strict trusted HTTPS lookup + committed-context prefetch passed; HTTP/untrusted CA rejected")

	// A recorder delegates every operation to the real accepted SDK client.
	// No synthetic HTTP response or replacement S3 service participates.
	traced := &sharedMinIOTrace{client: client}
	options.UploadPrefix = prefix + "/ordered"
	if err := unit.Publish(ctx, options, traced); err != nil {
		t.Fatal(err)
	}
	var create []string
	for _, record := range unit.records {
		key := options.UploadPrefix + "/" + record.key
		create = append(create, "HEAD "+key+" 404", "PUT "+key+" 200")
	}
	if !reflect.DeepEqual(traced.trace, create) {
		t.Fatalf("create order: %q; want %q", traced.trace, create)
	}
	t.Logf("real MinIO create order: %q", traced.trace)
	traced.trace = nil
	if err := unit.Publish(ctx, options, traced); err != nil {
		t.Fatal(err)
	}
	var reuse []string
	for _, record := range unit.records {
		reuse = append(reuse, "HEAD "+options.UploadPrefix+"/"+record.key+" 200")
	}
	if !reflect.DeepEqual(traced.trace, reuse) {
		t.Fatalf("reuse did not avoid PUT: %q", traced.trace)
	}
	t.Logf("real MinIO checksum reuse: %q", traced.trace)

	options.UploadPrefix = prefix + "/conflict"
	key := options.UploadPrefix + "/" + unit.records[0].key
	conflict := []byte("deliberate local immutable-key conflict\n")
	if _, err := client.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(options.UploadBucket), Key: aws.String(key),
		Body: bytes.NewReader(conflict), ContentType: aws.String(SharedObjectMediaType)}); err != nil {
		t.Fatal(err)
	}
	traced.trace = nil
	if err := unit.Publish(ctx, options, traced); !errors.Is(err, ErrSharedPublishConflict) {
		t.Fatal("expected real conditional conflict", err)
	}
	wantConflict := []string{"HEAD " + key + " 200", "PUT " + key + " 412", "GET " + key + " 200"}
	if !reflect.DeepEqual(traced.trace, wantConflict) {
		t.Fatalf("conditional conflict: %q", traced.trace)
	}
	got, err := client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(options.UploadBucket), Key: aws.String(key)})
	if err != nil {
		t.Fatal(err)
	}
	actual, readErr := io.ReadAll(got.Body)
	got.Body.Close()
	if readErr != nil || !bytes.Equal(actual, conflict) {
		t.Fatal("publisher overwrote conflicting immutable object")
	}
	t.Logf("real MinIO immutable conflict preserved bytes: %q", traced.trace)
	for _, record := range unit.records[1:] {
		_, err := client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(options.UploadBucket), Key: aws.String(options.UploadPrefix + "/" + record.key)})
		if sharedPublishStatus(err) != 404 {
			t.Fatal("publisher advanced beyond conflict", err)
		}
	}
	// Raw S3 keys and HTTP URL paths are separate boundaries. The real SDK and
	// gateway must preserve authored special characters, escaping exactly once.
	options.UploadPrefix = prefix + "/opaque"
	https := &http.Client{Transport: transport, Timeout: 5 * time.Second}
	for _, key := range []string{"space name.html", "diagram%25.svg", "question?.html", "hash#.html", "%2e%2e/literal.txt", "日本語.html"} {
		body := []byte("exact raw object key: " + key)
		record, err := NewSharedPublishRecord(key, "text/plain; charset=utf-8", body)
		if err != nil {
			t.Fatal(err)
		}
		if err = record.Publish(ctx, options, nil); err != nil {
			t.Fatalf("real SDK rejected raw key %q: %v", key, err)
		}
		u := url.URL{Scheme: "https", Host: "127.0.0.1:18443", Path: "/shared/" + options.UploadPrefix + "/" + key}
		response, err := https.Get(u.String())
		if err != nil {
			t.Fatal(err)
		}
		actual, readErr := io.ReadAll(response.Body)
		response.Body.Close()
		if readErr != nil || response.StatusCode != http.StatusOK || !bytes.Equal(actual, body) || response.Header.Get("Content-Type") != "text/plain; charset=utf-8" {
			t.Fatalf("gateway changed raw key %q: status=%d body=%q err=%v", key, response.StatusCode, actual, readErr)
		}
	}
	t.Log("real SDK and verifying HTTPS gateway preserve six opaque raw keys exactly")
}

type sharedMinIOTrace struct {
	client *s3.Client
	trace  []string
}

func (c *sharedMinIOTrace) record(method, key string, err error) {
	status := 200
	if err != nil {
		status = sharedPublishStatus(err)
	}
	c.trace = append(c.trace, strings.Join([]string{method, key, fmt.Sprint(status)}, " "))
}
func (c *sharedMinIOTrace) HeadObject(ctx context.Context, in *s3.HeadObjectInput, options ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	out, err := c.client.HeadObject(ctx, in, options...)
	c.record("HEAD", aws.ToString(in.Key), err)
	return out, err
}
func (c *sharedMinIOTrace) PutObject(ctx context.Context, in *s3.PutObjectInput, options ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	if aws.ToString(in.IfNoneMatch) != "*" {
		panic("publisher omitted real conditional PUT")
	}
	out, err := c.client.PutObject(ctx, in, options...)
	c.record("PUT", aws.ToString(in.Key), err)
	return out, err
}
func (c *sharedMinIOTrace) GetObject(ctx context.Context, in *s3.GetObjectInput, options ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	out, err := c.client.GetObject(ctx, in, options...)
	c.record("GET", aws.ToString(in.Key), err)
	return out, err
}

// Separate fresh Linux processes exercise the production default root loader.
// The successful host SDK smoke has already published these native fixtures.
func TestSharedMinIOLinuxDefaultTrust(t *testing.T) {
	if os.Getenv("CHANGE_SAGA_SHARED_MINIO_LINUX_INTEGRATION") != "1" {
		t.Skip("opt in through the bounded Compose Linux runner")
	}
	if runtime.GOOS != "linux" {
		t.Fatal("default trust proof requires Linux")
	}
	prefix := os.Getenv("CHANGE_SAGA_SHARED_MINIO_PREFIX")
	if !regexp.MustCompile(`^integration/linux-trust-[0-9]+$`).MatchString(prefix) {
		t.Fatal("invalid prepared harness prefix")
	}
	_, descriptor, body := sharedPublishFixture(t)
	reader, err := NewSharedReader(SharedOptions{ReadBase: "https://gateway:8443/shared/" + prefix + "/", ReadTimeout: 5 * time.Second}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// No RootCAs, TLS transport, fallback roots, or verification override is set.
	result := reader.Lookup(t.Context(), descriptor.Input, descriptor.Surface, descriptor.Renderer, nil)
	switch os.Getenv("CHANGE_SAGA_SHARED_MINIO_EXPECT_TRUST") {
	case "trusted":
		if os.Getenv("SSL_CERT_FILE") != "/ca.crt" || result.Outcome != SharedReadHit || result.Err != nil ||
			!bytes.Equal(result.Fragment.Body, body) || !reflect.DeepEqual(result.Fragment.Descriptor, descriptor) {
			t.Fatalf("Linux default trusted reader: outcome=%s err=%v", result.Outcome, result.Err)
		}
		t.Log("Linux NewSharedReader(..., nil): production root loader accepted command-local SSL_CERT_FILE and exact native bytes")
	case "untrusted":
		if os.Getenv("SSL_CERT_FILE") == "/ca.crt" {
			t.Fatal("negative proof received trusted CA")
		}
		var authority x509.UnknownAuthorityError
		if result.Outcome != SharedReadUnavailable || !errors.As(result.Err, &authority) {
			t.Fatalf("expected actual x509 unknown-authority rejection: outcome=%s err=%v", result.Outcome, result.Err)
		}
		t.Logf("Linux default reader rejected absent/wrong CA with x509 unknown authority (SSL_CERT_FILE=%q)", os.Getenv("SSL_CERT_FILE"))
	default:
		t.Fatal("explicit expected trust outcome required")
	}
}
