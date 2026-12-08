package fragmentcache

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/store"
)

func localStore(t *testing.T) (*Store, CacheOwner, string) {
	t.Helper()
	owner := CacheOwner{SagaRoot: filepath.Join(t.TempDir(), "authored.saga")}
	if err := os.MkdirAll(owner.SagaRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	s, err := Open(base, owner)
	if err != nil {
		t.Fatal(err)
	}
	return s, owner, base
}

func renderedDescriptor(t *testing.T, inputs CapturedInputs, body []byte) Descriptor {
	t.Helper()
	return Descriptor{
		Version: IdentityVersion, Input: inputKey(t, inputs), Surface: inputs.Surface,
		Renderer: inputs.Renderer, ContentType: "text/html; charset=utf-8",
		Output: DigestOutput(body), Dependencies: []OutputDigest{},
	}
}

func requireHit(t *testing.T, s *Store, d Descriptor, body []byte) Fragment {
	t.Helper()
	got, ok := s.Lookup(d.Input, d.Surface, d.Renderer)
	if !ok || !bytes.Equal(got.Body, body) || got.ContentType != d.ContentType {
		t.Fatalf("Lookup = (%q, %q, %v), want (%q, %q, true)", got.Body, got.ContentType, ok, body, d.ContentType)
	}
	if !reflect.DeepEqual(got.Descriptor, d) {
		t.Fatalf("Lookup descriptor = %+v, want %+v", got.Descriptor, d)
	}
	return got
}

func readEntry(t *testing.T, s *Store, context ContextKey, surface Surface) Entry {
	t.Helper()
	data, err := os.ReadFile(s.entryPath(context, surface))
	if err != nil {
		t.Fatal(err)
	}
	var entry Entry
	if err := json.Unmarshal(data, &entry); err != nil {
		t.Fatal(err)
	}
	if err := entry.Validate(); err != nil {
		t.Fatal(err)
	}
	return entry
}

func TestStoreReopenAndReuseInSecondContext(t *testing.T) {
	s, owner, base := localStore(t)
	body := []byte("<h1>Prepared explanation</h1>\n")
	d := renderedDescriptor(t, identityInputs(), body)
	first := contextKey(t, identityContext())
	if err := s.Publish(first, d, body); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(base, owner)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Root() != s.Root() {
		t.Fatal("reopening changed the private bucket")
	}
	requireHit(t, reopened, d, body)
	if got := readEntry(t, reopened, first, d.Surface); got.Input != d.Input || got.Context != first {
		t.Fatalf("wrong first entry: %+v", got)
	}
	secondContext := identityContext()
	secondContext.Snapshot.Commit = strings.Repeat("b", 40)
	second := contextKey(t, secondContext)
	// A descriptor prepared for another context is immediately reusable. Lookup
	// does not create the new entry: that belongs to background bookkeeping.
	requireHit(t, reopened, d, body)
	if _, err := os.Stat(s.entryPath(second, d.Surface)); !os.IsNotExist(err) {
		t.Fatalf("Lookup wrote an entry for the new context: %v", err)
	}
	entry := Entry{Version: IdentityVersion, Context: second, Surface: d.Surface, Input: d.Input}
	if err := reopened.RecordEntry(entry); err != nil {
		t.Fatal(err)
	}
	if got := readEntry(t, s, second, d.Surface); got != entry {
		t.Fatalf("second context = %+v, want %+v", got, entry)
	}
	requireHit(t, s, d, body)
	// Even absent context maps cannot invalidate a directly addressed hit.
	if err := os.RemoveAll(filepath.Join(s.Root(), "entries")); err != nil {
		t.Fatal(err)
	}
	requireHit(t, s, d, body)
}

func TestStoreRequiresExactInputSurfaceAndRenderer(t *testing.T) {
	s, _, _ := localStore(t)
	body := []byte("prepared")
	d := renderedDescriptor(t, identityInputs(), body)
	if err := s.Publish(contextKey(t, identityContext()), d, body); err != nil {
		t.Fatal(err)
	}
	changedInputs := identityInputs()
	changedInputs.Values[0].Value = []byte("changed authored bytes")
	for name, mutate := range map[string]func(*Descriptor){
		"input":                  func(d *Descriptor) { d.Input = inputKey(t, changedInputs) },
		"renderer":               func(d *Descriptor) { d.Renderer.ID += "-new" },
		"renderer format":        func(d *Descriptor) { d.Renderer.FormatVersion++ },
		"representation":         func(d *Descriptor) { d.Surface.Representation = "plain-text" },
		"representation version": func(d *Descriptor) { d.Surface.Version++ },
		"target":                 func(d *Descriptor) { d.Surface.Target += ":other" },
		"invalid input":          func(d *Descriptor) { d.Input = "" },
		"invalid surface":        func(d *Descriptor) { d.Surface.Version = 0 },
		"invalid renderer":       func(d *Descriptor) { d.Renderer.ID = "" },
	} {
		t.Run(name, func(t *testing.T) {
			changed := d
			mutate(&changed)
			if _, ok := s.Lookup(changed.Input, changed.Surface, changed.Renderer); ok {
				t.Fatal("incompatible expectation hit a prepared fragment")
			}
		})
	}
	// A context selecting the old key cannot override a newly expected input.
	entry := readEntry(t, s, contextKey(t, identityContext()), d.Surface)
	if entry.Input != d.Input {
		t.Fatal("test requires an existing context entry")
	}
	if _, ok := s.Lookup(inputKey(t, changedInputs), d.Surface, d.Renderer); ok {
		t.Fatal("context-only hit served obsolete input")
	}
}

func TestStoreDeduplicatesImmutableObjects(t *testing.T) {
	s, _, _ := localStore(t)
	body := []byte("same rendered bytes")
	first := renderedDescriptor(t, identityInputs(), body)
	inputs := identityInputs()
	inputs.Values[0].Value = []byte("a different input that renders the same")
	second := renderedDescriptor(t, inputs, body)
	context := contextKey(t, identityContext())
	if err := s.Publish(context, first, body); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(s.objectPath(first.Output))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Publish(context, second, body); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(s.objectPath(first.Output))
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(before, after) {
		t.Fatal("publication replaced an immutable existing object")
	}
	objects, err := os.ReadDir(filepath.Join(s.Root(), "objects"))
	if err != nil || len(objects) != 1 {
		t.Fatalf("objects = %v, %v; want one deduplicated object", objects, err)
	}
	requireHit(t, s, first, body)
	requireHit(t, s, second, body)
	if got := readEntry(t, s, context, first.Surface); got.Input != second.Input {
		t.Fatal("context/surface entry did not select its latest prepared input")
	}
}

func TestStoreMissingObjectAndOwnedBytes(t *testing.T) {
	s, _, _ := localStore(t)
	body := []byte("owned prepared explanation")
	d := renderedDescriptor(t, identityInputs(), body)
	if err := s.Publish(contextKey(t, identityContext()), d, body); err != nil {
		t.Fatal(err)
	}
	owned := requireHit(t, s, d, body)
	other := requireHit(t, s, d, body)
	other.Body[0] = '!'
	if !bytes.Equal(owned.Body, body) {
		t.Fatal("two lookups shared mutable output memory")
	}
	// Exercise the actual descriptor-read/object-open boundary without adding a
	// fault injection framework: remove the object after readDescriptor returns,
	// then execute the same readOutput operation used by Lookup.
	descriptor, ok := s.readDescriptor(d.Input)
	if !ok {
		t.Fatal("descriptor missing")
	}
	if err := os.Remove(s.objectPath(d.Output)); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.readOutput(descriptor); ok {
		t.Fatal("object removed before open was reported as a hit")
	}
	if _, ok := s.Lookup(d.Input, d.Surface, d.Renderer); ok {
		t.Fatal("pruned output hit")
	}
	if !bytes.Equal(owned.Body, body) {
		t.Fatal("pruning invalidated already owned output bytes")
	}
	context := contextKey(t, identityContext())
	if err := os.Remove(s.entryPath(context, d.Surface)); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordEntry(Entry{Version: IdentityVersion, Context: context, Surface: d.Surface, Input: d.Input}); err == nil {
		t.Fatal("entry published for absent object")
	}
	if _, err := os.Stat(s.entryPath(context, d.Surface)); !os.IsNotExist(err) {
		t.Fatal("failed entry write left a new entry")
	}
	if err := os.Remove(s.descriptorPath(d.Input)); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(owned.Descriptor, d) {
		t.Fatal("pruning invalidated the already owned verified descriptor")
	}
	// The caller can republish both owned values after GC races its background
	// context association, without reopening a descriptor that no longer exists.
	if err := s.Publish(context, owned.Descriptor, owned.Body); err != nil {
		t.Fatal(err)
	}
	requireHit(t, s, d, body)
}

func TestStoreDamagedRecordsMiss(t *testing.T) {
	for _, damage := range []string{"missing descriptor", "truncated descriptor", "wrong input", "wrong renderer", "wrong surface", "wrong version", "absent dependencies", "unsupported dependencies", "missing content type", "invalid digest", "truncated object", "changed object"} {
		t.Run(damage, func(t *testing.T) {
			s, _, _ := localStore(t)
			body := []byte("a prepared complete fragment")
			d := renderedDescriptor(t, identityInputs(), body)
			if err := s.Publish(contextKey(t, identityContext()), d, body); err != nil {
				t.Fatal(err)
			}
			var err error
			switch damage {
			case "missing descriptor":
				err = os.Remove(s.descriptorPath(d.Input))
			case "truncated descriptor":
				err = os.WriteFile(s.descriptorPath(d.Input), []byte(`{"version":`), 0o600)
			case "truncated object":
				err = os.WriteFile(s.objectPath(d.Output), body[:3], 0o600)
			case "changed object":
				err = os.WriteFile(s.objectPath(d.Output), bytes.Repeat([]byte("!"), len(body)), 0o600)
			default:
				changed := d
				switch damage {
				case "wrong input":
					changed.Input = InputKey("input:v1:sha256:" + strings.Repeat("b", 64))
				case "wrong renderer":
					changed.Renderer.ID = "incompatible"
				case "wrong surface":
					changed.Surface.Representation = "incompatible"
				case "wrong version":
					changed.Version++
				case "absent dependencies":
					changed.Dependencies = nil
				case "unsupported dependencies":
					changed.Dependencies = []OutputDigest{DigestOutput(nil)}
				case "missing content type":
					changed.ContentType = ""
				case "invalid digest":
					changed.Output = "invalid"
				}
				err = store.WriteJSON(s.descriptorPath(d.Input), changed, false)
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := s.Lookup(d.Input, d.Surface, d.Renderer); ok {
				t.Fatal("damaged record hit")
			}
		})
	}
}

func TestStoreInterruptedPublicationOrder(t *testing.T) {
	for _, stop := range []string{"object", "descriptor", "entry"} {
		t.Run(stop, func(t *testing.T) {
			s, _, _ := localStore(t)
			body := []byte("complete bytes")
			d := renderedDescriptor(t, identityInputs(), body)
			context := contextKey(t, identityContext())
			// A destination occupied by a directory forces the existing atomic
			// writer to fail at that publication step, without new fault hooks.
			paths := map[string]string{"object": s.objectPath(d.Output), "descriptor": s.descriptorPath(d.Input), "entry": s.entryPath(context, d.Surface)}
			if err := os.MkdirAll(paths[stop], 0o700); err != nil {
				t.Fatal(err)
			}
			if err := s.Publish(context, d, body); err == nil {
				t.Fatal("blocked publication unexpectedly succeeded")
			}
			if stop != "object" {
				got, err := os.ReadFile(s.objectPath(d.Output))
				if err != nil || !bytes.Equal(got, body) {
					t.Fatalf("object was not published first: %q, %v", got, err)
				}
			}
			_, hit := s.Lookup(d.Input, d.Surface, d.Renderer)
			if hit != (stop == "entry") {
				t.Fatalf("hit = %v after interruption at %s", hit, stop)
			}
			if stop != "entry" {
				if _, err := os.Stat(s.entryPath(context, d.Surface)); !os.IsNotExist(err) {
					t.Fatalf("entry appeared before its dependencies: %v", err)
				}
			}
			if stop == "object" {
				if _, err := os.Stat(s.descriptorPath(d.Input)); !os.IsNotExist(err) {
					t.Fatalf("descriptor appeared before output object: %v", err)
				}
			}
			if err := os.RemoveAll(paths[stop]); err != nil {
				t.Fatal(err)
			}
			if err := s.Publish(context, d, body); err != nil {
				t.Fatal(err)
			}
			requireHit(t, s, d, body)
			readEntry(t, s, context, d.Surface)
		})
	}
}

func TestStoreRejectsInvalidPublicationBeforeWriting(t *testing.T) {
	s, _, _ := localStore(t)
	body := []byte("prepared")
	d := renderedDescriptor(t, identityInputs(), body)
	context := contextKey(t, identityContext())
	for _, invalid := range []string{"context", "body", "dependencies", "descriptor"} {
		candidate := d
		selected := context
		bytes := body
		switch invalid {
		case "context":
			selected = "invalid"
		case "body":
			bytes = []byte("not the output digest")
		case "dependencies":
			candidate.Dependencies = nil
		case "descriptor":
			candidate.Version++
		}
		if err := s.Publish(selected, candidate, bytes); err == nil {
			t.Fatalf("accepted invalid %s", invalid)
		}
	}
	entries, err := os.ReadDir(s.Root())
	if err != nil || len(entries) != 0 {
		t.Fatalf("invalid publication wrote files: %v, %v", entries, err)
	}
	if err := s.RecordEntry(Entry{}); err == nil {
		t.Fatal("accepted invalid context entry")
	}
	entry := Entry{Version: IdentityVersion, Context: context, Surface: d.Surface, Input: d.Input}
	if err := s.RecordEntry(entry); err == nil {
		t.Fatal("accepted entry without a prepared descriptor")
	}
	if err := s.Publish(context, d, body); err != nil {
		t.Fatal(err)
	}
	// Existing objects are never overwritten, including when damaged. Readers
	// miss and an explicit caller receives the publication failure instead.
	if err := os.WriteFile(s.objectPath(d.Output), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Publish(context, d, body); err == nil {
		t.Fatal("publication accepted a corrupt existing object")
	}
	if _, hit := s.Lookup(d.Input, d.Surface, d.Renderer); hit {
		t.Fatal("corrupt existing object hit")
	}
}

func TestStoreWritersContendButLookupDoesNot(t *testing.T) {
	s, owner, base := localStore(t)
	body := []byte("already ready")
	d := renderedDescriptor(t, identityInputs(), body)
	context := contextKey(t, identityContext())
	if err := s.Publish(context, d, body); err != nil {
		t.Fatal(err)
	}
	other, err := Open(base, owner)
	if err != nil {
		t.Fatal(err)
	}
	if other.mutation != s.mutation {
		t.Fatal("separate handles did not share the in-process mutation lock")
	}
	for _, lock := range []string{"in-process", "bucket"} {
		t.Run(lock, func(t *testing.T) {
			release := make(chan struct{})
			held := make(chan struct{})
			lockDone := make(chan error, 1)
			go func() {
				operation := func() error { close(held); <-release; return nil }
				if lock == "in-process" {
					s.mutation.Lock()
					defer s.mutation.Unlock()
					lockDone <- operation()
				} else {
					lockDone <- store.WithSagaLock(s.Root(), time.Second, operation)
				}
			}()
			select {
			case <-held:
			case err := <-lockDone:
				t.Fatalf("failed to acquire %s lock: %v", lock, err)
			case <-time.After(time.Second):
				t.Fatal("lock holder did not start")
			}
			defer close(release)
			inputs := identityInputs()
			inputs.Values[0].Value = []byte(lock)
			pending := renderedDescriptor(t, inputs, []byte(lock))
			published := make(chan error, 1)
			go func() { published <- other.Publish(context, pending, []byte(lock)) }()
			select {
			case err := <-published:
				t.Fatalf("writer bypassed %s lock: %v", lock, err)
			case <-time.After(40 * time.Millisecond):
			}
			if _, err := os.Stat(s.objectPath(pending.Output)); !os.IsNotExist(err) {
				t.Fatalf("object was written outside %s lock: %v", lock, err)
			}
			read := make(chan bool, 1)
			go func() { _, ok := other.Lookup(d.Input, d.Surface, d.Renderer); read <- ok }()
			select {
			case ok := <-read:
				if !ok {
					t.Fatal("ready lookup missed while writer lock held")
				}
			case <-time.After(500 * time.Millisecond):
				t.Fatal("Lookup waited for a writer lock")
			}
			// Release before waiting for the contending writer, including when a
			// failed assertion exits early via the defer above.
			release <- struct{}{}
			if err := <-lockDone; err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-published:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("writer did not finish after release")
			}
			requireHit(t, s, pending, []byte(lock))
		})
	}
}

func TestStorePlacementAndAuthoredSagaUnchanged(t *testing.T) {
	s, owner, base := localStore(t)
	for name, body := range map[string]string{"saga.json": `{"id":"authored"}`, "nested/essay.md": "# Authored explanation\n"} {
		path := filepath.Join(owner.SagaRoot, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	before := treeState(t, owner.SagaRoot)
	body := []byte("derived")
	d := renderedDescriptor(t, identityInputs(), body)
	if err := s.Publish(contextKey(t, identityContext()), d, body); err != nil {
		t.Fatal(err)
	}
	requireHit(t, s, d, body)
	t.Setenv(DirEnv, base)
	defaultStore, err := Default(owner)
	if err != nil || defaultStore.Root() != s.Root() {
		t.Fatalf("override = %v, %v; want original bucket", defaultStore, err)
	}
	if !strings.Contains(s.Root(), filepath.Join("fragments", "v1")) {
		t.Fatal("fragment records not separated from comparison cache")
	}
	// The owning root, not an exporter input directory, selects the bucket.
	alias := filepath.Join(t.TempDir(), "owner-alias")
	if err := os.Symlink(owner.SagaRoot, alias); err != nil {
		t.Fatal(err)
	}
	viaAlias, err := Open(base, CacheOwner{SagaRoot: alias})
	if err != nil || viaAlias.Root() != s.Root() {
		t.Fatalf("owner alias did not select original bucket: %v, %v", viaAlias, err)
	}
	temporaryOwner := CacheOwner{SagaRoot: filepath.Join(t.TempDir(), "temporary.saga")}
	temporary, err := Open(base, temporaryOwner)
	if err != nil || temporary.Root() == s.Root() {
		t.Fatalf("different original owner shared bucket: %v, %v", temporary, err)
	}
	for _, root := range []string{owner.SagaRoot, filepath.Join(owner.SagaRoot, "generated"), filepath.Join(alias, "generated")} {
		if _, err := Open(root, owner); err == nil {
			t.Fatalf("accepted cache inside authored Saga: %s", root)
		}
	}
	// A safe-looking base with a child symlink into authored data is rejected
	// before any objects or directories can be created there.
	aliasedBase := t.TempDir()
	if err := os.Symlink(owner.SagaRoot, filepath.Join(aliasedBase, "fragments")); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(aliasedBase, owner); err == nil {
		t.Fatal("accepted fragment subtree alias into authored Saga")
	}
	if after := treeState(t, owner.SagaRoot); !reflect.DeepEqual(before, after) {
		t.Fatalf("authored Saga changed:\nbefore: %v\nafter: %v", before, after)
	}
}

func treeState(t *testing.T, root string) map[string]string {
	t.Helper()
	state := map[string]string{}
	if err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		state[rel] = fmt.Sprintf("%v %v", info.Mode(), info.ModTime())
		if !entry.IsDir() {
			body, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			state[rel] += string(body)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return state
}
