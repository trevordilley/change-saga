// readbench measures a fresh process opening an already-produced read image.
// It deliberately does not import a graph from authored files in --image mode.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/twentyideas/changesaga/internal/compiledsaga"
	"github.com/twentyideas/changesaga/internal/livingapp"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	root := flag.String("saga", "", "compile/open this authored Saga and report its image path")
	image := flag.String("image", "", "open only this compiled image")
	entity := flag.String("entity", "", "optionally look up one entity")
	flag.Parse()
	ctx := context.Background()
	if *root != "" {
		started := time.Now()
		options := livingapp.OpenOptions{SagaRoot: *root}
		s, err := livingapp.Open(ctx, options)
		if err != nil {
			return err
		}
		s.Close()
		inputs, err := livingapp.CompiledInputs(ctx, options)
		if err != nil {
			return err
		}
		cache, err := compiledsaga.DefaultCache()
		if err != nil {
			return err
		}
		path, size, err := cache.Inspect(inputs)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(map[string]any{"image": path, "bytes": size, "elapsed_ms": float64(time.Since(started).Microseconds()) / 1000})
	}
	if *image == "" {
		return fmt.Errorf("supply --saga or --image")
	}
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	started := time.Now()
	r, err := compiledsaga.Open(*image)
	if err != nil {
		return err
	}
	defer r.Close()
	entities, edges, locations := r.Counts()
	if *entity != "" {
		if _, ok, err := r.Lookup(*entity); err != nil {
			return err
		} else if !ok {
			return fmt.Errorf("entity not found")
		}
	}
	elapsed := time.Since(started)
	runtime.GC()
	runtime.ReadMemStats(&after)
	result := map[string]any{"image_bytes": r.Size(), "entities": entities, "edges": edges, "locations": locations, "open_ms": float64(elapsed.Microseconds()) / 1000, "heap_alloc_delta": int64(after.HeapAlloc) - int64(before.HeapAlloc), "total_alloc_delta": after.TotalAlloc - before.TotalAlloc, "allocations": after.Mallocs - before.Mallocs}
	runtime.KeepAlive(r)
	return json.NewEncoder(os.Stdout).Encode(result)
}
