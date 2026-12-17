package livingapp

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/twentyideas/changesaga/internal/compiledsaga"
	"github.com/twentyideas/changesaga/internal/saga"
	"github.com/twentyideas/changesaga/internal/snapshotcache"
)

func TestCompiledDifferentialAndWarmOpen(t *testing.T) {
	t.Setenv(snapshotcache.DirEnv, t.TempDir())
	root := livingFixture(t)
	addAcceptedStory(t, root, "checkout", "fast")
	addAcceptedStory(t, root, "refund", "clear")
	createDeliveryDesign(t, root, "checkout", "fast")
	addVerifiedVerification(t, root, "checkout", "fast")
	authored, err := openAuthored(context.Background(), OpenOptions{SagaRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	queries := []Query{{Operation: "requirements", Limit: 1}, {Operation: "requirements", Filters: Filters{Feature: "main", State: "accepted"}}, {Operation: "requirements", Filters: Filters{Requirement: "checkout"}}, {Operation: "personas"}, {Operation: "personas", Filters: Filters{Persona: "shopper"}}, {Operation: "relations"}, {Operation: "relations", Filters: Filters{Kind: "explains", State: "current"}}, {Operation: "citations"}, {Operation: "citations", Filters: Filters{Requirement: "checkout"}}, {Operation: "readiness"}, {Operation: "traceability"}, {Operation: "context", Filters: Filters{Feature: "main"}}, {Operation: "quality"}, {Operation: "persona-references", Filters: Filters{Persona: "shopper"}}}
	for round := range 2 {
		before := saga.FullLoadCount()
		opened, err := Open(context.Background(), OpenOptions{SagaRoot: root, Snapshot: authored.Snapshot()})
		if err != nil {
			t.Fatalf("compiled open: %+v", err)
		}
		if round > 0 && saga.FullLoadCount() != before {
			t.Fatal("warm open reconstructed authored graph")
		}
		mapped := opened.(*compiledSession)
		if mapped.legacy != nil {
			t.Fatal("eager compatibility projection")
		}
		for _, q := range queries {
			want, werr := authored.Query(context.Background(), q)
			got, gerr := opened.Query(context.Background(), q)
			if werr != nil || gerr != nil {
				t.Fatalf("%s errors %v / %v", q.Operation, werr, gerr)
			}
			a, aerr := compiledsaga.MarshalRecord(want)
			b, berr := compiledsaga.MarshalRecord(got)
			if aerr != nil || berr != nil || !bytes.Equal(a, b) {
				t.Fatalf("%s differs:\nauthored %s\ncompiled %s\nerrors %v / %v", q.Operation, a, b, aerr, berr)
			}
		}
		if err := opened.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
func TestCompiledReaderSnapshotSurvivesEditAndClose(t *testing.T) {
	t.Setenv(snapshotcache.DirEnv, t.TempDir())
	root := livingFixture(t)
	addAcceptedStory(t, root, "one", "works")
	old, err := Open(context.Background(), OpenOptions{SagaRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	addAcceptedStory(t, root, "two", "works")
	fresh, err := Open(context.Background(), OpenOptions{SagaRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	if old.Snapshot() == fresh.Snapshot() {
		t.Fatal("dirty Saga reused identity")
	}
	q := Query{Operation: "requirements"}
	a, err := old.Query(context.Background(), q)
	if err != nil || a.Page.Total != 1 {
		t.Fatalf("old snapshot: %+v %v", a, err)
	}
	b, err := fresh.Query(context.Background(), q)
	if err != nil || b.Page.Total != 2 {
		t.Fatalf("new snapshot: %+v %v", b, err)
	}
	old.Close()
	if _, err := old.Query(context.Background(), q); !errors.Is(err, compiledsaga.ErrClosed) {
		t.Fatal(err)
	}
	if len(a.Data.(RequirementPage).Requirements) != 1 {
		t.Fatal("returned result lost after close")
	}
}
func TestCompiledRepositorySaga(t *testing.T) {
	if testing.Short() {
		t.Skip("repository semantic differential")
	}
	t.Setenv(snapshotcache.DirEnv, t.TempDir())
	root := filepath.Join("..", "..", "change.saga")
	s, err := Open(context.Background(), OpenOptions{SagaRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Query(context.Background(), Query{Operation: "requirements", Limit: 1}); err != nil {
		t.Fatal(err)
	}
	if s.(*compiledSession).legacy != nil {
		t.Fatal("bounded query materialized graph")
	}
}

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "change-saga-living-cache-")
	if err != nil {
		panic(err)
	}
	os.Setenv(snapshotcache.DirEnv, dir)
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func TestSemanticCompilationDeterministic(t *testing.T) {
	root := livingFixture(t)
	addAcceptedStory(t, root, "one", "works")
	createDeliveryDesign(t, root, "one", "works")
	compile := func() []byte {
		t.Helper()
		opened, err := openAuthored(context.Background(), OpenOptions{SagaRoot: root})
		if err != nil {
			t.Fatal(err)
		}
		model, err := compileSession(opened.(*session))
		if err != nil {
			t.Fatal(err)
		}
		data, err := compiledsaga.Encode(model, [32]byte{})
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if !bytes.Equal(compile(), compile()) {
		t.Fatal("semantic compilation is not deterministic")
	}
}
