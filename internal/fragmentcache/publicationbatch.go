package fragmentcache

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/twentyideas/changesaga/internal/prepdiag"
)

// Publication is one already prepared immutable result. Input order is the
// dependency order: children precede their enclosing result.
type Publication struct {
	Descriptor Descriptor
	Body       []byte
}

// PublishBatchContext persists a bounded dependency group under one writer
// lease. Exact duplicate records are published once within that lease; every
// first publication still uses the normal file and directory durability
// barriers. No receipt survives the lease, so prune, another writer or a
// previous failed fsync cannot turn visible bytes into a durability claim.
// Like PublishContext, errors may leave prepared orphans, never an entry whose
// own descriptor/object has not completed publication.
func (s *Store) PublishBatchContext(ctx context.Context, key ContextKey, values []Publication) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := key.Validate(); err != nil {
		return err
	}
	descriptors := map[InputKey]string{}
	for _, value := range values {
		if err := ctx.Err(); err != nil {
			return err
		}
		d := value.Descriptor
		if err := supportedDescriptor(d); err != nil {
			return err
		}
		if DigestOutput(value.Body) != d.Output {
			return fmt.Errorf("fragment bytes do not match descriptor output digest")
		}
		wire, err := json.Marshal(d)
		if err != nil {
			return err
		}
		if previous, ok := descriptors[d.Input]; ok && previous != string(wire) {
			return fmt.Errorf("conflicting immutable fragment descriptors in publication batch")
		}
		descriptors[d.Input] = string(wire)
	}
	return s.mutateContext(ctx, func() error {
		for _, dir := range []string{"objects", "descriptors"} {
			if err := os.MkdirAll(filepath.Join(s.root, dir), 0o700); err != nil {
				return err
			}
		}
		objects := map[OutputDigest]bool{}
		prepared := map[InputKey]bool{}
		entries := map[Surface]InputKey{}
		for _, value := range values {
			if err := ctx.Err(); err != nil {
				return err
			}
			d := value.Descriptor
			if !objects[d.Output] {
				if err := s.publishObjectContext(ctx, d.Output, value.Body); err != nil {
					return err
				}
				objects[d.Output] = true
			}
			if !prepared[d.Input] {
				if err := writePublicationJSON(ctx, s.descriptorPath(d.Input), d, false); err != nil {
					return err
				}
				prepared[d.Input] = true
				prepdiag.Count(ctx, "store_batch_unique_descriptor", 1)
			} else {
				prepdiag.Count(ctx, "store_batch_duplicate_descriptor", 1)
			}
			if entries[d.Surface] != d.Input {
				if err := s.writeEntryContext(ctx, Entry{Version: IdentityVersion, Context: key, Surface: d.Surface, Input: d.Input}); err != nil {
					return err
				}
				entries[d.Surface] = d.Input
			}
		}
		return ctx.Err()
	})
}
