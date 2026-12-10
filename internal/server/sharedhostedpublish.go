package server

// This is ordering/ownership glue, not another conditional-write engine.
import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

var ErrSharedHostedPublication = errors.New("hosted publication requires unchanged owned delivery artifacts")

// The process-local binding seals mutable Go result fields before they can be
// handed to background publication. It is not a shared native descriptor field.
func sharedHostedPublicationBinding(contextKey fragmentcache.ContextKey, extra any, artifacts []StaticRequestArtifact) (fragmentcache.OutputDigest, error) {
	type receipt struct {
		Path       string
		Descriptor fragmentcache.Descriptor
		Output     fragmentcache.OutputDigest
		Status     int
		Media      string
		Headers    []fragmentcache.Header
	}
	receipts := make([]receipt, 0, len(artifacts))
	for _, a := range artifacts {
		if !staticHTMXCompletedReceipt(a.Result) {
			return "", ErrSharedHostedPublication
		}
		r := a.Result
		receipts = append(receipts, receipt{a.Path, *r.descriptor, r.OutputDigest, r.Status, r.MediaType, r.Headers})
	}
	body, err := json.Marshal(struct {
		Context   fragmentcache.ContextKey
		Extra     any
		Artifacts []receipt
	}{contextKey, extra, receipts})
	if err != nil {
		return "", ErrSharedHostedPublication
	}
	return fragmentcache.DigestOutput(body), nil
}

type sharedHostedPublicationRecord struct {
	record     *fragmentcache.SharedPublishRecord
	key, stage string
}

// SharedHostedPublication owns a prevalidated, detached delivery sequence. It
// includes common bootstrap, mandatory objects, ready receipt and public entry
// in that order. Its zero value cannot publish. It has no source/cache handles.
type SharedHostedPublication struct {
	records []sharedHostedPublicationRecord
}

// NewSharedHostedPublication freezes one ready route and its prerequisite
// bootstrap. KeyForPath must synchronously return the actual S3 key relative to
// SharedOptions.UploadPrefix for each explicit rooted HTTP artifact path. The
// origin/gateway mount must agree with that mapping; no URL is guessed here.
// Keys/bytes/media are copied before any SDK discovery or network operation.
func NewSharedHostedPublication(captured fragmentcache.SnapshotContext, projection SharedHostedProjection, ready SharedHostedReady, keyForPath func(string) (string, error)) (*SharedHostedPublication, error) {
	key, err := sharedHostedContext(captured)
	if err != nil || key != projection.Context || keyForPath == nil || projection.Requests.Config.Hosted == nil || projection.Requests.Config.Hosted.Context != key {
		return nil, ErrSharedHostedPublication
	}
	common := projection.Artifacts()
	binding, err := sharedHostedPublicationBinding(key, projection.Requests.Config, common)
	if err != nil || binding != projection.binding || projection.binding == "" {
		return nil, ErrSharedHostedPublication
	}
	if projection.Requests.Initializer.Result.descriptor == nil || ready.catalogInput != projection.Requests.Initializer.Result.descriptor.Input {
		return nil, ErrSharedHostedPublication
	}
	delivery := ready.Artifacts()
	binding, err = sharedHostedPublicationBinding(key, ready.catalogInput, delivery)
	if err != nil || binding != ready.binding || ready.binding == "" {
		return nil, ErrSharedHostedPublication
	}
	stages := make([]string, len(delivery))
	for i := range stages {
		stages[i] = "prerequisite"
	}
	index := len(stages) - 1
	if ready.Entry != nil {
		stages[index] = "entry"
		index--
	}
	stages[index] = "ready receipt"
	return newSharedHostedPublicationArtifacts(projection, delivery, stages, keyForPath)
}

// NewSharedHostedBootstrapPublication publishes a progressive launcher before
// any owner has described inputs or completed a native route.
func NewSharedHostedBootstrapPublication(captured fragmentcache.SnapshotContext, projection SharedHostedProjection, keyForPath func(string) (string, error)) (*SharedHostedPublication, error) {
	key, err := sharedHostedContext(captured)
	if err != nil || key != projection.Context {
		return nil, ErrSharedHostedPublication
	}
	return newSharedHostedPublicationArtifacts(projection, nil, nil, keyForPath)
}

// NewSharedHostedSelectionPublication publishes an exact need before Describe.
func NewSharedHostedSelectionPublication(captured fragmentcache.SnapshotContext, projection SharedHostedProjection, selection SharedHostedSelectionProjection, keyForPath func(string) (string, error)) (*SharedHostedPublication, error) {
	key, err := sharedHostedContext(captured)
	if err != nil || key != projection.Context {
		return nil, ErrSharedHostedPublication
	}
	if err = sharedHostedValidateSelection(projection, selection); err != nil {
		return nil, err
	}
	stages := []string{"selection declaration"}
	if selection.Entry != nil {
		stages = append(stages, "pending entry")
	}
	return newSharedHostedPublicationArtifacts(projection, selection.Artifacts(), stages, keyForPath)
}

// NewSharedHostedInputBindingPublication orders declaration before owned input.
func NewSharedHostedInputBindingPublication(captured fragmentcache.SnapshotContext, projection SharedHostedProjection, selection SharedHostedSelectionProjection, binding SharedHostedInputBindingProjection, keyForPath func(string) (string, error)) (*SharedHostedPublication, error) {
	key, err := sharedHostedContext(captured)
	if err != nil || key != projection.Context {
		return nil, ErrSharedHostedPublication
	}
	if err = sharedHostedValidateSelection(projection, selection); err != nil {
		return nil, err
	}
	refs := map[string]SharedHostedRoute{selection.Declaration.Route.Key: selection.Declaration.Route}
	if err = sharedHostedValidateInputBindingWithRefs(projection, binding, refs); err != nil {
		return nil, err
	}
	delivery := selection.Artifacts()
	stages := []string{"selection declaration"}
	if selection.Entry != nil {
		stages = append(stages, "pending entry")
	}
	delivery = append(delivery, binding.Artifact)
	stages = append(stages, "input binding")
	return newSharedHostedPublicationArtifacts(projection, delivery, stages, keyForPath)
}
func newSharedHostedPublicationArtifacts(projection SharedHostedProjection, delivery []StaticRequestArtifact, stages []string, keyForPath func(string) (string, error)) (*SharedHostedPublication, error) {
	if keyForPath == nil || len(stages) != len(delivery) {
		return nil, ErrSharedHostedPublication
	}
	if err := sharedHostedValidateProjection(projection); err != nil {
		return nil, err
	}
	common := projection.Artifacts()
	var err error
	// Detach every body before invoking a caller-supplied placement callback.
	// That callback cannot change a later record by reusing an original buffer.
	for i := range common {
		common[i].Result.Body = bytes.Clone(common[i].Result.Body)
	}
	for i := range delivery {
		delivery[i].Result.Body = bytes.Clone(delivery[i].Result.Body)
	}
	base := projection.Requests.Config.BasePath
	objectBase := projection.Requests.Config.ObjectBasePath
	publication := &SharedHostedPublication{}
	type placed struct {
		output fragmentcache.OutputDigest
		media  string
	}
	keys := map[string]placed{}
	add := func(a StaticRequestArtifact, stage string) error {
		if !(strings.HasPrefix(a.Path, base) && a.Path != base) && !(stage == "prerequisite" && objectBase != "" && strings.HasPrefix(a.Path, objectBase) && a.Path != objectBase) {
			return ErrSharedHostedPublication
		}
		objectKey, e := keyForPath(a.Path)
		if e != nil {
			return fmt.Errorf("%w: concrete key mapping failed", ErrSharedHostedPublication)
		}
		identity := placed{a.Result.OutputDigest, a.Result.MediaType}
		if previous, ok := keys[objectKey]; ok {
			if previous != identity {
				return fmt.Errorf("%w: conflicting concrete key", ErrSharedHostedPublication)
			}
			return nil
		}
		record, e := fragmentcache.NewSharedPublishRecord(objectKey, a.Result.MediaType, a.Result.Body)
		if e != nil {
			return e
		}
		keys[objectKey] = identity
		publication.records = append(publication.records, sharedHostedPublicationRecord{record, objectKey, stage})
		return nil
	}
	for _, a := range common {
		if err = add(a, "bootstrap"); err != nil {
			return nil, err
		}
	}
	for i, a := range delivery {
		if err = add(a, stages[i]); err != nil {
			return nil, err
		}
	}

	return publication, nil
}

// Publish is explicit background work under one 30-second total budget. Each
// record delegates to the accepted checksum/conditional-write/compare protocol.
// A failed prerequisite stops before receipt/entry; retry preserves exact bytes
// and confirmed immutable predecessors. No all-ready manifest is published.
func (p *SharedHostedPublication) Publish(ctx context.Context, options fragmentcache.SharedOptions, client fragmentcache.SharedPublishS3Client) error {
	if p == nil || len(p.records) == 0 {
		return ErrSharedHostedPublication
	}
	if ctx.Done() == nil {
		return fragmentcache.ErrSharedUploadContext
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	normalized, err := fragmentcache.NormalizeSharedOptions(options)
	if err != nil {
		return err
	}
	if normalized.UploadBucket == "" {
		return fragmentcache.ErrSharedUploadDisabled
	}
	for _, record := range p.records {
		if normalized.UploadPrefix != "" && len(normalized.UploadPrefix)+1+len(record.key) > 1024 {
			return fragmentcache.ErrSharedPublishRecord
		}
	}
	if client == nil {
		client, err = fragmentcache.NewBackgroundS3Client(ctx, normalized)
		if err != nil {
			return err
		}
	}
	for _, record := range p.records {
		if err = record.record.Publish(ctx, normalized, client); err != nil {
			return fmt.Errorf("hosted %s: %w", record.stage, err)
		}
	}
	return nil
}
