package fragmentcache

import (
	"strings"
	"testing"
)

func TestSharedKeysNativeAddresses(t *testing.T) {
	input := inputKey(t, identityInputs())
	contextKey := contextKey(t, identityContext())
	output := DigestOutput([]byte("ready bytes"))
	if got, err := SharedDescriptorKey(input); err != nil || got != "fragments/"+string(input)+"/descriptor" {
		t.Fatalf("descriptor address: %q, %v", got, err)
	}
	if got, err := SharedObjectKey(output); err != nil || got != "objects/"+string(output) {
		t.Fatalf("object address: %q, %v", got, err)
	}
	surface := identityInputs().Surface
	entry, err := SharedEntryKey(contextKey, surface)
	if err != nil {
		t.Fatal(err)
	}
	// Independently computed SHA-256 of the fixed native Surface JSON record.
	want := "contexts/" + string(contextKey) + "/surfaces/5af249222b21b0aa235c61fe613966c29e56f1329e333654f9e4ff2bc29df212/entry"
	if entry != want {
		t.Fatalf("canonical entry address: %q; want %q", entry, want)
	}
	changed := surface
	changed.Representation = "native-full"
	other, err := SharedEntryKey(contextKey, changed)
	if err != nil || other == entry {
		t.Fatalf("representation alias: %q, %v", other, err)
	}
	changed = surface
	changed.Target = "https://example.test/../../outside?x=1#anchor"
	other, err = SharedEntryKey(contextKey, changed)
	if err != nil || strings.ContainsAny(strings.TrimPrefix(other, "contexts/"+string(contextKey)+"/surfaces/"), "?#") || strings.Contains(other, "../") {
		t.Fatalf("target escaped the hashed native surface: %q, %v", other, err)
	}
}

func TestSharedKeysRejectInvalidIdentities(t *testing.T) {
	if _, err := SharedDescriptorKey(InputKey("../descriptor")); err == nil {
		t.Fatal("invalid expected input admitted")
	}
	if _, err := SharedObjectKey(OutputDigest("sha256:short")); err == nil {
		t.Fatal("invalid object digest admitted")
	}
	if _, err := SharedEntryKey(ContextKey("../context"), identityInputs().Surface); err == nil {
		t.Fatal("invalid context address admitted")
	}
	if _, err := SharedEntryKey(contextKey(t, identityContext()), Surface{}); err == nil {
		t.Fatal("invalid native surface admitted")
	}
}
