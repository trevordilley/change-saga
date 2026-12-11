package preparation

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

type checkpoint struct {
	Version  int                        `json:"version"`
	Checksum fragmentcache.OutputDigest `json:"checksum"`
	Graph    json.RawMessage            `json:"graph"`
}

// Checkpoints use the existing original-owner cache and its mutation/retention
// policy. They hold no live Graph or source handles. Last coherent writer wins;
// this is disposable knowledge, not a cross-process work lease or merge log.
type Checkpoints struct {
	cache  *fragmentcache.Store
	limits Limits
}

func NewCheckpoints(cache *fragmentcache.Store, limits Limits) (*Checkpoints, error) {
	if cache == nil {
		return nil, fmt.Errorf("normal original-owner fragment cache is required")
	}
	limits, err := normalizedLimits(limits)
	if err != nil {
		return nil, err
	}
	return &Checkpoints{cache: cache, limits: limits}, nil
}

func (c *Checkpoints) Save(ctx context.Context, g *Graph) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if g == nil {
		return fmt.Errorf("preparation graph is required")
	}
	s := g.Snapshot()
	if _, err := validatedGraph(s, s.Context, c.limits); err != nil {
		return err
	}
	// Bound supplied strings before encoding too, rather than marshaling a
	// potentially huge in-memory graph only to reject the resulting record.
	size := 0
	for _, n := range s.Nodes {
		size += 160 + len(n.ID) + len(n.Input) + len(n.Output) + len(n.Reason)
		for _, e := range n.Dependencies {
			size += 32 + len(e.ID)
		}
		if size > fragmentcache.MaxPreparationCheckpointBytes {
			return ErrLimit
		}
	}
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	envelope, err := json.Marshal(checkpoint{Version: FormatVersion, Checksum: fragmentcache.DigestOutput(data), Graph: data})
	if err != nil {
		return err
	}
	return c.cache.WritePreparationCheckpoint(ctx, s.Context, envelope)
}

// Load is a safe miss for corrupt/unsupported/context-mismatched metadata. A
// hit restores only a lazy recheck frontier, never saved readiness. Context
// cancellation and invalid arguments remain errors; cache misses do not render.
func (c *Checkpoints) Load(ctx context.Context, key fragmentcache.ContextKey) (*Graph, bool, error) {
	data, hit, err := c.cache.ReadPreparationCheckpoint(ctx, key)
	if err != nil || !hit {
		return nil, false, err
	}
	var envelope checkpoint
	if strictJSON(data, &envelope) != nil || envelope.Version != FormatVersion || fragmentcache.DigestOutput(envelope.Graph) != envelope.Checksum {
		return nil, false, nil
	}
	var s Snapshot
	if strictJSON(envelope.Graph, &s) != nil {
		return nil, false, nil
	}
	g, err := Restore(s, key, c.limits)
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if err != nil {
		return nil, false, nil
	}
	return g, true, nil
}

func strictJSON(data []byte, target any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		return err
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("trailing preparation checkpoint data")
	}
	// Save owns this compact encoding. Besides unknown fields, reject duplicate
	// keys and alternative encodings instead of interpreting ambiguous metadata.
	canonical, err := json.Marshal(target)
	if err != nil || !bytes.Equal(data, canonical) {
		return fmt.Errorf("noncanonical preparation checkpoint data")
	}
	return nil
}
