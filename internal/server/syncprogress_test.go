package server

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestSyncProgressHeartbeatJoinsBeforeTerminalSnapshot(t *testing.T) {
	var output bytes.Buffer
	path := filepath.Join(t.TempDir(), "progress.json")
	p := &syncProgressOutput{out: &output, path: path}
	seen := make(chan struct{}, 1)
	stop := startSyncHeartbeat(context.Background(), time.Millisecond, func() {
		p.emit(map[string]string{"state": "running"})
		select {
		case seen <- struct{}{}:
		default:
		}
	})
	select {
	case <-seen:
	case <-time.After(time.Second):
		t.Fatal("no heartbeat during active preparation")
	}
	stop()
	p.emit(map[string]string{"state": "complete"})
	b, err := os.ReadFile(path)
	if err != nil || string(b) != `{"state":"complete"}` {
		t.Fatalf("terminal event overwritten: %s %v", b, err)
	}
	for _, line := range bytes.Split(bytes.TrimSpace(output.Bytes()), []byte("\n")) {
		if !json.Valid(line) {
			t.Fatalf("torn progress line: %q", line)
		}
	}
}

func TestSyncProgressSerializesPassOutputAndHeartbeats(t *testing.T) {
	var output bytes.Buffer
	p := &syncProgressOutput{out: &output, path: filepath.Join(t.TempDir(), "progress.json")}
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			for range 30 {
				p.emit(map[string]string{"state": "running"})
				_, _ = p.Write([]byte("pass=1\n"))
			}
		})
	}
	wg.Wait()
	lines := bytes.Split(bytes.TrimSpace(output.Bytes()), []byte("\n"))
	if len(lines) != 120 {
		t.Fatal(len(lines))
	}
	for _, line := range lines {
		if string(line) != "pass=1" && !json.Valid(line) {
			t.Fatalf("interleaved output: %q", line)
		}
	}
}
