package fragmentcache

import (
	"bytes"
	"context"
	"errors"
	"mime"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

var ErrSharedPublishRecord = errors.New("shared publication requires a valid owned artifact record")

// SharedPublishRecord owns one explicitly addressed derived artifact, such as a
// hosted bootstrap or route-ready receipt. It is not a native Descriptor or a
// claim that a selected website is complete. The caller owns its schema and
// must publish its prerequisites before advertising readiness.
type SharedPublishRecord struct{ record sharedPublishRecord }

// NewSharedPublishRecord copies exact bytes and finite response media. Key is
// relative to SharedOptions.UploadPrefix, not a URL or a local filename. It is
// a raw S3 key: literal percent, question and hash characters remain literal;
// URL escaping belongs to the delivery adapter, not this storage boundary.
// Publication uses the same immutable checksum/conditional-write protocol as
// native fragment records; existing different bytes are never overwritten.
func NewSharedPublishRecord(key, contentType string, body []byte) (*SharedPublishRecord, error) {
	if !validSharedRecordKey(key) || int64(len(body)) > MaxSharedObjectBytes || len(contentType) > 1024 || strings.IndexFunc(contentType, unicode.IsControl) >= 0 {
		return nil, ErrSharedPublishRecord
	}
	media, _, err := mime.ParseMediaType(contentType)
	if err != nil || !strings.Contains(media, "/") {
		return nil, ErrSharedPublishRecord
	}
	return &SharedPublishRecord{record: sharedPublishRecord{key: key, media: contentType, body: bytes.Clone(body)}}, nil
}

func validSharedRecordKey(key string) bool {
	if key == "" || len(key) > 1024 || !utf8.ValidString(key) || strings.HasPrefix(key, "/") || strings.HasSuffix(key, "/") || path.Clean(key) != key || strings.Contains(key, "\\") || strings.IndexFunc(key, unicode.IsControl) >= 0 {
		return false
	}
	return key != "." && key != ".." && !strings.HasPrefix(key, "../")
}

// Publish is cancellable background work, with the existing 30-second total
// budget and standard lazy SDK configuration when client is nil. This helper
// has no cache handle, lock, source read, or foreground request integration.
func (r *SharedPublishRecord) Publish(ctx context.Context, options SharedOptions, client SharedPublishS3Client) error {
	return r.publish(ctx, options, client, func(ctx context.Context, options SharedOptions) (SharedPublishS3Client, error) {
		return NewBackgroundS3Client(ctx, options)
	})
}

func (r *SharedPublishRecord) publish(ctx context.Context, options SharedOptions, client SharedPublishS3Client, factory func(context.Context, SharedOptions) (SharedPublishS3Client, error)) error {
	if r == nil || r.record.key == "" {
		return ErrSharedPublishRecord
	}
	if ctx.Done() == nil {
		return ErrSharedUploadContext
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	var err error
	options, err = NormalizeSharedOptions(options)
	if err != nil {
		return err
	}
	if options.UploadPrefix != "" && len(options.UploadPrefix)+1+len(r.record.key) > 1024 {
		return ErrSharedPublishRecord
	}
	return publishSharedRecords(ctx, options, client, factory, []sharedPublishRecord{r.record}, []string{"artifact"})
}
