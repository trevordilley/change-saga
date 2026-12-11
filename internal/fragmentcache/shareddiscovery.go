package fragmentcache

import (
	"bytes"
	"context"
	"encoding/json"
)

const DiscoveryVersion = 1

type discoveryAssociation struct {
	Version int          `json:"version"`
	Input   InputKey     `json:"input"`
	Digest  OutputDigest `json:"digest"`
	Context ContextKey   `json:"context,omitempty"`
}
type SharedDiscoveryUnit struct{ records []sharedPublishRecord }

// The caller supplies current owned native metadata after preparing and
// validating the matching descriptor. This optional metadata grants no right
// to serve bytes; readers must independently capture expected native inputs.
func NewSharedDiscoveryUnit(captured SnapshotContext, descriptor Descriptor, data []byte) (*SharedDiscoveryUnit, error) {
	if captured.Validate() != nil || captured.Snapshot.Kind != CommittedSnapshot || captured.Source != nil && captured.Source.Snapshot.Kind != CommittedSnapshot || supportedDescriptor(descriptor) != nil || len(data) == 0 || len(data) > MaxDiscoveryBytes || !json.Valid(data) {
		return nil, ErrSharedPublishUnit
	}
	key, err := captured.Key()
	if err != nil {
		return nil, err
	}
	digest := DigestOutput(data)
	assoc := discoveryAssociation{Version: DiscoveryVersion, Input: descriptor.Input, Digest: digest}
	binding, _ := json.Marshal(assoc)
	inputKey, _ := SharedDiscoveryKey(descriptor.Input)
	assoc.Context = key
	contextBinding, _ := json.Marshal(assoc)
	surfaceKey, _ := SharedEntryKey(key, descriptor.Surface)
	return &SharedDiscoveryUnit{records: []sharedPublishRecord{
		{key: "discovery/v1/" + string(digest), media: SharedRecordMediaType, body: bytes.Clone(data)},
		{key: inputKey, media: SharedRecordMediaType, body: binding},
		{key: surfaceKey + "/discovery-v1", media: SharedRecordMediaType, body: contextBinding},
	}}, nil
}
func SharedDiscoveryKey(input InputKey) (string, error) {
	if err := input.Validate(); err != nil {
		return "", err
	}
	return "fragments/" + string(input) + "/discovery-v1", nil
}
func (u *SharedDiscoveryUnit) Publish(ctx context.Context, options SharedOptions, client SharedPublishS3Client) error {
	if u == nil || len(u.records) != 3 {
		return ErrSharedPublishUnit
	}
	return publishSharedRecords(ctx, options, client, func(ctx context.Context, options SharedOptions) (SharedPublishS3Client, error) {
		return NewBackgroundS3Client(ctx, options)
	}, u.records, []string{"discovery chunk", "discovery input", "discovery context"})
}
func (r *SharedReader) lookupDiscovery(ctx context.Context, input InputKey) []byte {
	key, err := SharedDiscoveryKey(input)
	if err != nil {
		return nil
	}
	data, _, err := r.get(ctx, key, SharedRecordMediaType, MaxSharedRecordBytes)
	if err != nil {
		return nil
	}
	var assoc discoveryAssociation
	if sharedDecode(data, &assoc) != nil || assoc.Version != DiscoveryVersion || assoc.Context != "" || assoc.Input != input || assoc.Digest.Validate() != nil {
		return nil
	}
	chunk, _, err := r.get(ctx, "discovery/v1/"+string(assoc.Digest), SharedRecordMediaType, MaxSharedRecordBytes)
	if err != nil || len(chunk) == 0 || DigestOutput(chunk) != assoc.Digest {
		return nil
	}
	return chunk
}

// LookupWithDiscovery retains Lookup's original total remote budget. Optional
// derived metadata failure never discards a verified native artifact.
func (r *SharedReader) LookupWithDiscovery(ctx context.Context, input InputKey, surface Surface, renderer Renderer, local SharedLocalLookup) SharedReadResult {
	if err := sharedExpected(input, surface, renderer); err != nil {
		return sharedMiss(SharedReadIncompatible, err)
	}
	if result, ok := sharedLocal(input, surface, renderer, local); ok {
		return result
	}
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	result := r.lookup(ctx, input, surface, renderer, local)
	if result.Outcome == SharedReadHit {
		result.Discovery = r.lookupDiscovery(ctx, input)
	}
	return result
}
