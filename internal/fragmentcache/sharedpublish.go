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
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"

	"github.com/twentyideas/changesaga/internal/prepdiag"
)

const (
	sharedPublishBudget   = 30 * time.Second
	sharedPublishAttempts = 3
)

var (
	errSharedPublishRetry    = errors.New("retry conditional shared publication")
	ErrSharedPublishUnit     = errors.New("shared publication requires an owned committed fragment")
	ErrSharedPublishConflict = errors.New("shared immutable key contains different content")
	ErrSharedPublishRemote   = errors.New("shared publication S3 operation failed")
)

// SharedPublishS3Client is the concrete SDK-v2 surface required by publication.
// Injected clients must honor context cancellation, including response reads.
type SharedPublishS3Client interface {
	HeadObject(context.Context, *s3.HeadObjectInput, ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
	PutObject(context.Context, *s3.PutObjectInput, ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	GetObject(context.Context, *s3.GetObjectInput, ...func(*s3.Options)) (*s3.GetObjectOutput, error)
}

type sharedPublishRecord struct {
	key   string
	media string
	body  []byte
}

// SharedPublishUnit owns a single independently ready fragment. Its zero value
// cannot publish. It contains no Store handles or paths and is safe to reuse
// concurrently; eviction after capture cannot invalidate its owned bytes.
type SharedPublishUnit struct{ records [3]sharedPublishRecord }

// NewSharedPublishUnit copies an already materialized Descriptor+Body and an
// explicit immutable selected-tree context. The caller must have prepared or
// matched the descriptor against that captured tree. A committed tag is this
// caller contract, not evidence that live working files match HEAD. No raw
// ContextKey/HEAD-hint API can substitute for capture. Missing local prerequisites
// must be recomputed/refetched by the reconciler before calling this function.
func NewSharedPublishUnit(captured SnapshotContext, descriptor Descriptor, body []byte) (*SharedPublishUnit, error) {
	if captured.Source != nil {
		source := *captured.Source
		captured.Source = &source
	}
	if captured.Validate() != nil || captured.Snapshot.Kind != CommittedSnapshot ||
		(captured.Source != nil && captured.Source.Snapshot.Kind != CommittedSnapshot) {
		return nil, ErrSharedPublishUnit
	}
	// The context's renderer identifies the selected view, while each native
	// producer owns its descriptor renderer. Both validate independently.
	if supportedDescriptor(descriptor) != nil || int64(len(body)) > MaxSharedObjectBytes {
		return nil, ErrSharedPublishUnit
	}
	body = bytes.Clone(body)
	descriptor.Headers = append([]Header(nil), descriptor.Headers...)
	descriptor.Dependencies = append([]OutputDigest{}, descriptor.Dependencies...)
	if DigestOutput(body) != descriptor.Output {
		return nil, ErrSharedPublishUnit
	}
	contextKey, err := captured.Key()
	if err != nil {
		return nil, ErrSharedPublishUnit
	}
	entry := Entry{Version: IdentityVersion, Context: contextKey, Surface: descriptor.Surface, Input: descriptor.Input}
	descriptorBytes, err := json.MarshalIndent(descriptor, "", "  ")
	if err != nil {
		return nil, ErrSharedPublishUnit
	}
	entryBytes, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return nil, ErrSharedPublishUnit
	}
	descriptorBytes = append(descriptorBytes, '\n')
	entryBytes = append(entryBytes, '\n')
	if int64(len(descriptorBytes)) > MaxSharedRecordBytes || int64(len(entryBytes)) > MaxSharedRecordBytes {
		return nil, ErrSharedPublishUnit
	}
	objectKey, _ := SharedObjectKey(descriptor.Output)
	descriptorKey, _ := SharedDescriptorKey(descriptor.Input)
	entryKey, _ := SharedEntryKey(contextKey, descriptor.Surface)
	return &SharedPublishUnit{records: [3]sharedPublishRecord{
		{objectKey, SharedObjectMediaType, body},
		{descriptorKey, SharedRecordMediaType, descriptorBytes},
		{entryKey, SharedRecordMediaType, entryBytes},
	}}, nil
}

// Publish runs only as explicit background work. A nil client lazily loads the
// accepted standard AWS configuration after validating ownership/options. The
// caller must supply cancellation; all stages, config, retries and body reads
// share a maximum 30-second budget. There is no startup/foreground work here.
func (u *SharedPublishUnit) Publish(ctx context.Context, options SharedOptions, client SharedPublishS3Client) error {
	return u.publish(ctx, options, client, func(ctx context.Context, options SharedOptions) (SharedPublishS3Client, error) {
		return NewBackgroundS3Client(ctx, options)
	})
}

func (u *SharedPublishUnit) publish(ctx context.Context, options SharedOptions, client SharedPublishS3Client, factory func(context.Context, SharedOptions) (SharedPublishS3Client, error)) error {
	if u == nil || u.records[0].key == "" || u.records[1].key == "" || u.records[2].key == "" {
		return ErrSharedPublishUnit
	}
	return publishSharedRecords(ctx, options, client, factory, u.records[:], []string{"object", "descriptor", "entry"})
}

func publishSharedRecords(ctx context.Context, options SharedOptions, client SharedPublishS3Client, factory func(context.Context, SharedOptions) (SharedPublishS3Client, error), records []sharedPublishRecord, stages []string) error {
	if ctx.Done() == nil {
		return ErrSharedUploadContext
	}
	ctx, cancel := context.WithTimeout(ctx, sharedPublishBudget)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	options, err := NormalizeSharedOptions(options)
	if err != nil {
		return err
	}
	if options.UploadBucket == "" {
		return ErrSharedUploadDisabled
	}
	if client == nil {
		client, err = publicationClient(ctx, options, client, factory)
		if err != nil {
			return err
		}
		if client == nil {
			return ErrSharedPublishRemote
		}
	}
	for n, record := range records {
		key := record.key
		if options.UploadPrefix != "" {
			key = options.UploadPrefix + "/" + key
		}
		if err := record.publishSession(ctx, options, client, key); err != nil {
			return fmt.Errorf("shared publication %s: %w", stages[n], err)
		}
	}
	return nil
}

func sharedPublishSDKOptions(options *s3.Options) {
	// Each explicit operation has one SDK attempt. Only conditional 409 races
	// retry here, preserving the confirmed predecessor stages and same context.
	options.Retryer = aws.NopRetryer{}
	options.RetryMaxAttempts = 1
}

func (r sharedPublishRecord) publish(ctx context.Context, client SharedPublishS3Client, bucket, key string) error {
	ctx, diagEnd := prepdiag.Span(ctx, "sdk_record", "")
	defer diagEnd()
	sum := sha256.Sum256(r.body)
	checksum := base64.StdEncoding.EncodeToString(sum[:])
	for attempt := 0; attempt < sharedPublishAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		headCtx, headEnd := prepdiag.Span(ctx, "sdk_HEAD", "")
		head, err := client.HeadObject(headCtx, &s3.HeadObjectInput{Bucket: aws.String(bucket), Key: aws.String(key), ChecksumMode: types.ChecksumModeEnabled}, sharedPublishSDKOptions)
		headEnd()
		if err == nil && head != nil && aws.ToString(head.ChecksumSHA256) == checksum && head.ContentLength != nil && *head.ContentLength == int64(len(r.body)) && aws.ToString(head.ContentType) == r.media {
			prepdiag.Count(ctx, "sdk_reuse", 1)
			return ctx.Err()
		}
		if err != nil && sharedPublishStatus(err) != 404 && sharedPublishStatus(err) != 409 {
			return sharedPublishError(ctx, err)
		}
		if err == nil || sharedPublishStatus(err) == 404 {
			if err := ctx.Err(); err != nil {
				return err
			}
			putCtx, putEnd := prepdiag.Span(ctx, "sdk_PUT", "")
			_, err = client.PutObject(putCtx, &s3.PutObjectInput{
				Bucket: aws.String(bucket), Key: aws.String(key), Body: bytes.NewReader(r.body),
				ContentLength: aws.Int64(int64(len(r.body))), ContentType: aws.String(r.media),
				IfNoneMatch: aws.String("*"), ChecksumSHA256: aws.String(checksum), ChecksumAlgorithm: types.ChecksumAlgorithmSha256,
			}, sharedPublishSDKOptions)
			putEnd()
			if err == nil {
				prepdiag.Count(ctx, "sdk_put_success", 1)
				return ctx.Err()
			}
			if sharedPublishStatus(err) == 412 {
				err = r.compare(ctx, client, bucket, key, checksum)
				if !errors.Is(err, errSharedPublishRetry) {
					return err
				}
			} else if sharedPublishStatus(err) != 409 {
				return sharedPublishError(ctx, err)
			}
		}
		if attempt+1 < sharedPublishAttempts {
			timer := time.NewTimer(time.Duration(attempt+1) * 10 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	return fmt.Errorf("%w (conditional conflict attempt limit)", ErrSharedPublishRemote)
}

func (r sharedPublishRecord) compare(ctx context.Context, client SharedPublishS3Client, bucket, key, checksum string) error {
	ctx, diagEnd := prepdiag.Span(ctx, "sdk_GET_and_compare", "")
	defer diagEnd()
	if err := ctx.Err(); err != nil {
		return err
	}
	got, err := client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(bucket), Key: aws.String(key), ChecksumMode: types.ChecksumModeEnabled}, sharedPublishSDKOptions)
	if err != nil {
		if ctx.Err() == nil && sharedPublishStatus(err) == 409 {
			return errSharedPublishRetry
		}
		return sharedPublishError(ctx, err)
	}
	if got == nil || got.Body == nil {
		return ErrSharedPublishRemote
	}
	defer got.Body.Close()
	if aws.ToString(got.ContentType) != r.media || (got.ContentLength != nil && *got.ContentLength != int64(len(r.body))) || (got.ChecksumSHA256 != nil && *got.ChecksumSHA256 != checksum) {
		return ErrSharedPublishConflict
	}
	// Candidate length is already bounded; one extra byte detects oversized
	// existing data without trusting Content-Length or buffering an entire key.
	body, err := io.ReadAll(io.LimitReader(got.Body, int64(len(r.body))+1))
	if err != nil {
		return sharedPublishError(ctx, err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if !bytes.Equal(body, r.body) {
		return ErrSharedPublishConflict
	}
	return nil
}

func sharedPublishStatus(err error) int {
	var response interface{ HTTPStatusCode() int }
	if errors.As(err, &response) {
		return response.HTTPStatusCode()
	}
	return 0
}

func sharedPublishError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// Never retain raw SDK/provider errors: credential-process output, request
	// URLs and response bodies can contain secrets. Numeric status is observable.
	if status := sharedPublishStatus(err); status != 0 {
		return fmt.Errorf("%w (HTTP %d)", ErrSharedPublishRemote, status)
	}
	return ErrSharedPublishRemote
}
