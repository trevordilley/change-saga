package livingapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/twentyideas/changesaga/internal/applayout"
	"github.com/twentyideas/changesaga/internal/compiledsaga"
	"github.com/twentyideas/changesaga/internal/requirements"
	"github.com/twentyideas/changesaga/internal/saga"
)

// Fixtures use valid authored records, not an in-memory graph. Setup is excluded.
func benchmarkSaga(b *testing.B, count int) string {
	b.Helper()
	root := filepath.Join(b.TempDir(), "large.saga")
	write := func(path string, v any) {
		b.Helper()
		data, err := json.Marshal(v)
		if err != nil {
			b.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0644); err != nil {
			b.Fatal(err)
		}
	}
	write(filepath.Join(root, "saga.json"), map[string]any{"version": 5, "id": "scale", "title": "Scale", "source": map[string]string{"repository": "https://example.com/repo.git"}})
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := applayout.WriteFeature(root, applayout.FeatureManifest{ID: "main", Title: "Main", CreatedAt: at}); err != nil {
		b.Fatal(err)
	}
	for i := 0; i < count; i++ {
		id := fmt.Sprintf("story-%06d", i)
		dir := filepath.Join(applayout.FeatureDir(root, "main"), "___requirements", "stories", id+".story")
		write(filepath.Join(dir, "story.json"), requirements.StoryIdentity{Schema: requirements.StorySchemaURL, Version: 3, ID: id, CreatedAt: at})
		write(filepath.Join(dir, "revisions", "r1.json"), requirements.Revision{Schema: requirements.RevisionSchemaURL, Version: 3, ID: "r1", Story: "urn:change-saga:scale:story:" + id, Parents: []string{}, Title: id, Statement: "Deliver " + id, Citations: []string{}, AcceptanceCriteria: []requirements.Criterion{{ID: "works", Statement: "Works"}}, CreatedAt: at})
		write(filepath.Join(dir, "events", "e1.json"), requirements.LifecycleEvent{Schema: requirements.LifecycleEventSchemaURL, Version: 3, ID: "e1", Story: "urn:change-saga:scale:story:" + id, Parents: []string{}, State: requirements.StateProposed, CreatedAt: at})
	}
	return root
}

func BenchmarkAuthoredOpen(b *testing.B) {
	for _, count := range []int{0, 100, 1000} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			root := filepath.Join("..", "..", "change.saga")
			if count != 0 {
				root = benchmarkSaga(b, count)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if _, err := openAuthored(context.Background(), OpenOptions{SagaRoot: root}); err != nil {
					b.Fatalf("%v: %v", err, errors.Unwrap(err))
				}
			}
		})
	}
}

func BenchmarkCompiledOpen(b *testing.B) {
	for _, count := range []int{0, 100, 1000} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			root := filepath.Join("..", "..", "change.saga")
			if count != 0 {
				root = benchmarkSaga(b, count)
			}
			options := OpenOptions{SagaRoot: root}
			s, err := Open(context.Background(), options)
			if err != nil {
				b.Fatal(err)
			}
			s.Close()
			inputs, err := CompiledInputs(context.Background(), options)
			if err != nil {
				b.Fatal(err)
			}
			cache, err := compiledsaga.DefaultCache()
			if err != nil {
				b.Fatal(err)
			}
			_, size, err := cache.Inspect(inputs)
			if err != nil {
				b.Fatal(err)
			}
			before := saga.FullLoadCount()
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				s, err := Open(context.Background(), options)
				if err != nil {
					b.Fatal(err)
				}
				if err := s.Close(); err != nil {
					b.Fatal(err)
				}
			}
			b.StopTimer()
			if saga.FullLoadCount() != before {
				b.Fatal("warm open loaded the authored Saga")
			}
			b.ReportMetric(float64(size), "artifact-B")
		})
	}
}
func BenchmarkInitialCompilation(b *testing.B) {
	for _, count := range []int{0, 100, 1000} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			root := filepath.Join("..", "..", "change.saga")
			if count != 0 {
				root = benchmarkSaga(b, count)
			}
			options := OpenOptions{SagaRoot: root}
			inputs, err := CompiledInputs(context.Background(), options)
			if err != nil {
				b.Fatal(err)
			}
			cache, err := compiledsaga.DefaultCache()
			if err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				b.StopTimer()
				if err := cache.Discard(inputs); err != nil {
					b.Fatal(err)
				}
				b.StartTimer()
				s, err := Open(context.Background(), options)
				if err != nil {
					b.Fatal(err)
				}
				s.Close()
			}
		})
	}
}
func BenchmarkCompiledRequirementPage(b *testing.B) {
	for _, count := range []int{100, 1000} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			root := benchmarkSaga(b, count)
			s, err := Open(context.Background(), OpenOptions{SagaRoot: root})
			if err != nil {
				b.Fatal(err)
			}
			defer s.Close()
			q := Query{Operation: "requirements", Limit: 1}
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if _, err := s.Query(context.Background(), q); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
