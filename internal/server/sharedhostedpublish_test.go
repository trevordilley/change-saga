package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

type hostedPublishStatus int

func (e hostedPublishStatus) Error() string       { return "private provider diagnostic" }
func (e hostedPublishStatus) HTTPStatusCode() int { return int(e) }

type hostedPublishObject struct {
	body  []byte
	media string
}
type hostedPublishClient struct {
	objects   map[string]hostedPublishObject
	puts      []string
	failKey   string
	cancelKey string
	cancel    context.CancelFunc
}

func hostedPublishChecksum(body []byte) string {
	sum := sha256.Sum256(body)
	return base64.StdEncoding.EncodeToString(sum[:])
}
func (c *hostedPublishClient) HeadObject(ctx context.Context, in *s3.HeadObjectInput, _ ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	key := aws.ToString(in.Key)
	if key == c.cancelKey && c.cancel != nil {
		c.cancel()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if key == c.failKey {
		return nil, hostedPublishStatus(500)
	}
	object, ok := c.objects[key]
	if !ok {
		return nil, hostedPublishStatus(404)
	}
	return &s3.HeadObjectOutput{ContentLength: aws.Int64(int64(len(object.body))), ContentType: aws.String(object.media), ChecksumSHA256: aws.String(hostedPublishChecksum(object.body))}, nil
}
func (c *hostedPublishClient) PutObject(ctx context.Context, in *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key := aws.ToString(in.Key)
	if _, ok := c.objects[key]; ok {
		return nil, hostedPublishStatus(412)
	}
	body, err := io.ReadAll(in.Body)
	if err != nil {
		return nil, err
	}
	if aws.ToString(in.IfNoneMatch) != "*" || aws.ToString(in.ChecksumSHA256) != hostedPublishChecksum(body) || in.ChecksumAlgorithm != types.ChecksumAlgorithmSha256 || aws.ToInt64(in.ContentLength) != int64(len(body)) {
		panic("publisher bypassed accepted immutable protocol")
	}
	c.objects[key] = hostedPublishObject{bytes.Clone(body), aws.ToString(in.ContentType)}
	c.puts = append(c.puts, key)
	return &s3.PutObjectOutput{}, nil
}
func (c *hostedPublishClient) GetObject(ctx context.Context, in *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	object, ok := c.objects[aws.ToString(in.Key)]
	if !ok {
		return nil, hostedPublishStatus(404)
	}
	return &s3.GetObjectOutput{Body: io.NopCloser(bytes.NewReader(object.body)), ContentLength: aws.Int64(int64(len(object.body))), ContentType: aws.String(object.media), ChecksumSHA256: aws.String(hostedPublishChecksum(object.body))}, nil
}
func newHostedPublishClient() *hostedPublishClient {
	return &hostedPublishClient{objects: map[string]hostedPublishObject{}}
}

func TestSharedHostedPublicationOrdersPrerequisitesAndOwnsBytes(t *testing.T) {
	f := newSharedHostedFixture(t)
	p := SurfacePreparer{}
	projection, err := p.PrepareSharedHosted(t.Context(), f.Context, f.Specs, "/org/repo/")
	if err != nil {
		t.Fatal(err)
	}
	ready := f.ready(t, p, projection, "/plans")[0]
	mapKey := func(path string) (string, error) { return "site/" + strings.TrimPrefix(path, "/org/repo/"), nil }
	fullKey := func(path string) string { k, _ := mapKey(path); return "team/" + k }
	wantBody := bytes.Clone(ready.Objects[0].Result.Body)
	changed := false
	publication, err := NewSharedHostedPublication(f.Context, projection, ready, func(path string) (string, error) {
		if !changed {
			ready.Objects[0].Result.Body[0] ^= 1
			changed = true
		}
		return mapKey(path)
	})
	ready.Objects[0].Result.Body[0] ^= 1
	if err != nil {
		t.Fatal(err)
	}
	// Construction freezes native/delivery bytes before caller buffers change.
	ready.Objects[0].Result.Body = append(bytes.Clone(ready.Objects[0].Result.Body), ' ')
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	options := fragmentcache.SharedOptions{UploadBucket: "test-bucket", UploadPrefix: "team"}
	client := newHostedPublishClient()
	client.failKey = fullKey(ready.Objects[0].Path)
	if err = publication.Publish(ctx, options, client); !errors.Is(err, fragmentcache.ErrSharedPublishRemote) {
		t.Fatal("mandatory failure not propagated", err)
	}
	receiptKey, entryKey := fullKey(ready.Receipt.Path), fullKey(ready.Entry.Path)
	if _, ok := client.objects[receiptKey]; ok {
		t.Fatal("ready receipt advertised before prerequisite")
	}
	if _, ok := client.objects[entryKey]; ok {
		t.Fatal("entry advertised before prerequisite")
	}
	for _, a := range projection.Artifacts() {
		if _, ok := client.objects[fullKey(a.Path)]; !ok {
			t.Fatal("common bootstrap not published first", a.Path)
		}
	}
	client.failKey = ""
	if err = publication.Publish(ctx, options, client); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(client.objects[fullKey(ready.Objects[0].Path)].body, wantBody) {
		t.Fatal("caller mutation escaped owned publication")
	}
	if len(client.puts) < 2 || client.puts[len(client.puts)-2] != receiptKey || client.puts[len(client.puts)-1] != entryKey {
		t.Fatal("ready receipt and entry were not last", client.puts)
	}
	count := len(client.puts)
	if err = publication.Publish(ctx, options, client); err != nil || len(client.puts) != count {
		t.Fatal("verified immutable objects were rewritten", err)
	}
	for _, a := range projection.Artifacts() {
		if client.objects[fullKey(a.Path)].media != a.Result.MediaType {
			t.Fatal("bootstrap MIME lost", a.Path)
		}
	}
	// Existing conflicting bytes must remain unchanged and prevent readiness.
	conflict := newHostedPublishClient()
	conflictKey := fullKey(ready.Objects[0].Path)
	conflict.objects[conflictKey] = hostedPublishObject{[]byte("different immutable object"), "text/plain"}
	if err = publication.Publish(ctx, options, conflict); !errors.Is(err, fragmentcache.ErrSharedPublishConflict) {
		t.Fatal("immutable conflict not refused", err)
	}
	if string(conflict.objects[conflictKey].body) != "different immutable object" {
		t.Fatal("conflict was overwritten")
	}
	if _, ok := conflict.objects[receiptKey]; ok {
		t.Fatal("conflict still advertised ready route")
	}
	// Cancellation during a predecessor cannot advertise its successor.
	canceled := newHostedPublishClient()
	stopCtx, stop := context.WithCancel(t.Context())
	canceled.cancel = stop
	canceled.cancelKey = conflictKey
	if err = publication.Publish(stopCtx, options, canceled); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation lost", err)
	}
	if _, ok := canceled.objects[receiptKey]; ok {
		t.Fatal("canceled publication advertised readiness")
	}
	if err = publication.Publish(context.Background(), options, newHostedPublishClient()); !errors.Is(err, fragmentcache.ErrSharedUploadContext) {
		t.Fatal("uncancellable background publication admitted", err)
	}
}

func TestSharedHostedPublicationRejectsEditedArtifactsBeforeIO(t *testing.T) {
	f := newSharedHostedFixture(t)
	p := SurfacePreparer{}
	projection, err := p.PrepareSharedHosted(t.Context(), f.Context, f.Specs, "/repo/")
	if err != nil {
		t.Fatal(err)
	}
	ready := f.ready(t, p, projection, "/plans")[0]
	mapKey := func(path string) (string, error) { return strings.TrimPrefix(path, "/"), nil }
	for _, name := range []string{"context", "config", "bootstrap", "mandatory-body", "mandatory-path", "ready-body", "entry", "foreign-catalog", "key-collision", "key-error"} {
		t.Run(name, func(t *testing.T) {
			c, view, r := f.Context, projection, ready
			mapper := mapKey
			r.Objects = append([]StaticRequestArtifact{}, ready.Objects...)
			switch name {
			case "context":
				c.Snapshot.Commit = strings.Repeat("b", 40)
			case "config":
				copy := *view.Requests.Config.Hosted
				copy.Routes = nil
				view.Requests.Config.Hosted = &copy
			case "bootstrap":
				view.Provider.Result.Body = append(bytes.Clone(view.Provider.Result.Body), ' ')
			case "mandatory-body":
				r.Objects[0].Result.Body = append(bytes.Clone(r.Objects[0].Result.Body), ' ')
			case "mandatory-path":
				r.Objects[0].Path = "/repo/wrong.bin"
			case "ready-body":
				r.Receipt.Result.Body = append(bytes.Clone(r.Receipt.Result.Body), ' ')
			case "entry":
				copy := *r.Entry
				copy.Path = "/repo/elsewhere/index.html"
				r.Entry = &copy
			case "foreign-catalog":
				r.catalogInput = f.Assets[0].Spec.InputFingerprint
			case "key-collision":
				mapper = func(string) (string, error) { return "same-key", nil }
			case "key-error":
				mapper = func(string) (string, error) { return "", errors.New("private mapping detail") }
			}
			if _, err := NewSharedHostedPublication(c, view, r, mapper); err == nil {
				t.Fatal("edited/ambiguous publication admitted")
			}
		})
	}
}

// This is a v1 catalog/namespace guard, not a claim to reproduce a native
// acquisition failure. The native fixture supplies the later owned spec/result;
// omitting that spec represents what v1 has when initial Describe did not finish.
func TestSharedHostedInitiallyUndescribedSelectionRequiresNewView(t *testing.T) {
	f := newSharedHostedFixture(t)
	p := SurfacePreparer{}
	initial := []SurfaceSpec{}
	for _, spec := range f.Specs {
		if spec.LogicalPath != "/plans/work" {
			initial = append(initial, spec)
		}
	}
	old, err := p.PrepareSharedHosted(t.Context(), f.Context, initial, "/repo/v1/")
	if err != nil {
		t.Fatal(err)
	}
	oldInitializer := bytes.Clone(old.Requests.Initializer.Result.Body)
	request, err := NativeStaticRequest(f.Pages["/plans/work"][0].Spec.SurfaceRequest)
	if err != nil {
		t.Fatal(err)
	}
	key, _ := request.Key()
	for _, ref := range old.Requests.Config.Hosted.Routes {
		if ref.Key == key {
			t.Fatal("initially undescribed route was advertised")
		}
	}
	lateUnits := append(append([]SharedHostedUnit{}, f.Pages["/plans/work"]...), f.Assets...)
	if _, err = p.PrepareSharedHostedReady(t.Context(), f.Context, old, request, SharedHostedReadyOptions{Units: lateUnits}); err == nil || !strings.Contains(err.Error(), "outside captured hosted catalog") {
		t.Fatal("v1 silently admitted an initially missing selection", err)
	}
	mapKey := func(path string) (string, error) { return strings.TrimPrefix(path, "/"), nil }
	options := fragmentcache.SharedOptions{UploadBucket: "test-bucket", UploadPrefix: "team"}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	client := newHostedPublishClient()
	oldReady := f.ready(t, p, old, "/plans")[0]
	publication, err := NewSharedHostedPublication(f.Context, old, oldReady, mapKey)
	if err != nil {
		t.Fatal(err)
	}
	if err = publication.Publish(ctx, options, client); err != nil {
		t.Fatal(err)
	}
	launcherKey := "team" + old.Navigation.Launcher.Path
	oldLauncher := client.objects[launcherKey]
	// A larger catalog at the same context/base changes launcher bytes. It must
	// conflict, retaining the old launcher and never advertising the late route.
	expanded, err := p.PrepareSharedHosted(t.Context(), f.Context, f.Specs, "/repo/v1/")
	if err != nil {
		t.Fatal(err)
	}
	expandedReady := f.ready(t, p, expanded, "/plans/work")[0]
	replacement, err := NewSharedHostedPublication(f.Context, expanded, expandedReady, mapKey)
	if err != nil {
		t.Fatal(err)
	}
	if err = replacement.Publish(ctx, options, client); !errors.Is(err, fragmentcache.ErrSharedPublishConflict) {
		t.Fatal("same-base bootstrap was overwritten", err)
	}
	if !bytes.Equal(client.objects[launcherKey].body, oldLauncher.body) {
		t.Fatal("old view launcher changed")
	}
	if _, ok := client.objects["team"+expandedReady.Receipt.Path]; ok {
		t.Fatal("conflicting bootstrap advertised new readiness")
	}
	// The existing v1 recovery path is a fresh immutable view prefix. The native
	// descriptor/output stays unchanged and the older link remains the old view.
	fresh, err := p.PrepareSharedHosted(t.Context(), f.Context, f.Specs, "/repo/v2/")
	if err != nil {
		t.Fatal(err)
	}
	freshReady := f.ready(t, p, fresh, "/plans/work")[0]
	recovered, err := NewSharedHostedPublication(f.Context, fresh, freshReady, mapKey)
	if err != nil {
		t.Fatal(err)
	}
	if err = recovered.Publish(ctx, options, client); err != nil {
		t.Fatal(err)
	}
	if fresh.Context != old.Context {
		t.Fatal("test unexpectedly changed captured native context")
	}
	if !bytes.Equal(old.Requests.Initializer.Result.Body, oldInitializer) || !bytes.Equal(client.objects[launcherKey].body, oldLauncher.body) {
		t.Fatal("late description mutated original bootstrap")
	}
	if _, ok := client.objects["team"+freshReady.Entry.Path]; !ok {
		t.Fatal("new immutable view lacks recovered entry")
	}
	var receipt SharedHostedReadyReceipt
	if err = json.Unmarshal(freshReady.Receipt.Result.Body, &receipt); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range receipt.Entries {
		if entry.Key == key {
			found = true
			if entry.ExpectedInput != f.Pages["/plans/work"][0].Spec.InputFingerprint || entry.Descriptor.Output != f.Pages["/plans/work"][0].Result.OutputDigest {
				t.Fatal("recovery changed native input/output")
			}
		}
	}
	if !found {
		t.Fatal("reconciled view lacks exact native route")
	}
}
