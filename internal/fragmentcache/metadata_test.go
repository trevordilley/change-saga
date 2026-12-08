package fragmentcache

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestStoreResponseMetadataCompatibilityAndBodyDigest(t *testing.T) {
	s, _, _ := localStore(t)
	body := []byte("native partial bytes")
	d := renderedDescriptor(t, identityInputs(), body)
	context := contextKey(t, identityContext())
	if err := s.Publish(context, d, body); err != nil {
		t.Fatal(err)
	}
	encoded, err := os.ReadFile(s.descriptorPath(d.Input))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	if fields["status"] != nil || fields["headers"] != nil {
		t.Fatal("legacy defaults changed serialized narrative format")
	}
	legacy, ok := s.Lookup(d.Input, d.Surface, d.Renderer)
	if !ok || legacy.Descriptor.Status != 0 || len(legacy.Descriptor.Headers) != 0 {
		t.Fatal("legacy descriptor no longer reuses")
	}
	d.Status = 206
	d.Headers = []Header{{Name: HeaderTotal, Value: "12"}, {Name: HeaderReturned, Value: "4"}, {Name: HeaderHasMore, Value: "true"}, {Name: HeaderNextCursor, Value: "opaque-native-cursor"}, {Name: HeaderVary, Value: "HX-Request, HX-Target"}}
	if err := s.Publish(context, d, body); err != nil {
		t.Fatal(err)
	}
	hit, ok := s.Lookup(d.Input, d.Surface, d.Renderer)
	if !ok || hit.Descriptor.Status != 206 || !reflect.DeepEqual(hit.Descriptor.Headers, d.Headers) {
		t.Fatal("lost native response metadata")
	}
	if hit.Descriptor.Output != DigestOutput(body) || string(hit.Body) != string(body) {
		t.Fatal("metadata was placed in body digest/object")
	}
	hit.Descriptor.Headers[0].Value = "999"
	again, ok := s.Lookup(d.Input, d.Surface, d.Renderer)
	if !ok || again.Descriptor.Headers[0].Value != "12" {
		t.Fatal("lookup metadata aliases another result")
	}
}

func TestStoreRejectsTransientAndUnsafeResponseMetadata(t *testing.T) {
	for _, test := range []struct {
		name    string
		status  int
		headers []Header
	}{
		{name: "loading", status: 202},
		{name: "error", status: 500},
		{name: "cookie", headers: []Header{{Name: "Set-Cookie", Value: "secret"}}},
		{name: "auth", headers: []Header{{Name: "Authorization", Value: "secret"}}},
		{name: "retry", headers: []Header{{Name: HeaderRetryAfter, Value: "1"}}},
		{name: "inject", headers: []Header{{Name: HeaderNextCursor, Value: "cursor\r\nSet-Cookie: secret"}}},
		{name: "count", headers: []Header{{Name: HeaderTotal, Value: "-1"}}},
		{name: "duplicate", headers: []Header{{Name: HeaderTotal, Value: "1"}, {Name: HeaderTotal, Value: "2"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			s, _, _ := localStore(t)
			body := []byte("native response")
			d := renderedDescriptor(t, identityInputs(), body)
			d.Status, d.Headers = test.status, test.headers
			if err := s.Publish(contextKey(t, identityContext()), d, body); err == nil {
				t.Fatal("published invalid success descriptor")
			}
			entries, err := os.ReadDir(s.Root())
			if err != nil || len(entries) != 0 {
				t.Fatalf("invalid metadata wrote files: %v %v", entries, err)
			}
		})
	}
}
