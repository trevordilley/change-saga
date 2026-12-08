package diagram

import (
	"encoding/json"
	"fmt"
	"sort"
)

// CompositionInputs owns the finite native source closure before SVG rendering.
// It contains no filesystem paths, resolver callbacks, or rendered output.
type CompositionInputs struct {
	Document Document                 `json:"document"`
	Sources  []CompositionSourceInput `json:"sources"`
}

type CompositionSourceInput struct {
	Reference SourceReference `json:"reference"`
	Source    ResolvedSource  `json:"source"`
}

// CaptureInputs detaches all native source documents and opaque source bytes.
func (c *Composition) CaptureInputs() (CompositionInputs, error) {
	inputs := CompositionInputs{Document: c.document, Sources: []CompositionSourceInput{}}
	paths := make([]string, 0, len(c.sources))
	for path := range c.sources {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	seen := map[SourceReference]bool{}
	for _, path := range paths {
		ref := c.instances[c.index[path]].Element.Source
		if ref == nil {
			return CompositionInputs{}, fmt.Errorf("composition source %s has no reference", path)
		}
		if !seen[*ref] {
			inputs.Sources = append(inputs.Sources, CompositionSourceInput{*ref, c.sources[path]})
			seen[*ref] = true
		}
	}
	data, err := json.Marshal(inputs)
	if err != nil {
		return CompositionInputs{}, err
	}
	var owned CompositionInputs
	err = json.Unmarshal(data, &owned)
	return owned, err
}

// Resolve uses the same native composition builder, exclusively from owned data.
func (i CompositionInputs) Resolve() (*Composition, error) {
	return ResolveComposition(i.Document, func(ref SourceReference) (ResolvedSource, error) {
		for _, source := range i.Sources {
			if source.Reference == ref {
				return source.Source, nil
			}
		}
		return ResolvedSource{}, fmt.Errorf("captured composition is missing %s at %s", ref.Target, ref.Revision)
	})
}
