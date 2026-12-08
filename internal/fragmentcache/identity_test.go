package fragmentcache

import (
	"encoding/json"
	"strings"
	"testing"
)

func identityContext() SnapshotContext {
	return SnapshotContext{
		Version:    IdentityVersion,
		Repository: Namespace{Kind: PortableNamespace, ID: "example/project"},
		SagaID:     "example", SagaPath: "docs/change.saga",
		Snapshot:   SnapshotIdentity{Kind: CommittedSnapshot, Commit: strings.Repeat("a", 40)},
		Comparison: Comparison{Kind: NoComparison},
		Renderer:   Renderer{ID: "native-renderer", FormatVersion: 1},
	}
}

func identityInputs() CapturedInputs {
	return CapturedInputs{
		Version:  IdentityVersion,
		Surface:  Surface{Target: "urn:change-saga:example:fragment:intro", Representation: "narrative-html", Version: 1},
		Renderer: identityContext().Renderer,
		Values: []InputValue{
			{Name: "body", Value: []byte("# Explanation")},
			{Name: "landmark:one", Value: []byte(`{"label":"One","selector":{"type":"heading","heading":"Explanation"}}`)},
			{Name: "entrypoint", Value: []byte("intro.md")},
		},
	}
}

func contextKey(t *testing.T, c SnapshotContext) ContextKey {
	t.Helper()
	key, err := c.Key()
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func inputKey(t *testing.T, i CapturedInputs) InputKey {
	t.Helper()
	key, err := i.Fingerprint()
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestIdentityPortableAcrossCheckouts(t *testing.T) {
	// The selected immutable tree may be temporary; the owner remains the
	// original Saga root. Neither owner is an argument to a portable key.
	owners := []CacheOwner{{SagaRoot: "/checkout/alice/docs/change.saga"}, {SagaRoot: "/checkout/bob/docs/change.saga"}}
	var contexts []ContextKey
	var inputs []InputKey
	for _, owner := range owners {
		if err := owner.Validate(); err != nil {
			t.Fatal(err)
		}
		contexts = append(contexts, contextKey(t, identityContext()))
		inputs = append(inputs, inputKey(t, identityInputs()))
		encoded, err := json.Marshal(owner)
		if err != nil || string(encoded) != "{}" {
			t.Fatalf("owner leaked: %s, %v", encoded, err)
		}
	}
	if contexts[0] != contexts[1] || inputs[0] != inputs[1] {
		t.Fatal("checkout placement changed portable identity")
	}
	first, second := identityContext(), identityContext()
	second.Snapshot.Commit = strings.Repeat("b", 40)
	if contextKey(t, first) == contextKey(t, second) {
		t.Fatal("selected commit did not change context")
	}
	// Snapshot addressing does not inject either commit into captured input.
	if inputKey(t, identityInputs()) != inputs[0] {
		t.Fatal("unchanged inputs did not reuse key")
	}
	local := first
	local.Repository.Kind = LocalNamespace
	if contextKey(t, local) == contexts[0] {
		t.Fatal("local namespace became portable")
	}
	local.Snapshot = SnapshotIdentity{Kind: LocalObservation, Observation: "capture-1"}
	if contextKey(t, local) == contextKey(t, first) {
		t.Fatal("local observation became committed")
	}
	if err := (CacheOwner{SagaRoot: "relative/change.saga"}).Validate(); err == nil {
		t.Fatal("relative owner accepted")
	}
}

func TestIdentityCanonicalFieldsAndDomains(t *testing.T) {
	c := identityContext()
	encoded, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"version":1,"repository":{"kind":"portable","id":"example/project"},"saga_id":"example","saga_path":"docs/change.saga","snapshot":{"kind":"committed","commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"comparison":{"kind":"none"},"renderer":{"id":"native-renderer","format_version":1}}`
	if string(encoded) != want {
		t.Fatalf("context encoding changed:\n%s", encoded)
	}
	// Pin the independently computed SHA-256 of the tagged canonical preimage.
	if got := contextKey(t, c); got != "context:v1:sha256:f5d49312fcee17d6b9f42d2a9a397ea7714fbc612f0ff85e51e76261596c137a" {
		t.Fatalf("context encoding digest changed: %s", got)
	}
	i := identityInputs()
	if got := inputKey(t, i); got != "input:v1:sha256:0b937ce544b1415026ee4da67d414db0af851faf815802b58634a37c8dd8f1b2" {
		t.Fatalf("input encoding digest changed: %s", got)
	}
	if err := contextKey(t, c).Validate(); err != nil {
		t.Fatal(err)
	}
	if err := inputKey(t, i).Validate(); err != nil {
		t.Fatal(err)
	}
	if err := ContextKey(inputKey(t, i)).Validate(); err == nil {
		t.Fatal("input key accepted in context domain")
	}
	if err := InputKey(contextKey(t, c)).Validate(); err == nil {
		t.Fatal("context key accepted in input domain")
	}
	if err := OutputDigest(inputKey(t, i)).Validate(); err == nil {
		t.Fatal("input key accepted as output digest")
	}
	// Field framing must distinguish values containing a delimiter from fields.
	i.Values = []InputValue{{Name: "a", Value: []byte("b\x00c")}}
	j := i
	j.Values = []InputValue{{Name: "a\x00b", Value: []byte("c")}}
	if inputKey(t, i) == inputKey(t, j) {
		t.Fatal("ambiguous field boundaries")
	}
	i.Values = []InputValue{{Name: "empty"}}
	j.Values = []InputValue{{Name: "empty", Value: []byte{}}}
	if inputKey(t, i) != inputKey(t, j) {
		t.Fatal("nil and empty bytes should represent identical bytes")
	}
	if i.Values[0].Value != nil {
		t.Fatal("fingerprinting mutated captured values")
	}
}

func TestFingerprintRepresentationDependencies(t *testing.T) {
	baseline := inputKey(t, identityInputs())
	changes := map[string]func(*CapturedInputs){
		"body":                   func(i *CapturedInputs) { i.Values[0].Value = []byte("# Changed") },
		"landmark":               func(i *CapturedInputs) { i.Values[1].Value = []byte(`{"label":"Two"}`) },
		"entrypoint":             func(i *CapturedInputs) { i.Values[2].Value = []byte("other.md") },
		"target":                 func(i *CapturedInputs) { i.Surface.Target += "-other" },
		"representation":         func(i *CapturedInputs) { i.Surface.Representation = "plain-text" },
		"representation version": func(i *CapturedInputs) { i.Surface.Version++ },
		"renderer":               func(i *CapturedInputs) { i.Renderer.ID += "-new" },
		"format":                 func(i *CapturedInputs) { i.Renderer.FormatVersion++ },
		"order":                  func(i *CapturedInputs) { i.Values[0], i.Values[1] = i.Values[1], i.Values[0] },
		"name":                   func(i *CapturedInputs) { i.Values[0].Name += "-new" },
		"added value": func(i *CapturedInputs) {
			i.Values = append(i.Values, InputValue{Name: "HasCode", Value: []byte("true")})
		},
		"removed value": func(i *CapturedInputs) { i.Values = i.Values[:2] },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			i := identityInputs()
			change(&i)
			if got := inputKey(t, i); got == baseline {
				t.Fatal("changed render dependency retained key")
			}
		})
	}
	invalid := []CapturedInputs{identityInputs(), identityInputs(), identityInputs(), identityInputs(), identityInputs()}
	invalid[0].Version = 0
	invalid[1].Surface.Representation = ""
	invalid[2].Surface.Version = 0
	invalid[3].Renderer.ID = ""
	invalid[4].Values[0].Name = string([]byte{0xff})
	for n, i := range invalid {
		if _, err := i.Fingerprint(); err == nil {
			t.Errorf("invalid captured input %d accepted", n)
		}
	}
}

func TestIdentityContextDependencies(t *testing.T) {
	baseline := contextKey(t, identityContext())
	changes := map[string]func(*SnapshotContext){
		"repository": func(c *SnapshotContext) { c.Repository.ID += "-other" },
		"Saga ID":    func(c *SnapshotContext) { c.SagaID += "-other" },
		"Saga path":  func(c *SnapshotContext) { c.SagaPath = "other.saga" },
		"renderer":   func(c *SnapshotContext) { c.Renderer.ID += "-other" },
		"format":     func(c *SnapshotContext) { c.Renderer.FormatVersion++ },
		"source":     func(c *SnapshotContext) { c.Source = &SourceContext{Repository: c.Repository, Snapshot: c.Snapshot} },
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			c := identityContext()
			change(&c)
			if contextKey(t, c) == baseline {
				t.Fatal("context dependency retained key")
			}
		})
	}
	c := identityContext()
	c.Source = &SourceContext{Repository: c.Repository, Snapshot: c.Snapshot}
	withoutComparison := contextKey(t, c)
	c.Comparison = Comparison{Kind: CommittedComparison, Base: strings.Repeat("b", 40), Head: c.Snapshot.Commit}
	if contextKey(t, c) == withoutComparison {
		t.Fatal("comparison did not change context")
	}
	firstComparison := contextKey(t, c)
	c.Comparison.Base = strings.Repeat("c", 40)
	if contextKey(t, c) == firstComparison {
		t.Fatal("comparison base did not change context")
	}
	firstSource := contextKey(t, c)
	c.Source.Snapshot.Commit = strings.Repeat("d", 40)
	if contextKey(t, c) == firstSource {
		t.Fatal("source commit did not change context")
	}
	// Git's SHA-256 object format is accepted only as a full object ID.
	c = identityContext()
	c.Snapshot.Commit = strings.Repeat("e", 64)
	contextKey(t, c)
	c.SagaPath = "."
	contextKey(t, c)
}

func TestIdentityInvalidContexts(t *testing.T) {
	cases := map[string]func(*SnapshotContext){
		"version":            func(c *SnapshotContext) { c.Version++ },
		"untagged namespace": func(c *SnapshotContext) { c.Repository.Kind = "" },
		"unknown namespace":  func(c *SnapshotContext) { c.Repository.Kind = "remote" },
		"missing namespace":  func(c *SnapshotContext) { c.Repository.ID = "" },
		"Saga ID":            func(c *SnapshotContext) { c.SagaID = "" },
		"UTF8":               func(c *SnapshotContext) { c.SagaID = string([]byte{0xff}) },
		"missing path":       func(c *SnapshotContext) { c.SagaPath = "" },
		"absolute path":      func(c *SnapshotContext) { c.SagaPath = "/checkout/change.saga" },
		"Windows path":       func(c *SnapshotContext) { c.SagaPath = "C:/checkout/change.saga" },
		"backslash path":     func(c *SnapshotContext) { c.SagaPath = `docs\change.saga` },
		"parent path":        func(c *SnapshotContext) { c.SagaPath = "../change.saga" },
		"unclean path":       func(c *SnapshotContext) { c.SagaPath = "docs/../change.saga" },
		"untagged snapshot":  func(c *SnapshotContext) { c.Snapshot.Kind = "" },
		"unknown snapshot":   func(c *SnapshotContext) { c.Snapshot.Kind = "clean" },
		"HEAD":               func(c *SnapshotContext) { c.Snapshot.Commit = "HEAD" },
		"WORKTREE":           func(c *SnapshotContext) { c.Snapshot.Commit = "WORKTREE" },
		"short OID":          func(c *SnapshotContext) { c.Snapshot.Commit = "aaaaaaa" },
		"nonhex OID":         func(c *SnapshotContext) { c.Snapshot.Commit = strings.Repeat("z", 40) },
		"null OID":           func(c *SnapshotContext) { c.Snapshot.Commit = strings.Repeat("0", 40) },
		"source short OID": func(c *SnapshotContext) {
			c.Source = &SourceContext{Repository: c.Repository, Snapshot: SnapshotIdentity{Kind: CommittedSnapshot, Commit: "aaaaaaa"}}
		},
		"comparison short OID": func(c *SnapshotContext) {
			c.Source = &SourceContext{Repository: c.Repository, Snapshot: c.Snapshot}
			c.Comparison = Comparison{Kind: CommittedComparison, Base: "aaaaaaa", Head: c.Snapshot.Commit}
		},
		"comparison mixed formats": func(c *SnapshotContext) {
			c.Source = &SourceContext{Repository: c.Repository, Snapshot: c.Snapshot}
			c.Comparison = Comparison{Kind: CommittedComparison, Base: strings.Repeat("a", 64), Head: c.Snapshot.Commit}
		},
		"uppercase OID":       func(c *SnapshotContext) { c.Snapshot.Commit = strings.Repeat("A", 40) },
		"ambiguous committed": func(c *SnapshotContext) { c.Snapshot.Observation = "stats" },
		"ambiguous local":     func(c *SnapshotContext) { c.Snapshot.Kind = LocalObservation; c.Snapshot.Observation = "stats" },
		"missing observation": func(c *SnapshotContext) { c.Snapshot = SnapshotIdentity{Kind: LocalObservation} },
		"untagged comparison": func(c *SnapshotContext) { c.Comparison.Kind = "" },
		"ambiguous none":      func(c *SnapshotContext) { c.Comparison.Base = strings.Repeat("a", 40) },
		"comparison without source": func(c *SnapshotContext) {
			c.Comparison = Comparison{Kind: CommittedComparison, Base: c.Snapshot.Commit, Head: c.Snapshot.Commit}
		},
		"invalid source": func(c *SnapshotContext) { c.Source = &SourceContext{} },
		"local source in committed context": func(c *SnapshotContext) {
			c.Source = &SourceContext{Repository: c.Repository, Snapshot: SnapshotIdentity{Kind: LocalObservation, Observation: "read-1"}}
		},
		"renderer": func(c *SnapshotContext) { c.Renderer.ID = "" },
		"format":   func(c *SnapshotContext) { c.Renderer.FormatVersion = 0 },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			c := identityContext()
			change(&c)
			if _, err := c.Key(); err == nil {
				t.Fatal("invalid context accepted")
			}
		})
	}
}

func TestIdentityOutputAndRecordContract(t *testing.T) {
	// Standard SHA-256 test vector: output hashing must not prepend a domain.
	digest := DigestOutput([]byte("abc"))
	if digest != "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatal(digest)
	}
	if digest != DigestOutput([]byte("abc")) || digest == DigestOutput([]byte("abc\n")) {
		t.Fatal("output must name exact bytes")
	}
	if err := digest.Validate(); err != nil {
		t.Fatal(err)
	}
	i := identityInputs()
	d := Descriptor{Version: IdentityVersion, Input: inputKey(t, i), Surface: i.Surface, Renderer: i.Renderer,
		ContentType: "text/html; charset=utf-8", Output: digest, Dependencies: []OutputDigest{}}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"dependencies":[]`) {
		t.Fatal("missing explicit dependency list")
	}
	var decoded Descriptor
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if err := decoded.Validate(); err != nil {
		t.Fatal(err)
	}
	e := Entry{Version: IdentityVersion, Context: contextKey(t, identityContext()), Surface: i.Surface, Input: d.Input}
	if err := e.Validate(); err != nil {
		t.Fatal(err)
	}
	// A second context may independently select the same descriptor/object.
	second := identityContext()
	second.Snapshot.Commit = strings.Repeat("b", 40)
	e.Context = contextKey(t, second)
	if err := e.Validate(); err != nil {
		t.Fatal(err)
	}
	if e.Input != d.Input {
		t.Fatal("context association changed descriptor")
	}
	otherInputs := identityInputs()
	otherInputs.Values[0].Value = []byte("different inputs can produce identical output")
	otherDescriptor := d
	otherDescriptor.Input = inputKey(t, otherInputs)
	if err := otherDescriptor.Validate(); err != nil {
		t.Fatal(err)
	}
	if otherDescriptor.Input == d.Input || otherDescriptor.Output != d.Output {
		t.Fatal("input/output identities became coupled")
	}
	d.Dependencies = nil
	if err := d.Validate(); err == nil {
		t.Fatal("implicit dependencies accepted")
	}
	d.Dependencies = []OutputDigest{"bad"}
	if err := d.Validate(); err == nil {
		t.Fatal("invalid dependency digest accepted")
	}
	d.Dependencies = []OutputDigest{digest}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	d.Output = OutputDigest(e.Context)
	if err := d.Validate(); err == nil {
		t.Fatal("wrong output domain accepted")
	}
	e.Input = "bad"
	if err := e.Validate(); err == nil {
		t.Fatal("invalid descriptor selection accepted")
	}
}

func TestContextSourceComparisonEnvironmentIdentity(t *testing.T) {
	first := identityContext()
	first.Source = &SourceContext{Repository: first.Repository, Snapshot: first.Snapshot, ComparisonIdentity: "effective-environment-one"}
	second := first
	source := *first.Source
	second.Source = &source
	second.Source.ComparisonIdentity = "effective-environment-two"
	if contextKey(t, first) == contextKey(t, second) {
		t.Fatal("source comparison environment omitted from context identity")
	}
}
