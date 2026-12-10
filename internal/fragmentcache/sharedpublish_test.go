package fragmentcache

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

type sharedPublishHTTPError int

func (e sharedPublishHTTPError) Error() string       { return "secret SDK diagnostic" }
func (e sharedPublishHTTPError) HTTPStatusCode() int { return int(e) }

type sharedPublishStored struct {
	body  []byte
	media string
}
type sharedPublishFake struct {
	mu         sync.Mutex
	objects    map[string]sharedPublishStored
	trace      []string
	noChecksum bool
	fail       func(string, string) error
	beforeHead func()
	changeHead func(*s3.HeadObjectOutput)
	changeGet  func(*s3.GetObjectOutput)
}

func sharedPublishNewFake() *sharedPublishFake {
	return &sharedPublishFake{objects: map[string]sharedPublishStored{}}
}
func sharedPublishCheckSDKOptions(options []func(*s3.Options)) {
	var o s3.Options
	for _, f := range options {
		f(&o)
	}
	if o.RetryMaxAttempts != 1 || o.Retryer == nil || o.Retryer.MaxAttempts() != 1 {
		panic("unbounded SDK attempts")
	}
}
func sharedPublishChecksum(body []byte) string {
	sum := sha256.Sum256(body)
	return base64.StdEncoding.EncodeToString(sum[:])
}
func (f *sharedPublishFake) HeadObject(ctx context.Context, in *s3.HeadObjectInput, options ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	sharedPublishCheckSDKOptions(options)
	if f.beforeHead != nil {
		f.beforeHead()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	key := aws.ToString(in.Key)
	f.trace = append(f.trace, "HEAD "+key)
	if in.ChecksumMode != types.ChecksumModeEnabled {
		panic("missing HEAD checksum mode")
	}
	if f.fail != nil {
		if err := f.fail("HEAD", key); err != nil {
			return nil, err
		}
	}
	obj, ok := f.objects[key]
	if !ok {
		return nil, sharedPublishHTTPError(404)
	}
	out := &s3.HeadObjectOutput{ContentLength: aws.Int64(int64(len(obj.body))), ContentType: aws.String(obj.media)}
	if !f.noChecksum {
		out.ChecksumSHA256 = aws.String(sharedPublishChecksum(obj.body))
	}
	if f.changeHead != nil {
		f.changeHead(out)
	}
	return out, ctx.Err()
}
func (f *sharedPublishFake) PutObject(ctx context.Context, in *s3.PutObjectInput, options ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	sharedPublishCheckSDKOptions(options)
	f.mu.Lock()
	defer f.mu.Unlock()
	key := aws.ToString(in.Key)
	f.trace = append(f.trace, "PUT "+key)
	if f.fail != nil {
		if err := f.fail("PUT", key); err != nil {
			return nil, err
		}
	}
	body, err := io.ReadAll(in.Body)
	if err != nil {
		return nil, err
	}
	if aws.ToString(in.Bucket) != "test-bucket" || aws.ToString(in.IfNoneMatch) != "*" || aws.ToString(in.ChecksumSHA256) != sharedPublishChecksum(body) || in.ChecksumAlgorithm != types.ChecksumAlgorithmSha256 || aws.ToInt64(in.ContentLength) != int64(len(body)) {
		panic("invalid conditional PUT/checksum/length/bucket")
	}
	if _, ok := f.objects[key]; ok {
		return nil, sharedPublishHTTPError(412)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.objects[key] = sharedPublishStored{body, aws.ToString(in.ContentType)}
	return &s3.PutObjectOutput{}, nil
}
func (f *sharedPublishFake) GetObject(ctx context.Context, in *s3.GetObjectInput, options ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	sharedPublishCheckSDKOptions(options)
	f.mu.Lock()
	defer f.mu.Unlock()
	key := aws.ToString(in.Key)
	f.trace = append(f.trace, "GET "+key)
	if in.ChecksumMode != types.ChecksumModeEnabled {
		panic("missing GET checksum mode")
	}
	if f.fail != nil {
		if err := f.fail("GET", key); err != nil {
			return nil, err
		}
	}
	obj, ok := f.objects[key]
	if !ok {
		return nil, sharedPublishHTTPError(404)
	}
	out := &s3.GetObjectOutput{ContentLength: aws.Int64(int64(len(obj.body))), ContentType: aws.String(obj.media), ChecksumSHA256: aws.String(sharedPublishChecksum(obj.body)), Body: io.NopCloser(bytes.NewReader(obj.body))}
	if f.changeGet != nil {
		f.changeGet(out)
	}
	return out, ctx.Err()
}
func sharedPublishContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	t.Cleanup(cancel)
	return ctx
}
func sharedPublishOptions() SharedOptions {
	return SharedOptions{UploadBucket: "test-bucket", UploadPrefix: "team/project/"}
}
func sharedPublishFixture(t *testing.T) (*SharedPublishUnit, Descriptor, []byte) {
	t.Helper()
	body := []byte("<p>owned prepared bytes</p>\n")
	d := renderedDescriptor(t, identityInputs(), body)
	u, err := NewSharedPublishUnit(identityContext(), d, body)
	if err != nil {
		t.Fatal(err)
	}
	return u, d, body
}
func sharedPublishKey(relative string) string { return "team/project/" + relative }
func sharedPublishRequireTrace(t *testing.T, f *sharedPublishFake, want []string) {
	t.Helper()
	if !reflect.DeepEqual(f.trace, want) {
		t.Fatalf("trace\n%q\nwant\n%q", f.trace, want)
	}
}

func TestSharedPublishRejectsBeforeConfigOrSDK(t *testing.T) {
	_, d, body := sharedPublishFixture(t)
	cases := []struct {
		name   string
		mutate func(*SnapshotContext, *Descriptor, *[]byte)
	}{
		{"live", func(c *SnapshotContext, _ *Descriptor, _ *[]byte) {
			c.Snapshot = SnapshotIdentity{Kind: LocalObservation, Observation: "HEAD hint"}
		}},
		{"HEAD", func(c *SnapshotContext, _ *Descriptor, _ *[]byte) { c.Snapshot.Commit = "HEAD" }},
		{"invalid committed saga", func(c *SnapshotContext, _ *Descriptor, _ *[]byte) { c.SagaID = "" }},
		{"live source", func(c *SnapshotContext, _ *Descriptor, _ *[]byte) {
			c.Source = &SourceContext{Repository: c.Repository, Snapshot: SnapshotIdentity{Kind: LocalObservation, Observation: "dirty"}}
		}},
		{"invalid source", func(c *SnapshotContext, _ *Descriptor, _ *[]byte) {
			c.Source = &SourceContext{Repository: c.Repository, Snapshot: SnapshotIdentity{Kind: CommittedSnapshot, Commit: "HEAD"}}
		}},
		{"dependencies", func(_ *SnapshotContext, d *Descriptor, _ *[]byte) { d.Dependencies = []OutputDigest{d.Output} }},
		{"nil dependencies", func(_ *SnapshotContext, d *Descriptor, _ *[]byte) { d.Dependencies = nil }},
		{"wrong output", func(_ *SnapshotContext, _ *Descriptor, b *[]byte) { *b = []byte("missing or corrupt local bytes") }},
		{"missing body", func(_ *SnapshotContext, _ *Descriptor, b *[]byte) { *b = nil }},
		{"schema", func(_ *SnapshotContext, d *Descriptor, _ *[]byte) { d.Version++ }},
		{"context renderer", func(c *SnapshotContext, _ *Descriptor, _ *[]byte) { c.Renderer.ID = "" }},
		{"native renderer", func(_ *SnapshotContext, d *Descriptor, _ *[]byte) { d.Renderer.ID = "" }},
		{"metadata", func(_ *SnapshotContext, d *Descriptor, _ *[]byte) { d.Status = 202 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, copyD, copyBody := identityContext(), d, bytes.Clone(body)
			tc.mutate(&c, &copyD, &copyBody)
			u, err := NewSharedPublishUnit(c, copyD, copyBody)
			if !errors.Is(err, ErrSharedPublishUnit) || u != nil {
				t.Fatalf("unit=%v err=%v", u, err)
			}
			calls := 0
			err = u.publish(sharedPublishContext(t), SharedOptions{UploadBucket: "bad!"}, nil, func(context.Context, SharedOptions) (SharedPublishS3Client, error) {
				calls++
				return nil, errors.New("should not load")
			})
			if !errors.Is(err, ErrSharedPublishUnit) || calls != 0 {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
		})
	}
	var zero SharedPublishUnit
	if err := zero.Publish(sharedPublishContext(t), sharedPublishOptions(), sharedPublishNewFake()); !errors.Is(err, ErrSharedPublishUnit) {
		t.Fatal(err)
	}
}

func TestSharedPublishExactNativeBytesKeysAndOrder(t *testing.T) {
	u, d, body := sharedPublishFixture(t)
	f := sharedPublishNewFake()
	if err := u.Publish(sharedPublishContext(t), sharedPublishOptions(), f); err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, r := range u.records {
		key := sharedPublishKey(r.key)
		want = append(want, "HEAD "+key, "PUT "+key)
		obj := f.objects[key]
		if !bytes.Equal(obj.body, r.body) || obj.media != r.media {
			t.Fatalf("wrong object %s", key)
		}
	}
	sharedPublishRequireTrace(t, f, want)
	s, _, _ := localStore(t)
	c := contextKey(t, identityContext())
	if err := s.Publish(c, d, body); err != nil {
		t.Fatal(err)
	}
	for path, key := range map[string]string{s.objectPath(d.Output): u.records[0].key, s.descriptorPath(d.Input): u.records[1].key, s.entryPath(c, d.Surface): u.records[2].key} {
		local, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(local, f.objects[sharedPublishKey(key)].body) {
			t.Fatalf("native format differs at %s", key)
		}
	}
	var entry Entry
	if err := json.Unmarshal(f.objects[sharedPublishKey(u.records[2].key)].body, &entry); err != nil {
		t.Fatal(err)
	}
	if entry.Context != c || entry.Input != d.Input || entry.Surface != d.Surface {
		t.Fatalf("wrong native entry %+v", entry)
	}
	if len(f.objects) != 3 {
		t.Fatalf("published non-unit artifact: %v", f.objects)
	}
	t.Logf("ordered native operation trace: %q", f.trace)
}

func TestSharedPublishChecksumHitZeroPutAndLaterContextReuse(t *testing.T) {
	u, d, body := sharedPublishFixture(t)
	f := sharedPublishNewFake()
	ctx := sharedPublishContext(t)
	if err := u.Publish(ctx, sharedPublishOptions(), f); err != nil {
		t.Fatal(err)
	}
	f.trace = nil
	if err := u.Publish(ctx, sharedPublishOptions(), f); err != nil {
		t.Fatal(err)
	}
	sharedPublishRequireTrace(t, f, []string{"HEAD " + sharedPublishKey(u.records[0].key), "HEAD " + sharedPublishKey(u.records[1].key), "HEAD " + sharedPublishKey(u.records[2].key)})
	c := identityContext()
	c.Snapshot.Commit = strings.Repeat("b", 40)
	next, err := NewSharedPublishUnit(c, d, body)
	if err != nil {
		t.Fatal(err)
	}
	f.trace = nil
	if err := next.Publish(ctx, sharedPublishOptions(), f); err != nil {
		t.Fatal(err)
	}
	sharedPublishRequireTrace(t, f, []string{"HEAD " + sharedPublishKey(u.records[0].key), "HEAD " + sharedPublishKey(u.records[1].key), "HEAD " + sharedPublishKey(next.records[2].key), "PUT " + sharedPublishKey(next.records[2].key)})
}

func TestSharedPublishAbsentChecksumConditional412Equal(t *testing.T) {
	u, _, _ := sharedPublishFixture(t)
	f := sharedPublishNewFake()
	ctx := sharedPublishContext(t)
	if err := u.Publish(ctx, sharedPublishOptions(), f); err != nil {
		t.Fatal(err)
	}
	f.trace = nil
	f.noChecksum = true
	if err := u.Publish(ctx, sharedPublishOptions(), f); err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, r := range u.records {
		key := sharedPublishKey(r.key)
		want = append(want, "HEAD "+key, "PUT "+key, "GET "+key)
	}
	sharedPublishRequireTrace(t, f, want)
	t.Logf("checksum-unavailable equal comparison trace: %q", f.trace)
}

func TestSharedPublish412ConflictNeverOverwrites(t *testing.T) {
	for _, stage := range []int{0, 1, 2} {
		t.Run(fmt.Sprint(stage), func(t *testing.T) {
			u, _, _ := sharedPublishFixture(t)
			f := sharedPublishNewFake()
			key := sharedPublishKey(u.records[stage].key)
			conflict := []byte("conflicting immutable content")
			f.objects[key] = sharedPublishStored{conflict, u.records[stage].media}
			err := u.Publish(sharedPublishContext(t), sharedPublishOptions(), f)
			if !errors.Is(err, ErrSharedPublishConflict) {
				t.Fatal(err)
			}
			if !bytes.Equal(f.objects[key].body, conflict) {
				t.Fatal("conflict overwritten")
			}
			if len(f.objects) != stage+1 {
				t.Fatalf("advanced beyond failed stage: %q", f.trace)
			}
			t.Logf("immutable conflict trace: %q", f.trace)
		})
	}
}

func TestSharedPublishStageFailureDoesNotBlockIndependentSurface(t *testing.T) {
	for _, stage := range []int{0, 1} {
		t.Run(fmt.Sprint(stage), func(t *testing.T) {
			u, _, _ := sharedPublishFixture(t)
			f := sharedPublishNewFake()
			badKey := sharedPublishKey(u.records[stage].key)
			f.fail = func(op, key string) error {
				if op == "PUT" && key == badKey {
					return sharedPublishHTTPError(403)
				}
				return nil
			}
			if err := u.Publish(sharedPublishContext(t), sharedPublishOptions(), f); !errors.Is(err, ErrSharedPublishRemote) || strings.Contains(err.Error(), "secret") {
				t.Fatal(err)
			}
			if _, ok := f.objects[sharedPublishKey(u.records[2].key)]; ok {
				t.Fatal("entry published after failed prerequisite")
			}
			inputs := identityInputs()
			inputs.Surface.Target += ":independent"
			body := []byte("independently ready")
			d := renderedDescriptor(t, inputs, body)
			other, err := NewSharedPublishUnit(identityContext(), d, body)
			if err != nil {
				t.Fatal(err)
			}
			if err := other.Publish(sharedPublishContext(t), sharedPublishOptions(), f); err != nil {
				t.Fatal(err)
			}
			if _, ok := f.objects[sharedPublishKey(other.records[2].key)]; !ok {
				t.Fatal("independent unit blocked")
			}
		})
	}
}

func TestSharedPublishOwnedCaptureSurvivesGC(t *testing.T) {
	_, d, body := sharedPublishFixture(t)
	d.Headers = []Header{{Name: HeaderCacheControl, Value: CacheImmutable}}
	s, _, _ := localStore(t)
	c := identityContext()
	key := contextKey(t, c)
	if err := s.Publish(key, d, body); err != nil {
		t.Fatal(err)
	}
	fragment, ok := s.Lookup(d.Input, d.Surface, d.Renderer)
	if !ok {
		t.Fatal("missing prerequisite")
	}
	u, err := NewSharedPublishUnit(c, fragment.Descriptor, fragment.Body)
	if err != nil {
		t.Fatal(err)
	}
	fragment.Body[0] = 'X'
	fragment.Descriptor.Headers[0].Value = CacheNoStore
	f := sharedPublishNewFake()
	var once sync.Once
	f.beforeHead = func() {
		once.Do(func() {
			if err := os.RemoveAll(s.Root()); err != nil {
				t.Error(err)
			}
		})
	}
	if err := u.Publish(sharedPublishContext(t), sharedPublishOptions(), f); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(f.objects[sharedPublishKey(u.records[0].key)].body, body) {
		t.Fatal("caller mutation changed owned bytes")
	}
	var got Descriptor
	json.Unmarshal(f.objects[sharedPublishKey(u.records[1].key)].body, &got)
	if got.Headers[0].Value != CacheImmutable {
		t.Fatal("caller mutation changed metadata")
	}
	if _, ok := s.Lookup(d.Input, d.Surface, d.Renderer); ok {
		t.Fatal("expected local eviction")
	}
	if _, err := NewSharedPublishUnit(c, d, nil); !errors.Is(err, ErrSharedPublishUnit) {
		t.Fatal("missing pre-capture bytes accepted")
	}
}

func TestSharedPublish409AttemptCapAndRetryOrder(t *testing.T) {
	for _, recover := range []bool{false, true} {
		t.Run(fmt.Sprint(recover), func(t *testing.T) {
			u, _, _ := sharedPublishFixture(t)
			f := sharedPublishNewFake()
			key := sharedPublishKey(u.records[1].key)
			attempts := 0
			f.fail = func(op, k string) error {
				if op == "PUT" && k == key {
					attempts++
					if !recover || attempts < 3 {
						return sharedPublishHTTPError(409)
					}
				}
				return nil
			}
			err := u.Publish(sharedPublishContext(t), sharedPublishOptions(), f)
			if recover && err != nil || !recover && !errors.Is(err, ErrSharedPublishRemote) {
				t.Fatal(err)
			}
			if attempts != sharedPublishAttempts {
				t.Fatalf("attempts %d", attempts)
			}
			var want []string
			want = append(want, "HEAD "+sharedPublishKey(u.records[0].key), "PUT "+sharedPublishKey(u.records[0].key))
			for i := 0; i < 3; i++ {
				want = append(want, "HEAD "+key, "PUT "+key)
			}
			if recover {
				want = append(want, "HEAD "+sharedPublishKey(u.records[2].key), "PUT "+sharedPublishKey(u.records[2].key))
			}
			sharedPublishRequireTrace(t, f, want)
			t.Logf("bounded 409 trace: %q", f.trace)
		})
	}
}

func TestSharedPublishCancelSlowAndDeniedCredentials(t *testing.T) {
	u, _, _ := sharedPublishFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f := sharedPublishNewFake()
	if err := u.Publish(ctx, sharedPublishOptions(), f); !errors.Is(err, context.Canceled) || len(f.trace) != 0 {
		t.Fatal(err, f.trace)
	}
	if err := u.Publish(context.Background(), sharedPublishOptions(), f); !errors.Is(err, ErrSharedUploadContext) {
		t.Fatal(err)
	}
	ctx, cancel = context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	f.fail = func(op, key string) error { <-ctx.Done(); return ctx.Err() }
	if err := u.Publish(ctx, sharedPublishOptions(), f); !errors.Is(err, context.DeadlineExceeded) || len(f.trace) != 1 {
		t.Fatal(err, f.trace)
	}
	calls := 0
	err := u.publish(sharedPublishContext(t), sharedPublishOptions(), nil, func(ctx context.Context, options SharedOptions) (SharedPublishS3Client, error) {
		calls++
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("factory without deadline")
		}
		return newBackgroundS3Client(ctx, options, func(context.Context, ...func(*config.LoadOptions) error) (aws.Config, error) {
			return aws.Config{Region: "us-west-2", Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
				return aws.Credentials{}, errors.New("secret provider diagnostic")
			})}, nil
		})
	})
	if !errors.Is(err, ErrSharedUploadCredentials) || strings.Contains(err.Error(), "secret") || calls != 1 {
		t.Fatal(err, calls)
	}
}

func TestSharedPublishConcurrentEqualConverges(t *testing.T) {
	u, _, _ := sharedPublishFixture(t)
	f := sharedPublishNewFake()
	f.noChecksum = true
	ctx := sharedPublishContext(t)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := u.Publish(ctx, sharedPublishOptions(), f); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if len(f.objects) != 3 {
		t.Fatal("did not converge", len(f.objects))
	}
	for _, r := range u.records {
		if !bytes.Equal(f.objects[sharedPublishKey(r.key)].body, r.body) {
			t.Fatal("different bytes")
		}
	}
}

type sharedPublishTransport func(*http.Request) (*http.Response, error)

func (f sharedPublishTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestSharedPublishSDKWireFakeTransport(t *testing.T) {
	u, _, _ := sharedPublishFixture(t)
	var trace []string
	puts := 0
	client := s3.NewFromConfig(aws.Config{Region: "us-west-2", Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
		return aws.Credentials{AccessKeyID: "FAKE", SecretAccessKey: "FAKE"}, nil
	}), HTTPClient: &http.Client{Transport: sharedPublishTransport(func(r *http.Request) (*http.Response, error) {
		trace = append(trace, r.Method+" "+r.URL.Path)
		code := 404
		if r.Method == "PUT" {
			code = 200
			record := u.records[puts]
			puts++
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(body, record.body) || r.Header.Get("If-None-Match") != "*" || r.Header.Get("X-Amz-Checksum-Sha256") != sharedPublishChecksum(body) || r.Header.Get("Content-Type") != record.media {
				t.Fatalf("incorrect wire PUT headers=%v body=%q", r.Header, body)
			}
		} else if r.Method != "HEAD" || r.Header.Get("X-Amz-Checksum-Mode") != "ENABLED" {
			t.Fatalf("unexpected request %s %v", r.Method, r.Header)
		}
		return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
	})}}, func(o *s3.Options) { o.BaseEndpoint = aws.String("https://s3.fixture.invalid"); o.UsePathStyle = true })
	if err := u.Publish(sharedPublishContext(t), sharedPublishOptions(), client); err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, r := range u.records {
		path := "/test-bucket/" + sharedPublishKey(r.key)
		want = append(want, "HEAD "+path, "PUT "+path)
	}
	if !reflect.DeepEqual(trace, want) {
		t.Fatal(trace, want)
	}
	t.Logf("fake SDK HTTP operation trace: %q", trace)
}

func TestSharedPublishHeadRequiresChecksumLengthAndType(t *testing.T) {
	cases := []struct {
		name   string
		change func(*s3.HeadObjectOutput)
	}{
		{"missing length", func(h *s3.HeadObjectOutput) { h.ContentLength = nil }},
		{"wrong length", func(h *s3.HeadObjectOutput) { h.ContentLength = aws.Int64(-1) }},
		{"wrong type", func(h *s3.HeadObjectOutput) { h.ContentType = aws.String("text/html") }},
		{"wrong checksum", func(h *s3.HeadObjectOutput) { h.ChecksumSHA256 = aws.String("different") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			u, _, _ := sharedPublishFixture(t)
			f := sharedPublishNewFake()
			ctx := sharedPublishContext(t)
			if err := u.Publish(ctx, sharedPublishOptions(), f); err != nil {
				t.Fatal(err)
			}
			f.trace = nil
			f.changeHead = tc.change
			if err := u.Publish(ctx, sharedPublishOptions(), f); err != nil {
				t.Fatal(err)
			}
			var want []string
			for _, r := range u.records {
				key := sharedPublishKey(r.key)
				want = append(want, "HEAD "+key, "PUT "+key, "GET "+key)
			}
			sharedPublishRequireTrace(t, f, want)
		})
	}
}

func TestSharedPublish409HeadAndGetAttemptCap(t *testing.T) {
	for _, op := range []string{"HEAD", "GET"} {
		t.Run(op, func(t *testing.T) {
			u, _, _ := sharedPublishFixture(t)
			f := sharedPublishNewFake()
			ctx := sharedPublishContext(t)
			if op == "GET" {
				if err := u.Publish(ctx, sharedPublishOptions(), f); err != nil {
					t.Fatal(err)
				}
				f.noChecksum = true
			}
			f.trace = nil
			attempts := 0
			f.fail = func(method, key string) error {
				if method == op {
					attempts++
					return sharedPublishHTTPError(409)
				}
				return nil
			}
			err := u.Publish(ctx, sharedPublishOptions(), f)
			if !errors.Is(err, ErrSharedPublishRemote) || attempts != 3 {
				t.Fatal(err, attempts)
			}
			key := sharedPublishKey(u.records[0].key)
			var want []string
			for i := 0; i < 3; i++ {
				want = append(want, "HEAD "+key)
				if op == "GET" {
					want = append(want, "PUT "+key, "GET "+key)
				}
			}
			sharedPublishRequireTrace(t, f, want)
		})
	}
}

type sharedPublishTrackedBody struct {
	reader io.Reader
	read   int
	closed bool
}

func (b *sharedPublishTrackedBody) Read(p []byte) (int, error) {
	n, err := b.reader.Read(p)
	b.read += n
	return n, err
}
func (b *sharedPublishTrackedBody) Close() error { b.closed = true; return nil }

type sharedPublishSlowReader struct{ ctx context.Context }

func (r sharedPublishSlowReader) Read([]byte) (int, error) { <-r.ctx.Done(); return 0, r.ctx.Err() }

func TestSharedPublishComparisonBoundMetadataAndCancellation(t *testing.T) {
	for _, mode := range []string{"oversized", "same-length conflict", "wrong checksum", "wrong type", "no checksum equal", "slow"} {
		t.Run(mode, func(t *testing.T) {
			u, _, _ := sharedPublishFixture(t)
			f := sharedPublishNewFake()
			ctx := sharedPublishContext(t)
			if err := u.Publish(ctx, sharedPublishOptions(), f); err != nil {
				t.Fatal(err)
			}
			f.noChecksum = true
			f.trace = nil
			var tracked *sharedPublishTrackedBody
			if mode == "slow" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(context.Background(), 20*time.Millisecond)
				defer cancel()
			}
			f.changeGet = func(g *s3.GetObjectOutput) {
				switch mode {
				case "oversized":
					g.ContentLength = nil
					g.ChecksumSHA256 = nil
					tracked = &sharedPublishTrackedBody{reader: io.MultiReader(bytes.NewReader(u.records[0].body), strings.NewReader(strings.Repeat("x", 1024)))}
					g.Body = tracked
				case "same-length conflict":
					g.ChecksumSHA256 = nil
					other := bytes.Clone(u.records[0].body)
					other[0] = 'X'
					tracked = &sharedPublishTrackedBody{reader: bytes.NewReader(other)}
					g.Body = tracked
				case "wrong checksum":
					g.ChecksumSHA256 = aws.String("mismatch")
				case "wrong type":
					g.ContentType = aws.String("text/html")
				case "no checksum equal":
					g.ChecksumSHA256 = nil
				case "slow":
					tracked = &sharedPublishTrackedBody{reader: sharedPublishSlowReader{ctx}}
					g.Body = tracked
				}
			}
			err := u.Publish(ctx, sharedPublishOptions(), f)
			switch mode {
			case "no checksum equal":
				if err != nil {
					t.Fatal(err)
				}
			case "slow":
				if !errors.Is(err, context.DeadlineExceeded) {
					t.Fatal(err)
				}
			default:
				if !errors.Is(err, ErrSharedPublishConflict) {
					t.Fatal(err)
				}
			}
			if tracked != nil && !tracked.closed {
				t.Fatal("comparison body not closed")
			}
			if mode == "oversized" && tracked.read != len(u.records[0].body)+1 {
				t.Fatalf("read %d bytes", tracked.read)
			}
			if mode != "no checksum equal" {
				sharedPublishRequireTrace(t, f, []string{"HEAD " + sharedPublishKey(u.records[0].key), "PUT " + sharedPublishKey(u.records[0].key), "GET " + sharedPublishKey(u.records[0].key)})
			}
		})
	}
}

func TestSharedPublishBoundsAndLazyFactory(t *testing.T) {
	u, d, _ := sharedPublishFixture(t)
	oversized := make([]byte, MaxSharedObjectBytes+1)
	if _, err := NewSharedPublishUnit(identityContext(), d, oversized); !errors.Is(err, ErrSharedPublishUnit) {
		t.Fatal(err)
	}
	d.Surface.Target = strings.Repeat("x", int(MaxSharedRecordBytes))
	d.Input = InputKey("input:v1:sha256:" + strings.Repeat("a", 64))
	if _, err := NewSharedPublishUnit(identityContext(), d, u.records[0].body); !errors.Is(err, ErrSharedPublishUnit) {
		t.Fatal(err)
	}
	calls := 0
	factory := func(ctx context.Context, _ SharedOptions) (SharedPublishS3Client, error) {
		calls++
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > sharedPublishBudget {
			t.Fatal("missing overall budget")
		}
		return sharedPublishNewFake(), nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := u.publish(ctx, SharedOptions{}, nil, factory); !errors.Is(err, ErrSharedUploadDisabled) || calls != 0 {
		t.Fatal(err, calls)
	}
	if err := u.publish(ctx, SharedOptions{UploadBucket: "bad!"}, nil, factory); err == nil || calls != 0 {
		t.Fatal(err, calls)
	}
	if err := u.publish(ctx, sharedPublishOptions(), nil, factory); err != nil || calls != 1 {
		t.Fatal(err, calls)
	}
}
