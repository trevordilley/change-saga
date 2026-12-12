package server

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"sync"
	"time"
)

// A single lock serializes heartbeat JSON and ordinary pass lines, including
// callers using a bytes.Buffer rather than an OS file for output.
type syncProgressOutput struct {
	mu   sync.Mutex
	out  io.Writer
	path string
}

func (p *syncProgressOutput) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.out.Write(b)
}
func (p *syncProgressOutput) emit(value any) {
	b, err := json.Marshal(value)
	if err != nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	_, _ = p.out.Write(append(b, '\n'))
	// Readers always see a complete record; telemetry cannot fail preparation.
	tmp := p.path + ".tmp"
	if os.WriteFile(tmp, b, 0600) == nil {
		_ = os.Rename(tmp, p.path)
	}
}

// stop joins the heartbeat before the owner writes its terminal snapshot.
func startSyncHeartbeat(ctx context.Context, every time.Duration, emit func()) func() {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				emit()
			}
		}
	}()
	return func() { cancel(); <-done }
}
