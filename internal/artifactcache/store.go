// Package artifactcache stores the progressive publisher's existing wire records
// as a portable, inspectable artifact. It is a publication destination, not a renderer.
package artifactcache

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/twentyideas/changesaga/internal/fragmentcache"
)

//go:embed inspect_saga.py
var inspectionScript []byte

const Version = 1
const maxRecords = 200000
const maxManifestBytes = 256 << 20

type Record struct {
	Sequence int    `json:"sequence"`
	Key      string `json:"key"`
	Media    string `json:"media_type"`
	SHA256   string `json:"sha256"`
	Size     int64  `json:"size"`
}
type Manifest struct {
	Version   int                                          `json:"version"`
	Report    json.RawMessage                              `json:"report"`
	Frontiers map[fragmentcache.ContextKey]json.RawMessage `json:"frontiers,omitempty"`
	Records   []Record                                     `json:"records"`
}
type Store struct {
	root     string
	mu       sync.Mutex
	records  map[string]Record
	manifest Manifest
}

func hash(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func validKey(k string) bool {
	if k == "" || strings.HasPrefix(k, "/") || strings.ContainsAny(k, "\\\x00\r\n") {
		return false
	}
	for _, p := range strings.Split(k, "/") {
		if p == "" || p == "." || p == ".." {
			return false
		}
	}
	return true
}
func validRecord(r Record) bool {
	d, e := hex.DecodeString(r.SHA256)
	return validKey(r.Key) && r.Sequence > 0 && r.Media != "" && !strings.ContainsAny(r.Media, "\r\n") && e == nil && len(d) == 32 && len(r.SHA256) == 64 && strings.ToLower(r.SHA256) == r.SHA256 && r.Size >= 0 && r.Size <= fragmentcache.MaxSharedObjectBytes
}
func Open(dir string) (*Store, error) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	for _, p := range []string{root, filepath.Join(root, "blobs"), filepath.Join(root, "records")} {
		if err = os.MkdirAll(p, 0700); err != nil {
			return nil, err
		}
		if i, e := os.Lstat(p); e != nil || !i.IsDir() || i.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("artifact directory must be a real directory")
		}
	}
	s := &Store{root: root, records: map[string]Record{}, manifest: Manifest{Version: Version, Frontiers: map[fragmentcache.ContextKey]json.RawMessage{}}}
	manifestPath := filepath.Join(root, "manifest.json")
	if info, e := os.Stat(manifestPath); e == nil {
		if info.Size() > maxManifestBytes {
			return nil, fmt.Errorf("artifact manifest exceeds %d-byte bound", maxManifestBytes)
		}
		b, e := os.ReadFile(manifestPath)
		if e != nil {
			return nil, e
		}
		if len(b) > maxManifestBytes || json.Unmarshal(b, &s.manifest) != nil || s.manifest.Version != Version {
			return nil, fmt.Errorf("unsupported artifact manifest")
		}
		if s.manifest.Frontiers == nil {
			s.manifest.Frontiers = map[fragmentcache.ContextKey]json.RawMessage{}
		}
	} else if !os.IsNotExist(e) {
		return nil, e
	}
	// Individual records survive interruption before the final manifest. Filenames
	// are key hashes and blobs are byte hashes, so archive paths work on Windows.
	files, err := os.ReadDir(filepath.Join(root, "records"))
	if err != nil {
		return nil, err
	}
	if len(files) > maxRecords {
		return nil, fmt.Errorf("artifact record bound exceeded")
	}
	seq := map[int]bool{}
	for _, f := range files {
		if !f.Type().IsRegular() {
			return nil, fmt.Errorf("artifact record must be regular")
		}
		b, e := os.ReadFile(filepath.Join(root, "records", f.Name()))
		var r Record
		if e != nil || len(b) > 64<<10 || json.Unmarshal(b, &r) != nil || !validRecord(r) || f.Name() != hash([]byte(r.Key))+".json" || seq[r.Sequence] {
			return nil, fmt.Errorf("invalid artifact record")
		}
		seq[r.Sequence] = true
		s.records[r.Key] = r
	}
	for sequence := 1; sequence <= len(s.records); sequence++ {
		if !seq[sequence] {
			return nil, fmt.Errorf("artifact sequence gap")
		}
	}
	for _, r := range s.manifest.Records {
		if prior, ok := s.records[r.Key]; !ok || prior != r {
			return nil, fmt.Errorf("manifest record differs from journal")
		}
	}
	return s, nil
}
func (s *Store) Root() string { return s.root }
func (s *Store) Records() []Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := make([]Record, 0, len(s.records))
	for _, v := range s.records {
		r = append(r, v)
	}
	sort.Slice(r, func(i, j int) bool { return r[i].Sequence < r[j].Sequence })
	return r
}
func (s *Store) Read(key string) ([]byte, Record, error) {
	s.mu.Lock()
	r, ok := s.records[key]
	s.mu.Unlock()
	if !ok {
		return nil, r, os.ErrNotExist
	}
	root, e := os.OpenRoot(filepath.Join(s.root, "blobs"))
	if e != nil {
		return nil, r, e
	}
	defer root.Close()
	i, e := root.Lstat(r.SHA256)
	if e != nil || !i.Mode().IsRegular() || i.Size() != r.Size {
		return nil, r, fmt.Errorf("artifact blob is absent or invalid")
	}
	f, e := root.Open(r.SHA256)
	if e != nil {
		return nil, r, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, r.Size+1))
	if e != nil || int64(len(b)) != r.Size || hash(b) != r.SHA256 {
		return nil, r, fmt.Errorf("artifact blob digest mismatch")
	}
	return b, r, nil
}
func atomicWrite(path string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".writing-")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e == nil {
		e = os.Rename(name, path)
	}
	return e
}
func (s *Store) put(key, media string, b []byte) error {
	if !validKey(key) || int64(len(b)) > fragmentcache.MaxSharedObjectBytes {
		return fmt.Errorf("invalid artifact key or size")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sum := hash(b)
	if r, ok := s.records[key]; ok {
		if r.SHA256 != sum || r.Size != int64(len(b)) || r.Media != media {
			return fragmentcache.ErrSharedPublishConflict
		}
		return nil
	}
	if len(s.records) >= maxRecords {
		return fmt.Errorf("artifact record bound exceeded")
	}
	r := Record{Sequence: len(s.records) + 1, Key: key, Media: media, SHA256: sum, Size: int64(len(b))}
	if !validRecord(r) {
		return fmt.Errorf("invalid artifact record")
	}
	if e := atomicWrite(filepath.Join(s.root, "blobs", sum), b); e != nil {
		return e
	}
	encoded, _ := json.Marshal(r)
	if e := atomicWrite(filepath.Join(s.root, "records", hash([]byte(key))+".json"), encoded); e != nil {
		return e
	}
	s.records[key] = r
	return nil
}
func (s *Store) Save(report any, frontiers map[fragmentcache.ContextKey]json.RawMessage) error {
	b, e := json.Marshal(report)
	if e != nil {
		return e
	}
	records := s.Records()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.manifest.Report = b
	s.manifest.Records = records
	for k, v := range frontiers {
		if k.Validate() != nil || !json.Valid(v) || len(v) > fragmentcache.MaxPreparationCheckpointBytes {
			return fmt.Errorf("invalid artifact checkpoint")
		}
		s.manifest.Frontiers[k] = append(json.RawMessage{}, v...)
	}
	// Remove only our known old helper, whose basename shadows Python's stdlib.
	if old, err := os.ReadFile(filepath.Join(s.root, "inspect.py")); err == nil {
		if hash(old) != "5028b4896dd9c9be3f0d470bca01de93ad81a34c6feda5b3800a8c3de1369b29" {
			return fmt.Errorf("artifact contains an unmanaged inspect.py; rename it before inspection")
		}
		if err := os.Remove(filepath.Join(s.root, "inspect.py")); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if e := atomicWrite(filepath.Join(s.root, "inspect_saga.py"), inspectionScript); e != nil {
		return e
	}
	// Frontiers and diagnostic ledgers can be large. Indentation multiplies
	// nested metadata without adding information; keep the portable form compact.
	data, e := json.Marshal(s.manifest)
	if e != nil {
		return e
	}
	if len(data)+1 > maxManifestBytes {
		return fmt.Errorf("artifact manifest exceeds %d-byte bound", maxManifestBytes)
	}
	return atomicWrite(filepath.Join(s.root, "manifest.json"), append(data, '\n'))
}
func (s *Store) Frontiers() map[fragmentcache.ContextKey]json.RawMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := map[fragmentcache.ContextKey]json.RawMessage{}
	for k, v := range s.manifest.Frontiers {
		m[k] = append(json.RawMessage{}, v...)
	}
	return m
}
func (s *Store) Report() json.RawMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append(json.RawMessage{}, s.manifest.Report...)
}
func (s *Store) Verify(ctx context.Context) error {
	for _, r := range s.Records() {
		if e := ctx.Err(); e != nil {
			return e
		}
		if _, _, e := s.Read(r.Key); e != nil {
			return fmt.Errorf("verify %s: %w", r.Key, e)
		}
	}
	return nil
}

type statusError int

func (e statusError) Error() string       { return fmt.Sprint("artifact status ", int(e)) }
func (e statusError) HTTPStatusCode() int { return int(e) }
func (s *Store) HeadObject(ctx context.Context, in *s3.HeadObjectInput, _ ...func(*s3.Options)) (*s3.HeadObjectOutput, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	b, r, e := s.Read(aws.ToString(in.Key))
	if os.IsNotExist(e) {
		return nil, statusError(404)
	}
	if e != nil {
		return nil, e
	}
	sum := sha256.Sum256(b)
	return &s3.HeadObjectOutput{ContentLength: aws.Int64(r.Size), ContentType: aws.String(r.Media), ChecksumSHA256: aws.String(base64.StdEncoding.EncodeToString(sum[:]))}, nil
}
func (s *Store) GetObject(ctx context.Context, in *s3.GetObjectInput, _ ...func(*s3.Options)) (*s3.GetObjectOutput, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	b, r, e := s.Read(aws.ToString(in.Key))
	if os.IsNotExist(e) {
		return nil, statusError(404)
	}
	if e != nil {
		return nil, e
	}
	sum := sha256.Sum256(b)
	return &s3.GetObjectOutput{Body: io.NopCloser(bytes.NewReader(b)), ContentLength: aws.Int64(r.Size), ContentType: aws.String(r.Media), ChecksumSHA256: aws.String(base64.StdEncoding.EncodeToString(sum[:]))}, nil
}
func (s *Store) PutObject(ctx context.Context, in *s3.PutObjectInput, _ ...func(*s3.Options)) (*s3.PutObjectOutput, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if aws.ToString(in.IfNoneMatch) != "*" {
		return nil, fmt.Errorf("artifact writes must be conditional")
	}
	key := aws.ToString(in.Key)
	s.mu.Lock()
	_, exists := s.records[key]
	s.mu.Unlock()
	if exists {
		return nil, statusError(412)
	}
	b, e := io.ReadAll(io.LimitReader(in.Body, fragmentcache.MaxSharedObjectBytes+1))
	if e != nil {
		return nil, e
	}
	if e = ctx.Err(); e != nil {
		return nil, e
	}
	sum := sha256.Sum256(b)
	if aws.ToString(in.ChecksumSHA256) != base64.StdEncoding.EncodeToString(sum[:]) {
		return nil, fmt.Errorf("artifact write checksum mismatch")
	}
	if e = s.put(key, aws.ToString(in.ContentType), b); e != nil {
		return nil, e
	}
	return &s3.PutObjectOutput{}, nil
}

// RoundTrip plugs portable persisted objects into the existing bounded native
// SharedReader. Its normal expected-input/renderer/body checks remain in force.
func (s *Store) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "https" || req.URL.Host != "artifact.invalid" || req.Method != "GET" {
		return nil, fmt.Errorf("artifact transport only reads its own namespace")
	}
	if e := req.Context().Err(); e != nil {
		return nil, e
	}
	b, r, e := s.Read(strings.TrimPrefix(req.URL.Path, "/"))
	status := http.StatusOK
	if os.IsNotExist(e) {
		status = http.StatusNotFound
		b = nil
	} else if e != nil {
		return nil, e
	}
	h := http.Header{}
	h.Set("Content-Type", r.Media)
	return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(bytes.NewReader(b)), ContentLength: int64(len(b)), Request: req}, nil
}
func (s *Store) Upload(ctx context.Context, options fragmentcache.SharedOptions) error {
	ctx, end := fragmentcache.BeginPublicationSession(ctx)
	defer end()
	for _, r := range s.Records() {
		b, _, e := s.Read(r.Key)
		if e != nil {
			return e
		}
		record, e := fragmentcache.NewSharedPublishRecord(r.Key, r.Media, b)
		if e != nil {
			return e
		}
		if e = record.Publish(ctx, options, nil); e != nil {
			return e
		}
	}
	return nil
}
