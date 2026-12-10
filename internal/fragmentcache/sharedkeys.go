package fragmentcache

import "encoding/json"

// Shared transport limits bound untrusted network reads, not native rendering
// eligibility. An oversized shared artifact misses and may be generated locally.
const (
	MaxSharedRecordBytes  int64 = 1 << 20
	MaxSharedObjectBytes  int64 = 64 << 20
	SharedRecordMediaType       = "application/json"
	// Objects contain exact bytes. The native Descriptor owns response media:
	// identical output bytes can legitimately have different native media types.
	SharedObjectMediaType = "application/octet-stream"
)

// SharedDescriptorKey addresses a native descriptor by its complete expected
// input identity. It needs neither a context entry nor a complete site manifest.
// Keys are relative to the independently configured read/upload namespaces.
func SharedDescriptorKey(input InputKey) (string, error) {
	if err := input.Validate(); err != nil {
		return "", err
	}
	return "fragments/" + string(input) + "/descriptor", nil
}

func SharedObjectKey(output OutputDigest) (string, error) {
	if err := output.Validate(); err != nil {
		return "", err
	}
	return "objects/" + string(output), nil
}

// SharedEntryKey uses the same canonical native Surface encoding as the local
// entry path. A context address alone does not prove immutable capture; the
// publisher must separately validate its selected committed SnapshotContext.
func SharedEntryKey(contextKey ContextKey, surface Surface) (string, error) {
	if err := contextKey.Validate(); err != nil {
		return "", err
	}
	if err := surface.Validate(); err != nil {
		return "", err
	}
	encoded, err := json.Marshal(surface)
	if err != nil {
		return "", err
	}
	return "contexts/" + string(contextKey) + "/surfaces/" + pathDigest(string(encoded)) + "/entry", nil
}
