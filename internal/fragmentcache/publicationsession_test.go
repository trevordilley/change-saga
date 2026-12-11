package fragmentcache

import (
	"context"
	"errors"
	"testing"
)

func TestPublicationSessionConfirmsOnceAndRetainsConflicts(t *testing.T) {
	ctx, end := BeginPublicationSession(sharedPublishContext(t))
	defer end()
	record, err := NewSharedPublishRecord("site/shared.js", "application/javascript", []byte("same immutable bytes"))
	if err != nil {
		t.Fatal(err)
	}
	client := sharedPublishNewFake()
	options := sharedPublishOptions()
	for range 20 {
		if err = record.Publish(ctx, options, client); err != nil {
			t.Fatal(err)
		}
	}
	sharedPublishRequireTrace(t, client, []string{"HEAD " + sharedPublishKey("site/shared.js"), "PUT " + sharedPublishKey("site/shared.js")})
	changed, _ := NewSharedPublishRecord("site/shared.js", "application/javascript", []byte("changed bytes"))
	if err = changed.Publish(ctx, options, client); !errors.Is(err, ErrSharedPublishConflict) {
		t.Fatalf("confirmed key overwritten: %v", err)
	}
	// A separate storage authority must perform its own real publication.
	other := sharedPublishNewFake()
	if err = record.Publish(ctx, options, other); err != nil {
		t.Fatal(err)
	}
	sharedPublishRequireTrace(t, other, []string{"HEAD " + sharedPublishKey("site/shared.js"), "PUT " + sharedPublishKey("site/shared.js")})
	end()
	client.trace = nil
	if err = record.Publish(ctx, options, client); err != nil {
		t.Fatal(err)
	}
	sharedPublishRequireTrace(t, client, []string{"HEAD " + sharedPublishKey("site/shared.js")})
}

func TestPublicationSessionDoesNotRememberFailedOrCanceledUpload(t *testing.T) {
	ctx, end := BeginPublicationSession(sharedPublishContext(t))
	defer end()
	client := sharedPublishNewFake()
	options := sharedPublishOptions()
	r, _ := NewSharedPublishRecord("site/a", "text/plain", []byte("a"))
	fail := errors.New("upload failed")
	client.fail = func(method, key string) error {
		if method == "PUT" {
			return fail
		}
		return nil
	}
	if err := r.Publish(ctx, options, client); err == nil {
		t.Fatal("failed PUT accepted")
	}
	client.fail = nil
	client.trace = nil
	if err := r.Publish(ctx, options, client); err != nil {
		t.Fatal(err)
	}
	sharedPublishRequireTrace(t, client, []string{"HEAD " + sharedPublishKey("site/a"), "PUT " + sharedPublishKey("site/a")})
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := r.Publish(canceled, options, client); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
