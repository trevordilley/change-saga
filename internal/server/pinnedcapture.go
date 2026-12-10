package server

import (
	"context"
	"fmt"
	"strings"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/coderesolve"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/gitdiff"
	"github.com/twentyideas/changesaga/internal/gitexec"
)

// CapturedCodeBlob owns complete file bytes, including lines beyond the native
// drawer's display window. OID is the actual Git blob; Digest addresses bytes.
// Repeated references, notes and selections share this payload by digest.
type CapturedCodeBlob struct {
	OID    string
	Digest fragmentcache.OutputDigest
	Bytes  []byte
}

type codeCaptureResolver interface {
	Repository() string
	Resolve(context.Context, coderef.Reference, string) coderesolve.Resolution
	CommitExists(context.Context, string) (bool, error)
	Blob(context.Context, string, string) ([]byte, bool, error)
	Author(context.Context, coderef.Location, string) (coderef.Reference, error)
}

type CapturedCodeReference struct {
	ResolutionIdentity                         string
	Requested                                  coderef.Reference
	Displayed                                  coderef.Location
	Check, At                                  coderesolve.Resolution
	CheckProvisional, AtProvisional            bool
	Blob, SavedBlob                            int
	RangeDigest                                string
	Integrity, Resolution, Note, LocationLabel string
	Stale                                      bool
}

// CapturedCode is a source-free input to the one native code projection. No
// resolver, checkout path or borrowed file survives the describe boundary.
type CapturedCode struct {
	Provisional   bool
	ViewCommit    string
	Subject       string
	Pinned, Notes bool
	References    []CapturedCodeReference
	Blobs         []CapturedCodeBlob
}

func captureCode(ctx context.Context, resolver codeCaptureResolver, head string, references []coderef.Reference, subject string, pinned, notes, required bool) (CapturedCode, error) {
	if err := ctx.Err(); err != nil {
		return CapturedCode{}, err
	}
	if planner, ok := resolver.(interface {
		PrepareReferences([]coderef.Reference, ...string)
	}); ok {
		planner.PrepareReferences(references, head)
	}
	result := CapturedCode{Subject: subject, ViewCommit: head, Pinned: pinned, Notes: notes, Provisional: head == "" && len(references) > 0}
	blobs := map[string]int{}
	locations := map[string]int{}
	identities := map[[2]string]string{}
	readBlob := func(location coderef.Location) (int, error) {
		key := location.Commit + ":" + location.Path
		if index, ok := locations[key]; ok {
			return index, nil
		}
		content, found, err := resolver.Blob(ctx, location.Commit, location.Path)
		if err != nil {
			result.Provisional = true
			if required {
				return -1, fmt.Errorf("required code blob %s could not be read", location)
			}
			return -1, nil
		}
		if !found {
			locations[key] = -1
			return -1, nil
		}
		digest := fragmentcache.DigestOutput(content)
		index, ok := blobs[string(digest)]
		if !ok {
			oid, err := gitexec.Output(ctx, "-C", resolver.Repository(), "rev-parse", "--verify", "--end-of-options", key)
			if err != nil {
				result.Provisional = true
				if required {
					return -1, fmt.Errorf("required code blob identity could not be read")
				}
			}
			index = len(result.Blobs)
			result.Blobs = append(result.Blobs, CapturedCodeBlob{OID: strings.TrimSpace(string(oid)), Digest: digest, Bytes: append([]byte{}, content...)})
			blobs[string(digest)] = index
		}
		locations[key] = index
		return index, nil
	}
	for _, reference := range references {
		if err := ctx.Err(); err != nil {
			return CapturedCode{}, err
		}
		entry := CapturedCodeReference{Requested: reference, Displayed: reference.Location(), LocationLabel: reference.Location().String(), Blob: -1, SavedBlob: -1}
		if resolver == nil {
			if required {
				return CapturedCode{}, fmt.Errorf("required code repository is unavailable")
			}
			entry.Integrity, entry.Resolution, entry.Note = "unavailable", "unavailable", "The code repository is not available to this reviewer."
			result.References = append(result.References, entry)
			continue
		}
		if required {
			// Resolve deliberately permits a provisional digest fallback. Complete
			// preparation cannot substitute it for the authored exact commit.
			exists, err := resolver.CommitExists(ctx, reference.Commit)
			if err != nil {
				return CapturedCode{}, fmt.Errorf("required code commit: %w", err)
			}
			if !exists {
				return CapturedCode{}, fmt.Errorf("required code commit %s is unavailable", reference.Commit)
			}
		}
		entry.Check = resolver.Resolve(ctx, reference, reference.Commit)
		entry.CheckProvisional = entry.Check.Provisional
		entry.Integrity = "unverified"
		if entry.Check.Current() && !entry.Check.Provisional {
			entry.Integrity = "verified"
		} else if entry.Check.Provisional {
			entry.Integrity = "unavailable"
		}
		entry.At = resolver.Resolve(ctx, reference, head)
		entry.AtProvisional = entry.At.Provisional
		if required && (entry.Check.Provisional || entry.At.Provisional) {
			return CapturedCode{}, fmt.Errorf("required code resolution failed for %s", reference.Location())
		}
		if entry.Check.Current() && !entry.Check.Provisional && !entry.At.Provisional && reference.Commit != head {
			repo := resolver.Repository()
			if scoped, ok := resolver.(interface{ resolutionRepository() string }); ok {
				repo = scoped.resolutionRepository()
			}
			pair := [2]string{reference.Commit, head}
			identity, known := identities[pair]
			var err error
			if !known {
				identity, err = gitdiff.ComparisonIdentity(ctx, repo, reference.Commit, head)
				if err == nil {
					identities[pair] = identity
				}
			}
			if err != nil {
				if required {
					return CapturedCode{}, fmt.Errorf("required code resolution context is unavailable")
				}
				result.Provisional = true
			} else {
				entry.ResolutionIdentity = identity
			}
		}
		entry.Resolution = string(entry.At.State)
		if entry.At.Provisional {
			entry.Resolution = "unavailable"
		}
		if entry.At.Current() {
			if !pinned {
				entry.Displayed = entry.At.Location
			}
		} else {
			entry.Stale = true
			entry.Note = "This reference could not be resolved (" + entry.At.Reason + "). The saved location has not been substituted."
			if entry.Integrity == "verified" && !entry.At.Provisional {
				entry.Note = "This code changed after the " + subject + " was written (" + entry.At.Reason + "). It is shown as it was pinned; revise the " + subject + " to the code as it is now."
			}
		}
		var err error
		entry.SavedBlob, err = readBlob(reference.Location())
		if err != nil {
			return CapturedCode{}, err
		}
		entry.Blob, err = readBlob(entry.Displayed)
		if err != nil {
			return CapturedCode{}, err
		}
		if entry.Blob < 0 {
			entry.Integrity = "unavailable"
			entry.Note = strings.TrimSpace(entry.Note + " The code could not be read from this checkout.")
		} else {
			entry.RangeDigest, _ = coderef.DigestRange(result.Blobs[entry.Blob].Bytes, entry.Displayed.Start, entry.Displayed.End)
		}
		result.References = append(result.References, entry)
	}
	return result, ctx.Err()
}

func projectCapturedCode(input CapturedCode) []*termCodeView {
	var views []*termCodeView
	for _, entry := range input.References {
		view := &termCodeView{Path: entry.Displayed.Path, Location: entry.LocationLabel, Integrity: entry.Integrity, Resolution: entry.Resolution, Note: entry.Note, Stale: entry.Stale}
		if entry.Blob >= 0 && entry.Blob < len(input.Blobs) {
			view.Lines = codeLines(input.Blobs[entry.Blob].Bytes, entry.Displayed)
			if last := view.Lines; len(last) > 0 && !entry.Displayed.WholeFile() && last[len(last)-1].Number < entry.Displayed.End {
				view.Note = strings.TrimSpace(view.Note + fmt.Sprintf(" Showing lines %d–%d of the referenced %d–%d.", last[0].Number, last[len(last)-1].Number, entry.Displayed.Start, entry.Displayed.End))
			}
		}
		if input.Notes {
			view.Note = entry.Requested.Note + " " + view.Note
		}
		views = append(views, view)
	}
	return views
}

// Provenance (view OID, resolution comparison identity and raw resolver
// findings) remains owned by CapturedCode. These fixed typed inputs describe
// exactly what code projection consumes, without projecting or highlighting.
type capturedCodeRenderInputs struct {
	Subject                    string
	Pinned, Notes, Provisional bool
	References                 []capturedReferenceRenderInputs
	Blobs                      []CapturedCodeBlob
}
type capturedReferenceRenderInputs struct {
	Requested                                  coderef.Reference
	Path                                       string
	Start, End, Blob                           int
	RangeDigest                                string
	Integrity, Resolution, Note, LocationLabel string
	Stale                                      bool
}

func (input CapturedCode) nativeRenderInputs() capturedCodeRenderInputs {
	result := capturedCodeRenderInputs{Subject: input.Subject, Pinned: input.Pinned, Notes: input.Notes, Provisional: input.Provisional, Blobs: input.Blobs}
	for _, reference := range input.References {
		result.References = append(result.References, capturedReferenceRenderInputs{Requested: reference.Requested, Path: reference.Displayed.Path, Start: reference.Displayed.Start, End: reference.Displayed.End, Blob: reference.Blob, RangeDigest: reference.RangeDigest, Integrity: reference.Integrity, Resolution: reference.Resolution, Note: reference.Note, LocationLabel: reference.LocationLabel, Stale: reference.Stale})
	}
	return result
}
