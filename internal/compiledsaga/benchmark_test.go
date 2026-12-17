package compiledsaga

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func scaleModel(n int) Model {
	m := Model{}
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("node-%08d", i)
		m.Entities = append(m.Entities, Entity{ID: id, Kind: "entity", Data: []byte(`{"title":"A reproducible record"}`)})
		for j := 1; j <= 3; j++ {
			m.Edges = append(m.Edges, Edge{From: id, To: fmt.Sprintf("node-%08d", (i+j)%n), Type: "explains"})
		}
		m.Locations = append(m.Locations, Location{Path: fmt.Sprintf("file-%06d.go", i/100), Commit: "revision", Start: uint32(i%100 + 1), End: uint32(i%100 + 5), Owner: id, Evidence: id})
	}
	return m
}
func BenchmarkImage(b *testing.B) {
	for _, n := range []int{1000, 10000, 100000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			m := scaleModel(n)
			data, err := Encode(m, [32]byte{})
			if err != nil {
				b.Fatal(err)
			}
			path := filepath.Join(b.TempDir(), "saga.bin")
			if err := os.WriteFile(path, data, 0600); err != nil {
				b.Fatal(err)
			}
			b.Run("compile", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if _, err := Encode(m, [32]byte{}); err != nil {
						b.Fatal(err)
					}
				}
				b.ReportMetric(float64(len(data)), "artifact-B")
			})
			b.Run("mapped-open", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					r, err := Open(path)
					if err != nil {
						b.Fatal(err)
					}
					r.Close()
				}
			})
			r, err := Open(path)
			if err != nil {
				b.Fatal(err)
			}
			defer r.Close()
			b.Run("lookup", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if _, ok, err := r.Lookup("node-00000005"); err != nil || !ok {
						b.Fatal(err)
					}
				}
			})
			b.Run("relationships", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if _, err := r.Relationships("node-00000005", false, "explains"); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run("reverse-evidence", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if _, err := r.DocumentationAt("file-000000.go", "revision", 45, 45); err != nil {
						b.Fatal(err)
					}
				}
			})
		})
	}
}
