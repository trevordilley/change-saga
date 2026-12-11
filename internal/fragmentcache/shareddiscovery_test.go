package fragmentcache

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestSharedDiscoverySubsetPublishImportConflictAndInterruption(t *testing.T) {
	native, descriptor, body := sharedPublishFixture(t)
	data := []byte(`{"version":1,"native":"owned discovery subset"}`)
	unit, err := NewSharedDiscoveryUnit(identityContext(), descriptor, data)
	if err != nil {
		t.Fatal(err)
	}
	options := sharedPublishOptions()
	remote := sharedPublishNewFake()
	if err = native.Publish(t.Context(), options, remote); err != nil {
		t.Fatal(err)
	}
	binding := sharedPublishKey(unit.records[1].key)
	remote.fail = func(method, key string) error {
		if method == "PUT" && key == binding {
			return sharedPublishHTTPError(503)
		}
		return nil
	}
	if err = unit.Publish(t.Context(), options, remote); err == nil {
		t.Fatal("ignored interrupted metadata association")
	}
	if _, ok := remote.objects[sharedPublishKey(unit.records[2].key)]; ok {
		t.Fatal("context association preceded input/chunk")
	}
	remote.fail = nil
	if err = unit.Publish(t.Context(), options, remote); err != nil {
		t.Fatal(err)
	}
	f := newSharedReadFixture(t, time.Second, func(w http.ResponseWriter, r *http.Request) {
		object, ok := remote.objects[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", object.media)
		_, _ = w.Write(object.body)
	})
	hit := f.reader.LookupWithDiscovery(t.Context(), descriptor.Input, descriptor.Surface, descriptor.Renderer, nil)
	if hit.Outcome != SharedReadHit || !bytes.Equal(hit.Fragment.Body, body) || !bytes.Equal(hit.Discovery, data) {
		t.Fatal(hit.Outcome, hit.Err, string(hit.Discovery))
	}
	trace := len(remote.trace)
	if err = unit.Publish(t.Context(), options, remote); err != nil {
		t.Fatal(err)
	}
	for _, op := range remote.trace[trace:] {
		if strings.HasPrefix(op, "PUT ") {
			t.Fatal("unchanged metadata was overwritten")
		}
	}
	changed, err := NewSharedDiscoveryUnit(identityContext(), descriptor, []byte(`{"version":1,"native":"different"}`))
	if err != nil {
		t.Fatal(err)
	}
	if err = changed.Publish(t.Context(), options, remote); !errors.Is(err, ErrSharedPublishConflict) {
		t.Fatal("immutable input metadata conflict was ignored", err)
	}
	// Tampering cannot change native body validation; corrupt chunks simply miss.
	remote.objects[sharedPublishKey(unit.records[0].key)] = sharedPublishStored{body: []byte(`{}`), media: SharedRecordMediaType}
	hit = f.reader.LookupWithDiscovery(t.Context(), descriptor.Input, descriptor.Surface, descriptor.Renderer, nil)
	if hit.Outcome != SharedReadHit || len(hit.Discovery) != 0 {
		t.Fatal("tampered metadata served or discarded native bytes")
	}
	var assoc discoveryAssociation
	if err = json.Unmarshal(unit.records[2].body, &assoc); err != nil || assoc.Context == "" {
		t.Fatal("lost commit context association", err)
	}
}
