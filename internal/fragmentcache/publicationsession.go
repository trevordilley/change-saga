package fragmentcache

import (
	"context"
	"crypto/sha256"
	"fmt"
	"reflect"
	"sync"

	"github.com/twentyideas/changesaga/internal/prepdiag"
)

type publicationSessionKey struct{}

// BeginPublicationSession owns one publisher's configured clients and confirmed
// immutable records. A successful path is not HEADed again in that session.
// Failed/canceled operations never become confirmations. New bodies at a known
// key remain conflicts; callers still publish dependencies before Ready.
func BeginPublicationSession(ctx context.Context) (context.Context, func()) {
	if _, ok := ctx.Value(publicationSessionKey{}).(*publicationSession); ok {
		return ctx, func() {}
	}
	s := &publicationSession{clients: map[publicationAuthority]SharedPublishS3Client{}, confirmed: map[publicationRecordIdentity]publicationContent{}, authorities: map[publicationAuthority]SharedPublishS3Client{}}
	return context.WithValue(ctx, publicationSessionKey{}, s), func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.closed = true
		s.clients = nil
		s.confirmed = nil
		s.authorities = nil
	}
}

type publicationAuthority struct {
	bucket, prefix, region string
	client                 uintptr
	clientType             string
}
type publicationRecordIdentity struct {
	authority publicationAuthority
	key       string
}
type publicationContent struct {
	hash  [32]byte
	size  int
	media string
}
type publicationSession struct {
	mu          sync.Mutex
	closed      bool
	clients     map[publicationAuthority]SharedPublishS3Client
	confirmed   map[publicationRecordIdentity]publicationContent
	authorities map[publicationAuthority]SharedPublishS3Client
}

const confirmedPublicationLimit = 16384

func publicationClient(ctx context.Context, o SharedOptions, c SharedPublishS3Client, factory func(context.Context, SharedOptions) (SharedPublishS3Client, error)) (SharedPublishS3Client, error) {
	if c != nil {
		return c, nil
	}
	s, _ := ctx.Value(publicationSessionKey{}).(*publicationSession)
	if s == nil {
		return factory(ctx, o)
	}
	a := publicationAuthority{bucket: o.UploadBucket, prefix: o.UploadPrefix, region: o.UploadRegion}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return factory(ctx, o)
	}
	if c = s.clients[a]; c != nil {
		return c, nil
	}
	var err error
	c, err = factory(ctx, o)
	if err == nil && c != nil && ctx.Err() == nil {
		s.clients[a] = c
	}
	return c, err
}
func (r sharedPublishRecord) publishSession(ctx context.Context, o SharedOptions, c SharedPublishS3Client, key string) error {
	s, _ := ctx.Value(publicationSessionKey{}).(*publicationSession)
	v := reflect.ValueOf(c)
	if s == nil || !v.IsValid() || v.Kind() != reflect.Pointer {
		return r.publish(ctx, c, o.UploadBucket, key)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	id := publicationRecordIdentity{publicationAuthority{o.UploadBucket, o.UploadPrefix, o.UploadRegion, v.Pointer(), v.Type().String()}, key}
	content := publicationContent{sha256.Sum256(r.body), len(r.body), r.media}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return r.publish(ctx, c, o.UploadBucket, key)
	}
	// Hold explicit clients while their pointer identities are remembered.
	if len(s.authorities) >= 32 && s.authorities[id.authority] == nil {
		clear(s.confirmed)
		clear(s.authorities)
	}
	s.authorities[id.authority] = c
	if old, ok := s.confirmed[id]; ok {
		if old != content {
			return fmt.Errorf("%w: confirmed immutable record changed", ErrSharedPublishConflict)
		}
		prepdiag.Count(ctx, "sdk_confirmed_reuse", 1)
		return ctx.Err()
	}
	if err := r.publish(ctx, c, o.UploadBucket, key); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(s.confirmed) >= confirmedPublicationLimit {
		clear(s.confirmed)
	}
	s.confirmed[id] = content
	return nil
}

// PublicationClient resolves a publisher client once per configured session.
// Standard SDK credential refresh remains active; endpoint/region settings are
// fixed for the publisher lifetime rather than reloaded for every artifact.
func PublicationClient(ctx context.Context, options SharedOptions, client SharedPublishS3Client) (SharedPublishS3Client, error) {
	return publicationClient(ctx, options, client, func(ctx context.Context, options SharedOptions) (SharedPublishS3Client, error) {
		return NewBackgroundS3Client(ctx, options)
	})
}
