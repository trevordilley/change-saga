package server

// Native observations are owned facts, not normal successful/failed objects.
import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"strings"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

const SharedHostedNativeOutcomeAdapter = "shared-hosted-native-outcome-v1"

type SharedHostedNativeOutcome struct {
	Adapter   string                   `json:"adapter"`
	Context   fragmentcache.ContextKey `json:"context"`
	Kind      string                   `json:"kind"`
	Absence   *StaticNativeAbsence     `json:"absence,omitempty"`
	Redirect  *StaticRecordRedirect    `json:"redirect,omitempty"`
	Anchors   *StaticAnchorIndex       `json:"anchors,omitempty"`
	Locations []StaticAnchorLocation   `json:"locations,omitempty"`
}

// SharedHostedNativeObservation has no JSON-to-native constructor. Capture it
// inside the selected callback, then retain only sealed, detached owned data.
type SharedHostedNativeObservation struct {
	record []byte
	seal   fragmentcache.OutputDigest
}

func sealSharedHostedNativeOutcome(out SharedHostedNativeOutcome) (SharedHostedNativeObservation, error) {
	body, err := json.Marshal(out)
	if err != nil {
		return SharedHostedNativeObservation{}, err
	}
	if int64(len(body)) > fragmentcache.MaxSharedRecordBytes {
		return SharedHostedNativeObservation{}, fmt.Errorf("native outcome exceeds metadata record limit")
	}
	return SharedHostedNativeObservation{bytes.Clone(body), fragmentcache.DigestOutput(body)}, nil
}
func (o SharedHostedNativeObservation) read() (SharedHostedNativeOutcome, error) {
	var out SharedHostedNativeOutcome
	if len(o.record) == 0 || int64(len(o.record)) > fragmentcache.MaxSharedRecordBytes || fragmentcache.DigestOutput(o.record) != o.seal {
		return out, ErrSharedHostedPublication
	}
	err := json.Unmarshal(o.record, &out)
	return out, err
}

// CaptureSharedHostedObservingAbsence requires the actual History Describe
// result and selected NoComparison. A pre-key error or generic 404 cannot enter.
func CaptureSharedHostedObservingAbsence(ctx context.Context, selected SelectedSnapshot, spec SurfaceSpec) (SharedHostedNativeObservation, error) {
	if err := ctx.Err(); err != nil {
		return SharedHostedNativeObservation{}, err
	}
	key, err := sharedHostedContext(selected.View.Snapshot)
	if err != nil {
		return SharedHostedNativeObservation{}, err
	}
	input, ok := spec.OwnedInputs.(HistorySurfaceInputs)
	if !ok || spec.Kind != SurfaceHistory || spec.LogicalPath != "/api/change" || !input.Range.Observe() || input.Range.Head != selected.View.SourceCommit || input.AttributesIdentity != selected.View.AttributesIdentity || input.Pending || input.Provisional || selected.View.SagaGitSource.Commit != selected.View.Snapshot.Snapshot.Commit || selected.View.Snapshot.Comparison.Kind != fragmentcache.NoComparison {
		return SharedHostedNativeObservation{}, fmt.Errorf("not an owned observing change absence")
	}
	expected, err := NewSurfaceSpec(spec.SurfaceRequest, input, spec.Renderer, spec.Dependencies)
	if err != nil || expected.InputFingerprint != spec.InputFingerprint || expected.canonicalRequest != spec.canonicalRequest || expected.Surface != spec.Surface {
		return SharedHostedNativeObservation{}, ErrSharedHostedPublication
	}
	selection, err := CaptureSharedHostedSelection(spec.SurfaceRequest)
	if err != nil {
		return SharedHostedNativeObservation{}, err
	}
	ref, err := selection.read()
	if err != nil || ref.Renderer != spec.Renderer || ref.Surface != spec.Surface {
		return SharedHostedNativeObservation{}, ErrSharedHostedPublication
	}
	absence := staticObservingAbsence(spec, ref.Request)
	if err = absence.Validate(); err != nil {
		return SharedHostedNativeObservation{}, err
	}
	return sealSharedHostedNativeOutcome(SharedHostedNativeOutcome{Adapter: SharedHostedNativeOutcomeAdapter, Context: key, Kind: "observing-absence", Absence: &absence})
}
func sharedHostedNativeDocument(ctx context.Context, selected SelectedSnapshot, document *saga.Saga) (fragmentcache.ContextKey, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	key, err := sharedHostedContext(selected.View.Snapshot)
	if err != nil {
		return "", err
	}
	if document == nil || document.Section == nil || selected.SagaRoot == "" || selected.View.SagaGitSource.Commit != selected.View.Snapshot.Snapshot.Commit || document.Root != selected.SagaRoot || document.Manifest.ID != selected.View.Snapshot.SagaID {
		return "", fmt.Errorf("native document differs from selected context")
	}
	return key, nil
}

// CaptureSharedHostedAnchorIndex derives only native anchorPlaces from the
// already owned document, once. No per-anchor Describe/render/history closure.
func CaptureSharedHostedAnchorIndex(ctx context.Context, selected SelectedSnapshot, document *saga.Saga) (SharedHostedNativeObservation, error) {
	key, err := sharedHostedNativeDocument(ctx, selected, document)
	if err != nil {
		return SharedHostedNativeObservation{}, err
	}
	index, err := CaptureStaticAnchorIndex(document)
	if err != nil {
		return SharedHostedNativeObservation{}, err
	}
	if err = index.Validate(); err != nil {
		return SharedHostedNativeObservation{}, err
	}
	if err = ctx.Err(); err != nil {
		return SharedHostedNativeObservation{}, err
	}
	locations := make([]StaticAnchorLocation, 0, len(index.Entries))
	for _, entry := range index.Entries {
		locations = append(locations, index.Locate(entry.Anchor).Location)
	}
	return sealSharedHostedNativeOutcome(SharedHostedNativeOutcome{Adapter: SharedHostedNativeOutcomeAdapter, Context: key, Kind: "anchors", Anchors: index, Locations: locations})
}

// CaptureSharedHostedRecordRedirect resolves one actual requested native alias
// in the selected lifetime. Missing/foreign aliases remain unavailable; this
// neither enumerates HistoryTargets nor manufactures an error descriptor.
func CaptureSharedHostedRecordRedirect(ctx context.Context, selected SelectedSnapshot, document *saga.Saga, path string) (SharedHostedNativeObservation, error) {
	key, err := sharedHostedNativeDocument(ctx, selected, document)
	if err != nil {
		return SharedHostedNativeObservation{}, err
	}
	if _, err = staticEntryFile(path); err != nil {
		return SharedHostedNativeObservation{}, err
	}
	var redirect StaticRecordRedirect
	if encoded, ok := strings.CutPrefix(path, recordLinkPrefix); ok && encoded != "" && !strings.Contains(encoded, "/") {
		target, e := url.PathUnescape(encoded)
		if e != nil {
			return SharedHostedNativeObservation{}, e
		}
		reader := &app{root: selected.SagaRoot, sourceDir: selected.SourceRoot}
		destination := reader.recordPage(ctx, document, target)
		if destination == "" {
			return SharedHostedNativeObservation{}, fmt.Errorf("native record alias has no page")
		}
		redirect = staticNativeRedirect(path, destination, false)
	} else if encoded, ok := strings.CutPrefix(path, "/chapters/"); ok && encoded != "" && !strings.Contains(encoded, "/") {
		id, e := url.PathUnescape(encoded)
		if e != nil {
			return SharedHostedNativeObservation{}, e
		}
		for _, child := range document.Section.Children {
			if child.Kind != "chapter" || child.ID != id {
				continue
			}
			destination := "/#" + domID(child.Target)
			for _, feature := range document.Features {
				if feature.Design != nil && containsSection(feature.Design, child) || feature.Report != nil && containsSection(feature.Report, child) {
					destination = featureHref(feature.ID) + "#" + domID(child.Target)
				}
			}
			redirect = staticNativeRedirect(path, destination, true)
			break
		}
	} else {
		return SharedHostedNativeObservation{}, fmt.Errorf("not a native record/chapter alias")
	}
	if err = redirect.Validate(); err != nil {
		return SharedHostedNativeObservation{}, err
	}
	if err = ctx.Err(); err != nil {
		return SharedHostedNativeObservation{}, err
	}
	return sealSharedHostedNativeOutcome(SharedHostedNativeOutcome{Adapter: SharedHostedNativeOutcomeAdapter, Context: key, Kind: "redirect", Redirect: &redirect})
}
func sharedHostedNativeOutcomePath(config StaticRequestConfig, out SharedHostedNativeOutcome) (string, error) {
	name := ""
	switch {
	case out.Kind == "observing-absence" && out.Absence != nil && out.Redirect == nil && out.Anchors == nil && len(out.Locations) == 0:
		if err := out.Absence.Validate(); err != nil {
			return "", err
		}
		name = "observing-absence"
	case out.Kind == "anchors" && out.Anchors != nil && out.Redirect == nil && out.Absence == nil:
		if err := out.Anchors.Validate(); err != nil {
			return "", err
		}
		if len(out.Locations) != len(out.Anchors.Entries) {
			return "", ErrSharedHostedPublication
		}
		for i, entry := range out.Anchors.Entries {
			if !reflect.DeepEqual(out.Locations[i], out.Anchors.Locate(entry.Anchor).Location) {
				return "", ErrSharedHostedPublication
			}
		}
		name = "anchors"
	case out.Kind == "redirect" && out.Redirect != nil && out.Absence == nil && out.Anchors == nil && len(out.Locations) == 0:
		if err := out.Redirect.Validate(); err != nil {
			return "", err
		}
		name = "redirect-" + staticDocumentHash([]byte(out.Redirect.Path))
	default:
		return "", ErrSharedHostedPublication
	}
	return sharedHostedMetadataRoot(config) + "/outcomes/" + name + ".json", nil
}

type SharedHostedNativeOutcomeProjection struct {
	Outcome      SharedHostedNativeOutcome
	Artifact     StaticRequestArtifact
	Entry        *StaticRequestArtifact
	catalogInput fragmentcache.InputKey
	seal         fragmentcache.OutputDigest
}

func (out SharedHostedNativeOutcomeProjection) Artifacts() []StaticRequestArtifact {
	artifacts := []StaticRequestArtifact{out.Artifact}
	if out.Entry != nil {
		artifacts = append(artifacts, *out.Entry)
	}
	return artifacts
}

func sharedHostedNativeOutcomeSeal(key fragmentcache.ContextKey, out SharedHostedNativeOutcomeProjection) (fragmentcache.OutputDigest, error) {
	return sharedHostedPublicationBinding(key, struct {
		Catalog fragmentcache.InputKey
		Outcome SharedHostedNativeOutcome
	}{out.catalogInput, out.Outcome}, out.Artifacts())
}
func sharedHostedValidateNativeOutcome(p SharedHostedProjection, out SharedHostedNativeOutcomeProjection) error {
	if err := sharedHostedValidateProjection(p); err != nil {
		return err
	}
	if p.Requests.Config.Hosted.Adapter != SharedHostedDynamicAdapter || out.Outcome.Adapter != SharedHostedNativeOutcomeAdapter || out.Outcome.Context != p.Context || out.catalogInput != p.Requests.Initializer.Result.descriptor.Input {
		return ErrSharedHostedPublication
	}
	path, err := sharedHostedNativeOutcomePath(p.Requests.Config, out.Outcome)
	if err != nil || path != out.Artifact.Path || int64(len(out.Artifact.Result.Body)) > fragmentcache.MaxSharedRecordBytes {
		return ErrSharedHostedPublication
	}
	if (out.Entry != nil) != (out.Outcome.Kind == "redirect") {
		return ErrSharedHostedPublication
	}
	if out.Entry != nil {
		path, body, err := sharedHostedEntryBytes(p, StaticRequest{Path: out.Outcome.Redirect.Path, Representation: RepresentationFull})
		if err != nil || out.Entry.Path != path || !bytes.Equal(out.Entry.Result.Body, body) {
			return ErrSharedHostedPublication
		}
	}
	seal, err := sharedHostedNativeOutcomeSeal(p.Context, out)
	if err != nil || seal == "" || seal != out.seal {
		return ErrSharedHostedPublication
	}
	return nil
}
func (p SurfacePreparer) PrepareSharedHostedNativeOutcome(ctx context.Context, captured fragmentcache.SnapshotContext, projection SharedHostedProjection, observation SharedHostedNativeObservation) (SharedHostedNativeOutcomeProjection, error) {
	if err := ctx.Err(); err != nil {
		return SharedHostedNativeOutcomeProjection{}, err
	}
	key, err := sharedHostedContext(captured)
	if err != nil || key != projection.Context {
		return SharedHostedNativeOutcomeProjection{}, ErrSharedHostedPublication
	}
	if err = sharedHostedValidateProjection(projection); err != nil {
		return SharedHostedNativeOutcomeProjection{}, err
	}
	out, err := observation.read()
	if err != nil || out.Context != key || out.Adapter != SharedHostedNativeOutcomeAdapter || projection.Requests.Config.Hosted.Adapter != SharedHostedDynamicAdapter || out.Anchors != nil && out.Anchors.SagaID != captured.SagaID {
		return SharedHostedNativeOutcomeProjection{}, ErrSharedHostedPublication
	}
	path, err := sharedHostedNativeOutcomePath(projection.Requests.Config, out)
	if err != nil {
		return SharedHostedNativeOutcomeProjection{}, err
	}
	artifact, err := p.prepareSharedHostedArtifact(ctx, projection.Requests.Config.BasePath, "native-outcome", path, observation.record, "application/json; charset=utf-8")
	if err != nil {
		return SharedHostedNativeOutcomeProjection{}, err
	}
	result := SharedHostedNativeOutcomeProjection{Outcome: out, Artifact: artifact, catalogInput: projection.Requests.Initializer.Result.descriptor.Input}
	if out.Kind == "redirect" {
		result.Entry, err = p.prepareSharedHostedEntry(ctx, projection, StaticRequest{Path: out.Redirect.Path, Representation: RepresentationFull})
		if err != nil {
			return SharedHostedNativeOutcomeProjection{}, err
		}
	}
	result.seal, err = sharedHostedNativeOutcomeSeal(key, result)
	if err == nil {
		err = sharedHostedValidateNativeOutcome(projection, result)
	}
	return result, err
}
func NewSharedHostedNativeOutcomePublication(captured fragmentcache.SnapshotContext, projection SharedHostedProjection, out SharedHostedNativeOutcomeProjection, keyForPath func(string) (string, error)) (*SharedHostedPublication, error) {
	key, err := sharedHostedContext(captured)
	if err != nil || key != projection.Context {
		return nil, ErrSharedHostedPublication
	}
	if err = sharedHostedValidateNativeOutcome(projection, out); err != nil {
		return nil, err
	}
	stages := []string{"native outcome"}
	if out.Entry != nil {
		stages = append(stages, "native alias entry")
	}
	return newSharedHostedPublicationArtifacts(projection, out.Artifacts(), stages, keyForPath)
}
