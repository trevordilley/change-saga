package fragmentcache

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestSharedPublishRecordOwnsBytesAndUsesImmutableProtocol(t *testing.T) {
	body := []byte("<!doctype html><title>Hosted bootstrap</title>")
	want := bytes.Clone(body)
	const key = "sites/context:v1:sha256:abc/bootstrap/index.html"
	const media = "text/html; charset=utf-8"
	record, err := NewSharedPublishRecord(key, media, body)
	if err != nil {
		t.Fatal(err)
	}
	body[0] = '!'
	client := sharedPublishNewFake()
	options := sharedPublishOptions()
	fullKey := sharedPublishKey(key)
	ctx := sharedPublishContext(t)
	if err = record.Publish(ctx, options, client); err != nil {
		t.Fatal(err)
	}
	sharedPublishRequireTrace(t, client, []string{"HEAD " + fullKey, "PUT " + fullKey})
	if got := client.objects[fullKey]; !bytes.Equal(got.body, want) || got.media != media {
		t.Fatal("artifact bytes/media were not owned exactly")
	}
	client.trace = nil
	if err = record.Publish(ctx, options, client); err != nil {
		t.Fatal(err)
	}
	sharedPublishRequireTrace(t, client, []string{"HEAD " + fullKey})
	client.trace = nil
	client.noChecksum = true
	if err = record.Publish(ctx, options, client); err != nil {
		t.Fatal(err)
	}
	sharedPublishRequireTrace(t, client, []string{"HEAD " + fullKey, "PUT " + fullKey, "GET " + fullKey})
	conflict, err := NewSharedPublishRecord(key, media, []byte("different bootstrap"))
	if err != nil {
		t.Fatal(err)
	}
	if err = conflict.Publish(ctx, options, client); !errors.Is(err, ErrSharedPublishConflict) {
		t.Fatalf("conflicting artifact was not refused: %v", err)
	}
	if !bytes.Equal(client.objects[fullKey].body, want) {
		t.Fatal("immutable artifact was overwritten")
	}
}

func TestSharedPublishRecordValidationPrecedesConfiguration(t *testing.T) {
	for _, key := range []string{"", ".", "..", "/site/a", "site/", "site//a", "site/../a", "../site", "site/./a", "https://host/site", "site\\a", "site/\x00a", "site/\na", strings.Repeat("k", 1025)} {
		if _, err := NewSharedPublishRecord(key, "text/html", nil); !errors.Is(err, ErrSharedPublishRecord) {
			t.Errorf("invalid key %q admitted: %v", key, err)
		}
	}
	for _, media := range []string{"", "text", "text/html\r\nX-Header: injected", "text/html; broken="} {
		if _, err := NewSharedPublishRecord("site/a", media, nil); !errors.Is(err, ErrSharedPublishRecord) {
			t.Errorf("invalid media %q admitted: %v", media, err)
		}
	}
	if _, err := NewSharedPublishRecord("site/large", "application/octet-stream", make([]byte, MaxSharedObjectBytes+1)); !errors.Is(err, ErrSharedPublishRecord) {
		t.Fatal("oversized artifact admitted")
	}
	calls := 0
	factory := func(context.Context, SharedOptions) (SharedPublishS3Client, error) {
		calls++
		return nil, errors.New("unexpected discovery")
	}
	for _, record := range []*SharedPublishRecord{nil, {}} {
		if err := record.publish(context.Background(), SharedOptions{UploadBucket: "bad!"}, nil, factory); !errors.Is(err, ErrSharedPublishRecord) {
			t.Fatal(err)
		}
	}
	record, err := NewSharedPublishRecord("site/a", "text/html", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = record.publish(context.Background(), sharedPublishOptions(), nil, factory); !errors.Is(err, ErrSharedUploadContext) {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if err = record.publish(canceled, sharedPublishOptions(), nil, factory); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	ctx := sharedPublishContext(t)
	if err = record.publish(ctx, SharedOptions{}, nil, factory); !errors.Is(err, ErrSharedUploadDisabled) {
		t.Fatal(err)
	}
	if err = record.publish(ctx, SharedOptions{UploadBucket: "test-bucket", UploadPrefix: strings.Repeat("p", 1024)}, nil, factory); !errors.Is(err, ErrSharedPublishRecord) {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatal("invalid/disabled/canceled artifact invoked configuration")
	}
	client := sharedPublishNewFake()
	options := sharedPublishOptions()
	options.UploadPrefix += "///"
	if err = record.Publish(ctx, options, client); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(client.trace, []string{"HEAD " + sharedPublishKey("site/a"), "PUT " + sharedPublishKey("site/a")}) {
		t.Fatal("artifact changed canonical upload-prefix semantics", client.trace)
	}
}

func TestSharedPublishRecordRetainsOpaqueObjectKeyCharacters(t *testing.T) {
	client := sharedPublishNewFake()
	for _, key := range []string{"site/space name.html", "site/diagram%25.svg", "site/question?.html", "site/hash#.html", "site/%2e%2e/a", "site/日本語.html"} {
		body := []byte("exact opaque key: " + key)
		record, err := NewSharedPublishRecord(key, "text/html; charset=utf-8", body)
		if err != nil {
			t.Fatalf("literal object key %q refused: %v", key, err)
		}
		if err = record.Publish(sharedPublishContext(t), sharedPublishOptions(), client); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(client.objects[sharedPublishKey(key)].body, body) {
			t.Fatalf("storage normalized or decoded literal key %q", key)
		}
	}
}
