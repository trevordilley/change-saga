package artifactcache

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var inspection = template.Must(template.New("inspection").Parse(`<!doctype html><html><head><meta charset="utf-8"><title>Saga artifact</title><style>body{font:16px system-ui;max-width:1000px;margin:40px auto;padding:0 20px}pre{white-space:pre-wrap;overflow-wrap:anywhere}a{color:#145cc5}</style></head><body><h1>Saga artifact</h1><p>{{.Count}} publication records. A partial artifact contains only completed outputs and explicit pending selections.</p>{{if .Preview}}<p><a href="{{.Preview}}">Open prepared Saga</a></p>{{end}}<h2>Sync report</h2><pre>{{.Report}}</pre></body></html>`))

func (s *Store) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" && r.Method != "HEAD" {
			http.Error(w, "read only", 405)
			return
		}
		if r.URL.Path == "/" {
			var report struct {
				Progress struct {
					Base string `json:"hosted_base_path"`
				} `json:"progress"`
			}
			_ = json.Unmarshal(s.Report(), &report)
			preview := report.Progress.Base
			if !strings.HasPrefix(preview, "/hosted/") {
				preview = ""
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
			_ = inspection.Execute(w, struct {
				Count           int
				Preview, Report string
			}{len(s.Records()), preview, string(s.Report())})
			return
		}
		key := strings.TrimPrefix(r.URL.Path, "/")
		if strings.HasSuffix(key, "/") {
			key += "index.html"
		}
		if !validKey(key) {
			http.NotFound(w, r)
			return
		}
		b, record, e := s.Read(key)
		if os.IsNotExist(e) {
			b, record, e = s.Read(key + "/index.html")
		}
		if os.IsNotExist(e) {
			http.NotFound(w, r)
			return
		}
		if e != nil {
			http.Error(w, "artifact failed verification", 500)
			return
		}
		w.Header().Set("Content-Type", record.Media)
		// Native sandboxed frames have opaque origins. Fonts, modules and owned
		// data fetches need CORS; the inspection overview itself stays same-origin.
		w.Header().Set("Vary", "Origin")
		if r.Header.Get("Origin") == "null" {
			w.Header().Set("Access-Control-Allow-Origin", "null")
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("ETag", `"`+record.SHA256+`"`)
		w.Header().Set("Content-Length", strconv.Itoa(len(b)))
		if r.Method == "GET" {
			_, _ = w.Write(b)
		}
	})
}

func OpenManifest(dir string) (*Store, error) {
	if _, e := os.Stat(filepath.Join(dir, "manifest.json")); e != nil {
		return nil, fmt.Errorf("artifact manifest: %w", e)
	}
	return Open(dir)
}
func Listen(ctx context.Context, dir, addr string, out io.Writer) error {
	host, _, e := net.SplitHostPort(addr)
	if e != nil {
		return e
	}
	ip := net.ParseIP(host)
	if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return fmt.Errorf("artifact inspection requires a loopback address")
	}
	s, e := OpenManifest(dir)
	if e != nil {
		return e
	}
	listener, e := net.Listen("tcp", addr)
	if e != nil {
		return e
	}
	defer listener.Close()
	server := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	fmt.Fprintf(out, "Artifact inspection: http://%s/\n", listener.Addr())
	select {
	case <-ctx.Done():
		stop, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(stop)
	case e := <-done:
		if e == http.ErrServerClosed {
			return nil
		}
		return e
	}
}
