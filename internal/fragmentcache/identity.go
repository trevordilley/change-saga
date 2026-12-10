// Package fragmentcache defines derived presentation records outside authored
// Saga data. Identity computation operates only on supplied values: it does not
// read files, discover Git state, or render content.
package fragmentcache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// IdentityVersion versions the encoding and record contract independently of
// authored Saga schemas and of the renderer's format.
const IdentityVersion = 1

type NamespaceKind string

const (
	PortableNamespace NamespaceKind = "portable"
	LocalNamespace    NamespaceKind = "local"
)

// Namespace is caller-supplied. A local opaque ID is never a claim of portable
// repository equivalence, even if its ID equals a portable namespace's ID.
// This package does not infer equivalence from paths or remotes.
type Namespace struct {
	Kind NamespaceKind `json:"kind"`
	ID   string        `json:"id"`
}

func (n Namespace) Validate() error {
	if n.Kind != PortableNamespace && n.Kind != LocalNamespace {
		return fmt.Errorf("repository namespace requires a portable or local tag")
	}
	return required("repository namespace ID", n.ID)
}

type SnapshotKind string

const (
	CommittedSnapshot SnapshotKind = "committed"
	LocalObservation  SnapshotKind = "local-observation"
)

// SnapshotIdentity is a tagged union. CommittedSnapshot is a contract with an
// immutable-source caller, not proof that working files match Commit. Neither
// HEAD nor file stats establish that proof. Observation is an opaque private
// capture identity; it must not be published as a committed snapshot.
type SnapshotIdentity struct {
	Kind        SnapshotKind `json:"kind"`
	Commit      string       `json:"commit,omitempty"`
	Observation string       `json:"observation,omitempty"`
}

func (s SnapshotIdentity) Validate() error {
	switch s.Kind {
	case CommittedSnapshot:
		if !fullOID(s.Commit) || s.Observation != "" {
			return fmt.Errorf("committed snapshot requires only a full lowercase object ID")
		}
	case LocalObservation:
		if s.Commit != "" {
			return fmt.Errorf("local observation cannot claim a commit")
		}
		return required("local observation identity", s.Observation)
	default:
		return fmt.Errorf("snapshot requires a committed or local-observation tag")
	}
	return nil
}

// SourceContext identifies source inputs when the selected view uses them.
// An absent source is distinct from a source with a local observation.
type SourceContext struct {
	Repository Namespace        `json:"repository"`
	Snapshot   SnapshotIdentity `json:"snapshot"`
	// Native comparison inputs can differ even at the same source commit.
	ComparisonIdentity string `json:"comparison_identity,omitempty"`
}

type ComparisonKind string

const (
	NoComparison        ComparisonKind = "none"
	CommittedComparison ComparisonKind = "committed"
)

// Comparison explicitly records absence for ordinary prose. A comparison names
// exact source commits, never refs such as HEAD or WORKTREE.
type Comparison struct {
	Kind ComparisonKind `json:"kind"`
	Base string         `json:"base,omitempty"`
	Head string         `json:"head,omitempty"`
}

func (c Comparison) Validate() error {
	switch c.Kind {
	case NoComparison:
		if c.Base == "" && c.Head == "" {
			return nil
		}
	case CommittedComparison:
		if fullOID(c.Base) && fullOID(c.Head) && len(c.Base) == len(c.Head) {
			return nil
		}
	}
	return fmt.Errorf("comparison requires explicit none or two full same-format committed object IDs")
}

// Renderer identifies compatible markup and the derived presentation format.
// ID is supplied by the renderer (for example the native rendererIdentity).
type Renderer struct {
	ID            string `json:"id"`
	FormatVersion int    `json:"format_version"`
}

func (r Renderer) Validate() error {
	if err := required("renderer ID", r.ID); err != nil {
		return err
	}
	if r.FormatVersion < 1 {
		return fmt.Errorf("renderer format version must be positive")
	}
	return nil
}

// SnapshotContext addresses the view selected by a reader, independently of the
// fragments reused to satisfy it. SagaPath is canonical slash-separated and
// repository-relative; "." names a Saga at the repository root.
type SnapshotContext struct {
	Version    int              `json:"version"`
	Repository Namespace        `json:"repository"`
	SagaID     string           `json:"saga_id"`
	SagaPath   string           `json:"saga_path"`
	Snapshot   SnapshotIdentity `json:"snapshot"`
	Source     *SourceContext   `json:"source,omitempty"`
	Comparison Comparison       `json:"comparison"`
	Renderer   Renderer         `json:"renderer"`
	// FactsReceipt binds native observations not implied by the selected OIDs
	// (for example review landing). Empty preserves the original v1 encoding.
	FactsReceipt string `json:"facts_receipt,omitempty"`
}

func (c SnapshotContext) Validate() error {
	if c.FactsReceipt != "" {
		if err := validateAddress(c.FactsReceipt, "facts:v1:sha256:"); err != nil {
			return err
		}
	}
	if err := version(c.Version); err != nil {
		return err
	}
	if err := c.Repository.Validate(); err != nil {
		return err
	}
	if err := required("Saga ID", c.SagaID); err != nil {
		return err
	}
	if err := required("Saga path", c.SagaPath); err != nil {
		return err
	}
	if path.IsAbs(c.SagaPath) || path.Clean(c.SagaPath) != c.SagaPath ||
		c.SagaPath == ".." || strings.HasPrefix(c.SagaPath, "../") ||
		strings.ContainsAny(c.SagaPath, "\\\x00") || (len(c.SagaPath) > 1 && c.SagaPath[1] == ':') {
		return fmt.Errorf("Saga path must be canonical and repository-relative")
	}
	if err := c.Snapshot.Validate(); err != nil {
		return err
	}
	if c.Source != nil {
		if err := c.Source.Repository.Validate(); err != nil {
			return err
		}
		if err := c.Source.Snapshot.Validate(); err != nil {
			return err
		}
		if c.Snapshot.Kind == CommittedSnapshot && c.Source.Snapshot.Kind != CommittedSnapshot {
			return fmt.Errorf("committed context cannot contain a local source observation")
		}
	}
	if err := c.Comparison.Validate(); err != nil {
		return err
	}
	if c.Comparison.Kind == CommittedComparison && c.Source == nil {
		return fmt.Errorf("comparison requires a source context")
	}
	return c.Renderer.Validate()
}

// CacheOwner selects private placement only. Exporters must retain the original
// owner even while reading from a temporary selected tree. It is deliberately
// absent from all portable records, context keys and render-input keys.
type CacheOwner struct {
	SagaRoot string `json:"-"`
}

func (o CacheOwner) Validate() error {
	if !filepath.IsAbs(o.SagaRoot) || strings.ContainsRune(o.SagaRoot, '\x00') {
		return fmt.Errorf("cache owner requires an absolute Saga root")
	}
	return nil
}

// Surface is a comparable key: target plus representation and its version.
// It distinguishes variants such as narrative HTML versus another representation.
type Surface struct {
	Target         string `json:"target"`
	Representation string `json:"representation"`
	Version        int    `json:"version"`
}

func (s Surface) Validate() error {
	if err := required("surface target", s.Target); err != nil {
		return err
	}
	if err := required("surface representation", s.Representation); err != nil {
		return err
	}
	if s.Version < 1 {
		return fmt.Errorf("representation version must be positive")
	}
	return nil
}

// InputValue is one named captured value in an ordered input schema. Value is
// exact bytes, not an object to serialize, a callback, or a file to read later.
// Capture owns the field schema and must include every value the renderer uses,
// including full landmark selectors/regions and relative entrypoint paths.
type InputValue struct {
	Name  string `json:"name"`
	Value []byte `json:"value"`
}

// CapturedInputs contains only representation dependencies. No snapshot commit,
// global freshness fingerprint, owner path or source HEAD is added implicitly.
// A renderer that consumes such context must capture it explicitly in Values.
// Callers own these values and must not mutate them while hashing/rendering.
type CapturedInputs struct {
	Version  int          `json:"version"`
	Surface  Surface      `json:"surface"`
	Renderer Renderer     `json:"renderer"`
	Values   []InputValue `json:"values"`
}

func (i CapturedInputs) Fingerprint() (InputKey, error) {
	if err := version(i.Version); err != nil {
		return "", err
	}
	if err := i.Surface.Validate(); err != nil {
		return "", err
	}
	if err := i.Renderer.Validate(); err != nil {
		return "", err
	}
	// Normalize absent/empty byte slices to the same exact empty byte value.
	// Copy the slice of records so normalization never changes caller data.
	values := make([]InputValue, len(i.Values))
	for n, v := range i.Values {
		if err := required("input value name", v.Name); err != nil {
			return "", err
		}
		values[n] = v
		if v.Value == nil {
			values[n].Value = []byte{}
		}
	}
	i.Values = values
	return InputKey(address("input", i)), nil
}

type ContextKey string
type InputKey string
type OutputDigest string

func (k ContextKey) Validate() error   { return validateAddress(string(k), "context:v1:sha256:") }
func (k InputKey) Validate() error     { return validateAddress(string(k), "input:v1:sha256:") }
func (d OutputDigest) Validate() error { return validateAddress(string(d), "sha256:") }

func (c SnapshotContext) Key() (ContextKey, error) {
	if err := c.Validate(); err != nil {
		return "", err
	}
	return ContextKey(address("context", c)), nil
}

// DigestOutput identifies exact output bytes. The sha256 tag and distinct Go
// type identify the output domain; no prefix is inserted into the hashed bytes.
func DigestOutput(body []byte) OutputDigest {
	sum := sha256.Sum256(body)
	return OutputDigest("sha256:" + hex.EncodeToString(sum[:]))
}

// Descriptor selects an immutable output object by an input fingerprint. The
// first narrative HTML family supplies an explicit empty Dependencies list.
// These are cache records, not authored Saga records or complete site manifests.
type Descriptor struct {
	Version      int            `json:"version"`
	Input        InputKey       `json:"input"`
	Surface      Surface        `json:"surface"`
	Renderer     Renderer       `json:"renderer"`
	ContentType  string         `json:"content_type"`
	Output       OutputDigest   `json:"output"`
	Dependencies []OutputDigest `json:"dependencies"`
	// Zero/absent metadata retains the original narrative 200/no-header format.
	Status  int      `json:"status,omitempty"`
	Headers []Header `json:"headers,omitempty"`
}

func (d Descriptor) Validate() error {
	if err := version(d.Version); err != nil {
		return err
	}
	if err := d.Input.Validate(); err != nil {
		return err
	}
	if err := d.Surface.Validate(); err != nil {
		return err
	}
	if err := d.Renderer.Validate(); err != nil {
		return err
	}
	if err := required("content type", d.ContentType); err != nil {
		return err
	}
	if err := ValidateResponseMetadata(d.Status, d.Headers, true); err != nil {
		return err
	}
	if err := d.Output.Validate(); err != nil {
		return err
	}
	if d.Dependencies == nil {
		return fmt.Errorf("descriptor requires an explicit dependency list")
	}
	for _, dependency := range d.Dependencies {
		if err := dependency.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// Entry associates one independently ready context/surface with a descriptor.
// Consumers must still match the current input key and verify output bytes;
// an entry is neither a completeness claim nor proof of immutable capture.
type Entry struct {
	Version int        `json:"version"`
	Context ContextKey `json:"context"`
	Surface Surface    `json:"surface"`
	Input   InputKey   `json:"input"`
}

func (e Entry) Validate() error {
	if err := version(e.Version); err != nil {
		return err
	}
	if err := e.Context.Validate(); err != nil {
		return err
	}
	if err := e.Surface.Validate(); err != nil {
		return err
	}
	return e.Input.Validate()
}

// address uses a fixed struct-only JSON schema (no maps or custom marshalers).
// JSON gives unambiguous string/byte boundaries and declared field order. Both
// the preimage and resulting address carry a domain and encoding version.
func address(domain string, value any) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		panic(err) // All private callers supply the fixed structs above.
	}
	sum := sha256.Sum256(append([]byte("change-saga/fragmentcache/"+domain+"/v1\x00"), encoded...))
	return domain + ":v1:sha256:" + hex.EncodeToString(sum[:])
}

func version(v int) error {
	if v != IdentityVersion {
		return fmt.Errorf("unsupported fragment identity version %d", v)
	}
	return nil
}

func required(name, value string) error {
	if strings.TrimSpace(value) == "" || !utf8.ValidString(value) {
		return fmt.Errorf("%s must be nonempty UTF-8", name)
	}
	return nil
}

// The all-zero value is Git's null-object sentinel, not a selected object.
func fullOID(s string) bool {
	return (len(s) == 40 || len(s) == 64) && lowercaseHex(s) && strings.Trim(s, "0") != ""
}

func lowercaseHex(s string) bool {
	for _, c := range s {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func validateAddress(s, prefix string) error {
	if !strings.HasPrefix(s, prefix) || len(s) != len(prefix)+64 || !lowercaseHex(strings.TrimPrefix(s, prefix)) {
		return fmt.Errorf("invalid %s address", prefix)
	}
	return nil
}
