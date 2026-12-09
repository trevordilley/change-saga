package server

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

// The selector names the native request; the descriptor retains the normal
// cache surface. The original narrative surface intentionally predates the
// common request encoding and must retain its published identity.
type staticManifestSelection struct {
	Kind           SurfaceKind
	Representation Representation
	LogicalPath    string
	Args           json.RawMessage
}

func validateStaticManifestObject(object StaticManifestObject) (staticManifestSelection, error) {
	var selection staticManifestSelection
	if err := json.Unmarshal([]byte(object.Selector), &selection); err != nil {
		return selection, fmt.Errorf("invalid static selector: %w", err)
	}
	if selection.Kind == "" || len(selection.Args) == 0 || !json.Valid(selection.Args) {
		return selection, fmt.Errorf("static selector requires a typed native request")
	}
	if _, err := (StaticRequest{Path: selection.LogicalPath, Representation: selection.Representation}).Key(); err != nil {
		return selection, err
	}
	expected := fragmentcache.Surface{Target: object.Selector, Representation: string(selection.Representation), Version: 1}
	if object.Descriptor.Surface == expected {
		return selection, nil
	}
	if selection.Kind == SurfaceNarrative && selection.Representation == RepresentationCore && selection.LogicalPath == "/api/fragment" {
		var args NarrativeArgs
		if err := json.Unmarshal(selection.Args, &args); err == nil {
			canonical, err := NarrativeSurfaceRequest(args.Target).canonical()
			legacy := fragmentcache.Surface{Target: args.Target, Representation: "narrative-html", Version: 1}
			if err == nil && string(canonical) == object.Selector && object.Descriptor.Surface == legacy {
				return selection, nil
			}
		}
	}
	return selection, fmt.Errorf("static selector differs from its owning descriptor surface")
}

func staticManifestRepresentationMatches(representation Representation, selection staticManifestSelection) bool {
	if representation == selection.Representation {
		return true
	}
	return representation == RepresentationJSON &&
		(selection.Kind == SurfaceHistory && selection.LogicalPath == "/api/layers" ||
			selection.Kind == SurfaceFeedback && !strings.HasSuffix(selection.LogicalPath, "/line-threads"))
}
