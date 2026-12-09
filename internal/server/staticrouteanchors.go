package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/twentyideas/changesaga/internal/coderef"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
	"github.com/twentyideas/changesaga/internal/saga"
)

const StaticAnchorRule = "native-anchor-exact-then-owner-suffix-v1"

type StaticAnchorEntry struct {
	Anchor   string `json:"anchor"`
	Chapter  string `json:"chapter,omitempty"`
	Fragment string `json:"fragment,omitempty"`
	Selector string `json:"selector"`
}

// StaticAnchorIndex is a finite owned native anchorPlaces receipt. The rule
// handles arbitrary owner--detail suffix strings; EmittedAnchors names actual
// native section/fragment/landmark anchors, not an enumeration of suffixes.
// The enclosing manifest binds this data to its exact selected context.
type StaticAnchorIndex struct {
	Version        int                 `json:"version"`
	Rule           string              `json:"rule"`
	SagaID         string              `json:"saga_id"`
	RootTarget     string              `json:"root_target"`
	Entries        []StaticAnchorEntry `json:"entries"`
	EmittedAnchors []string            `json:"emitted_anchors"`
	InputDigest    string              `json:"input_digest"`
}

func nativeAnchorRequest(anchor string) SurfaceRequest {
	return SurfaceRequest{Kind: surfaceStaticNative, Representation: RepresentationJSON, LogicalPath: "/api/locate", CanonicalArgs: staticNativeArgs{Anchor: anchor}}
}
func (index StaticAnchorIndex) digest() (string, error) {
	index.InputDigest = ""
	data, err := json.Marshal(index)
	if err != nil {
		return "", err
	}
	return coderef.DigestBytes(data), nil
}
func CaptureStaticAnchorIndex(document *saga.Saga) (*StaticAnchorIndex, error) {
	if document == nil || document.Section == nil || document.Manifest.ID == "" {
		return nil, fmt.Errorf("anchor index requires native document receipt")
	}
	index := &StaticAnchorIndex{Version: 1, Rule: StaticAnchorRule, SagaID: document.Manifest.ID, RootTarget: document.Section.Target, Entries: []StaticAnchorEntry{}, EmittedAnchors: []string{}}
	emitted := map[string]bool{}
	for anchor, place := range anchorPlaces(document) {
		selector, err := nativeAnchorRequest(anchor).canonical()
		if err != nil {
			return nil, err
		}
		index.Entries = append(index.Entries, StaticAnchorEntry{Anchor: anchor, Chapter: place.chapter, Fragment: place.fragment, Selector: string(selector)})
		emitted[anchor] = true
	}
	var walk func(*saga.Section)
	walk = func(section *saga.Section) {
		for _, fragment := range section.Fragments {
			for _, landmark := range fragment.Landmarks {
				emitted[domID(fragment.Target)+"--"+landmark.ID] = true
			}
		}
		for _, child := range section.Children {
			walk(child)
		}
	}
	walk(document.Section)
	sort.Slice(index.Entries, func(i, j int) bool { return index.Entries[i].Anchor < index.Entries[j].Anchor })
	for anchor := range emitted {
		index.EmittedAnchors = append(index.EmittedAnchors, anchor)
	}
	sort.Strings(index.EmittedAnchors)
	var err error
	index.InputDigest, err = index.digest()
	return index, err
}
func (index StaticAnchorIndex) Validate() error {
	if index.Version != 1 || index.Rule != StaticAnchorRule || index.SagaID == "" || index.RootTarget == "" {
		return fmt.Errorf("invalid native anchor index receipt")
	}
	digest, err := index.digest()
	if err != nil {
		return err
	}
	if digest != index.InputDigest {
		return fmt.Errorf("native anchor index input digest mismatch")
	}
	for i, entry := range index.Entries {
		if entry.Anchor == "" || i > 0 && index.Entries[i-1].Anchor >= entry.Anchor {
			return fmt.Errorf("anchor index must have unique sorted native anchors")
		}
		selector, err := nativeAnchorRequest(entry.Anchor).canonical()
		if err != nil || string(selector) != entry.Selector {
			return fmt.Errorf("invalid native anchor selector")
		}
	}
	for i, anchor := range index.EmittedAnchors {
		if anchor == "" || i > 0 && index.EmittedAnchors[i-1] >= anchor || index.Locate(anchor).Status != http.StatusOK {
			return fmt.Errorf("invalid emitted native anchor")
		}
	}
	return nil
}

type StaticAnchorLocation struct {
	Chapter  string `json:"chapter,omitempty"`
	Fragment string `json:"fragment,omitempty"`
	Target   string `json:"target,omitempty"`
}
type StaticAnchorOutcome struct {
	Status                        int
	MediaType                     string
	Headers                       []fragmentcache.Header
	Selector                      string
	ChapterTarget, FragmentTarget string
	Location                      StaticAnchorLocation
	Message                       string
}

// Locate runs the native bounded algorithm over already validated owned data.
// It does not open a root, render, invent a successful error descriptor or
// assert that every possible owner suffix was individually prepared.
func (index StaticAnchorIndex) Locate(anchor string) StaticAnchorOutcome {
	failure := func(status int, message string) StaticAnchorOutcome {
		return StaticAnchorOutcome{Status: status, MediaType: "text/plain; charset=utf-8", Headers: []fragmentcache.Header{{Name: fragmentcache.HeaderContentTypeOptions, Value: "nosniff"}}, Message: message}
	}
	if anchor == "" {
		return failure(http.StatusBadRequest, "missing anchor")
	}
	find := func(value string) (StaticAnchorEntry, bool) {
		i := sort.Search(len(index.Entries), func(i int) bool { return index.Entries[i].Anchor >= value })
		if i < len(index.Entries) && index.Entries[i].Anchor == value {
			return index.Entries[i], true
		}
		return StaticAnchorEntry{}, false
	}
	entry, found := find(anchor)
	for cut := strings.LastIndex(anchor, "--"); !found && cut > 0; cut = strings.LastIndex(anchor[:cut], "--") {
		entry, found = find(anchor[:cut])
	}
	if !found {
		return failure(http.StatusNotFound, "unknown anchor")
	}
	location := StaticAnchorLocation{}
	if entry.Chapter != "" {
		location.Chapter = domID(entry.Chapter)
	}
	if entry.Fragment != "" {
		location.Fragment = domID(entry.Fragment)
		location.Target = entry.Fragment
	}
	return StaticAnchorOutcome{Status: http.StatusOK, MediaType: "application/json", Headers: []fragmentcache.Header{{Name: fragmentcache.HeaderCacheControl, Value: fragmentcache.CacheNoStore}}, Selector: entry.Selector, ChapterTarget: entry.Chapter, FragmentTarget: entry.Fragment, Location: location}
}

type StaticAnchorLookupError struct {
	Status  int
	Message string
}

func (e *StaticAnchorLookupError) Error() string { return e.Message }
func (r *StaticRouteRegistry) SetAnchorIndex(index *StaticAnchorIndex) error {
	if index == nil {
		return fmt.Errorf("native anchor index is required")
	}
	if err := index.Validate(); err != nil {
		return err
	}
	if r.anchors != nil && r.anchors.InputDigest != index.InputDigest {
		return fmt.Errorf("incompatible expected native anchor index")
	}
	data, err := json.Marshal(index)
	if err != nil {
		return err
	}
	var owned StaticAnchorIndex
	if err = json.Unmarshal(data, &owned); err != nil {
		return err
	}
	r.anchors = &owned
	return nil
}

func cloneStaticAnchorIndex(index *StaticAnchorIndex) (*StaticAnchorIndex, error) {
	if index == nil {
		return nil, nil
	}
	data, err := json.Marshal(index)
	if err != nil {
		return nil, err
	}
	var owned StaticAnchorIndex
	if err = json.Unmarshal(data, &owned); err != nil {
		return nil, err
	}
	return &owned, nil
}
