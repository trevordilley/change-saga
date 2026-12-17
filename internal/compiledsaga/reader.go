package compiledsaga

import (
	"bytes"
	"fmt"
	"os"
	"sort"
	"sync"
	"unicode/utf8"
)

// Reader owns an immutable image. Accessors copy returned values, so they
// remain valid after Close. Close waits for in-flight accessors and is idempotent.
// No unsafe Go pointers or strings escape the mapping.
type Reader struct {
	mu                                         sync.RWMutex
	data                                       []byte
	release                                    func() error
	n, m, l                                    uint64
	eo, ee, out, in, types, lo, so, sl, po, pl uint64
}

// FromBytes takes ownership of data; the caller must not subsequently mutate it.
// This path has no OS dependency and uses the same validation as mapped files.
func FromBytes(data []byte) (*Reader, error) { return newReader(data, nil) }
func Open(path string) (*Reader, error) {
	data, release, err := mapFile(path)
	if err != nil {
		return nil, err
	}
	r, err := newReader(data, release)
	if err != nil {
		_ = release()
		return nil, err
	}
	return r, nil
}
func newReader(data []byte, release func() error) (*Reader, error) {
	r := &Reader{data: data, release: release}
	if err := r.validate(); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return r, nil
}
func (r *Reader) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.data == nil {
		return nil
	}
	r.data = nil
	if r.release != nil {
		return r.release()
	}
	return nil
}
func (r *Reader) Identity() (id [32]byte, err error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.data == nil {
		return id, ErrClosed
	}
	copy(id[:], r.data[120:152])
	return id, nil
}
func (r *Reader) Size() int { r.mu.RLock(); defer r.mu.RUnlock(); return len(r.data) }
func (r *Reader) Counts() (entities, edges, locations uint64) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.data == nil {
		return
	}
	return r.n, r.m, r.l
}
func (r *Reader) str(rec []byte, at int) []byte {
	o, n := uint64(le.Uint32(rec[at:])), uint64(le.Uint32(rec[at+4:]))
	return r.data[r.so+o : r.so+o+n]
}
func (r *Reader) payload(rec []byte, at int) []byte {
	o, n := le.Uint64(rec[at:]), le.Uint64(rec[at+8:])
	return r.data[r.po+o : r.po+o+n]
}
func (r *Reader) entity(i uint64) []byte { return r.data[r.eo+i*entitySize : r.eo+(i+1)*entitySize] }
func (r *Reader) edge(i uint64) []byte   { return r.data[r.ee+i*edgeSize : r.ee+(i+1)*edgeSize] }
func (r *Reader) location(i uint64) []byte {
	return r.data[r.lo+i*locationSize : r.lo+(i+1)*locationSize]
}
func (r *Reader) find(id string) uint64 {
	return uint64(sort.Search(int(r.n), func(i int) bool { return string(r.str(r.entity(uint64(i)), 0)) >= id }))
}
func (r *Reader) copyEntity(i uint64) Entity {
	rec := r.entity(i)
	return Entity{ID: string(r.str(rec, 0)), Kind: string(r.str(rec, 8)), Data: bytes.Clone(r.payload(rec, 16)), Order: le.Uint32(rec[48:])}
}
func (r *Reader) Lookup(id string) (Entity, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.data == nil {
		return Entity{}, false, ErrClosed
	}
	i := r.find(id)
	if i == r.n || string(r.str(r.entity(i), 0)) != id {
		return Entity{}, false, nil
	}
	return r.copyEntity(i), true, nil
}
func (r *Reader) EntityAt(index uint64) (Entity, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.data == nil {
		return Entity{}, ErrClosed
	}
	if index >= r.n {
		return Entity{}, fmt.Errorf("%w: entity index", ErrInvalid)
	}
	return r.copyEntity(index), nil
}

// Range returns the half-open sorted identifier range with prefix. No records
// are decoded or allocated. Call EntityAt only for the requested page.
func (r *Reader) Range(prefix string) (start, end uint64, err error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.data == nil {
		return 0, 0, ErrClosed
	}
	start = r.find(prefix)
	end = start + uint64(sort.Search(int(r.n-start), func(i int) bool { b := r.str(r.entity(start+uint64(i)), 0); return !bytes.HasPrefix(b, []byte(prefix)) }))
	return
}
func (r *Reader) copyEdge(i uint64) Edge {
	rec := r.edge(i)
	return Edge{From: string(r.str(r.entity(uint64(le.Uint32(rec))), 0)), To: string(r.str(r.entity(uint64(le.Uint32(rec[4:]))), 0)), Type: string(r.str(rec, 8)), Data: bytes.Clone(r.payload(rec, 16))}
}

// Relationships uses compiled CSR adjacency. A type filter touches only the
// selected endpoint's degree, never the global edge collection.
func (r *Reader) Relationships(id string, incoming bool, kind string) ([]Edge, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.data == nil {
		return nil, ErrClosed
	}
	i := r.find(id)
	if i == r.n || string(r.str(r.entity(i), 0)) != id {
		return []Edge{}, nil
	}
	rec := r.entity(i)
	at, base := 32, r.out
	if incoming {
		at, base = 40, r.in
	}
	start, n := uint64(le.Uint32(rec[at:])), uint64(le.Uint32(rec[at+4:]))
	result := []Edge{}
	for j := start; j < start+n; j++ {
		idx := uint64(le.Uint32(r.data[base+j*4:]))
		if kind == "" || string(r.str(r.edge(idx), 8)) == kind {
			result = append(result, r.copyEdge(idx))
		}
	}
	return result, nil
}
func (r *Reader) RelationshipsByType(kind string) ([]Edge, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.data == nil {
		return nil, ErrClosed
	}
	at := sort.Search(int(r.m), func(i int) bool {
		idx := le.Uint32(r.data[r.types+uint64(i)*4:])
		return string(r.str(r.edge(uint64(idx)), 8)) >= kind
	})
	result := []Edge{}
	for ; uint64(at) < r.m; at++ {
		idx := le.Uint32(r.data[r.types+uint64(at)*4:])
		if string(r.str(r.edge(uint64(idx)), 8)) != kind {
			break
		}
		result = append(result, r.copyEdge(uint64(idx)))
	}
	return result, nil
}

// DocumentationAt finds evidence overlaps using the sorted source index and
// prefix maximum ends. A zero/zero query selects every reference in the file.
func (r *Reader) DocumentationAt(path, commit string, start, end uint32) ([]Location, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.data == nil {
		return nil, ErrClosed
	}
	if (start == 0) != (end == 0) || start > end {
		return nil, fmt.Errorf("invalid source range")
	}
	compare := func(rec []byte) int {
		if c := bytes.Compare(r.str(rec, 0), []byte(path)); c != 0 {
			return c
		}
		return bytes.Compare(r.str(rec, 8), []byte(commit))
	}
	first := sort.Search(int(r.l), func(i int) bool { return compare(r.location(uint64(i))) >= 0 })
	last := sort.Search(int(r.l), func(i int) bool {
		rec := r.location(uint64(i))
		c := compare(rec)
		return c > 0 || c == 0 && end != 0 && le.Uint32(rec[16:]) > end
	})
	result := []Location{}
	for i := last - 1; i >= first; i-- {
		rec := r.location(uint64(i))
		if start != 0 && le.Uint32(rec[32:]) < start {
			break
		}
		a, b := le.Uint32(rec[16:]), le.Uint32(rec[20:])
		if start == 0 || b == 0 || b >= start {
			result = append(result, Location{Path: path, Commit: commit, Start: a, End: b, Owner: string(r.str(r.entity(uint64(le.Uint32(rec[24:]))), 0)), Evidence: string(r.str(r.entity(uint64(le.Uint32(rec[28:]))), 0))})
		}
	}
	return result, nil
}
func (r *Reader) validate() error {
	d := r.data
	if len(d) < headerSize || string(d[:8]) != "SAGAMAP1" {
		return fmt.Errorf("header")
	}
	if le.Uint32(d[8:]) != Version || le.Uint32(d[12:]) != CompilerVersion {
		return fmt.Errorf("version")
	}
	if le.Uint64(d[16:]) != uint64(len(d)) {
		return fmt.Errorf("length")
	}
	r.eo, r.n, r.ee, r.m = le.Uint64(d[24:]), le.Uint64(d[32:]), le.Uint64(d[40:]), le.Uint64(d[48:])
	r.out, r.in, r.lo, r.l = le.Uint64(d[56:]), le.Uint64(d[64:]), le.Uint64(d[72:]), le.Uint64(d[80:])
	r.so, r.sl, r.po, r.pl, r.types = le.Uint64(d[88:]), le.Uint64(d[96:]), le.Uint64(d[104:]), le.Uint64(d[112:]), le.Uint64(d[184:])
	pos := uint64(headerSize)
	for _, s := range [][3]uint64{{r.eo, r.n, entitySize}, {r.ee, r.m, edgeSize}, {r.out, r.m, 4}, {r.in, r.m, 4}, {r.types, r.m, 4}, {r.lo, r.l, locationSize}, {r.so, r.sl, 1}, {r.po, r.pl, 1}} {
		if s[0] != pos || pos > uint64(len(d)) || s[1] > (uint64(len(d))-pos)/s[2] {
			return fmt.Errorf("section bounds")
		}
		pos += s[1] * s[2]
	}
	if pos != uint64(len(d)) || r.n > uint64(^uint32(0)) || r.m > uint64(^uint32(0)) {
		return fmt.Errorf("section length")
	}
	sum := imageChecksum(d)
	if !bytes.Equal(sum[:], d[152:184]) {
		return fmt.Errorf("checksum")
	}
	checkString := func(rec []byte, at int) bool {
		o, n := uint64(le.Uint32(rec[at:])), uint64(le.Uint32(rec[at+4:]))
		return o <= r.sl && n <= r.sl-o && utf8.Valid(d[r.so+o:r.so+o+n])
	}
	checkPayload := func(rec []byte) bool {
		o, n := le.Uint64(rec[16:]), le.Uint64(rec[24:])
		return o <= r.pl && n <= r.pl-o
	}
	var outEnd, inEnd uint64
	for i := uint64(0); i < r.n; i++ {
		rec := r.entity(i)
		if !checkString(rec, 0) || !checkString(rec, 8) || !checkPayload(rec) {
			return fmt.Errorf("entity bounds")
		}
		if len(r.str(rec, 0)) == 0 || i > 0 && bytes.Compare(r.str(r.entity(i-1), 0), r.str(rec, 0)) >= 0 {
			return fmt.Errorf("entity order")
		}
		for _, side := range []struct {
			at       int
			base     uint64
			end      *uint64
			endpoint int
		}{{32, r.out, &outEnd, 0}, {40, r.in, &inEnd, 4}} {
			s, n := uint64(le.Uint32(rec[side.at:])), uint64(le.Uint32(rec[side.at+4:]))
			if s != *side.end || s > r.m || n > r.m-s {
				return fmt.Errorf("adjacency bounds")
			}
			var previous uint32
			for j := uint64(0); j < n; j++ {
				idx := le.Uint32(d[side.base+(s+j)*4:])
				if uint64(idx) >= r.m || j > 0 && idx <= previous || uint64(le.Uint32(r.edge(uint64(idx))[side.endpoint:])) != i {
					return fmt.Errorf("adjacency index")
				}
				previous = idx
			}
			*side.end = s + n
		}
	}
	if outEnd != r.m || inEnd != r.m {
		return fmt.Errorf("adjacency length")
	}
	var prevType []byte
	var prevIdx uint32
	for i := uint64(0); i < r.m; i++ {
		rec := r.edge(i)
		if uint64(le.Uint32(rec)) >= r.n || uint64(le.Uint32(rec[4:])) >= r.n || !checkString(rec, 8) || !checkPayload(rec) {
			return fmt.Errorf("edge bounds")
		}
		idx := le.Uint32(d[r.types+i*4:])
		if uint64(idx) >= r.m {
			return fmt.Errorf("type index")
		}
		typerec := r.edge(uint64(idx))
		if !checkString(typerec, 8) {
			return fmt.Errorf("type bounds")
		}
		kind := r.str(typerec, 8)
		if i > 0 {
			c := bytes.Compare(prevType, kind)
			if c > 0 || c == 0 && prevIdx >= idx {
				return fmt.Errorf("type order")
			}
		}
		prevType, prevIdx = kind, idx
	}
	var prev []byte
	var maxEnd uint32
	for i := uint64(0); i < r.l; i++ {
		rec := r.location(i)
		if !checkString(rec, 0) || !checkString(rec, 8) || uint64(le.Uint32(rec[24:])) >= r.n || uint64(le.Uint32(rec[28:])) >= r.n {
			return fmt.Errorf("location bounds")
		}
		a, b := le.Uint32(rec[16:]), le.Uint32(rec[20:])
		if (a == 0) != (b == 0) || a > b {
			return fmt.Errorf("location range")
		}
		same := false
		if prev != nil {
			c := bytes.Compare(r.str(prev, 0), r.str(rec, 0))
			if c == 0 {
				c = bytes.Compare(r.str(prev, 8), r.str(rec, 8))
				same = c == 0
			}
			if c > 0 || same && le.Uint32(prev[16:]) > a {
				return fmt.Errorf("location order")
			}
		}
		if !same {
			maxEnd = 0
		}
		effective := b
		if b == 0 {
			effective = ^uint32(0)
		}
		if effective > maxEnd {
			maxEnd = effective
		}
		if le.Uint32(rec[32:]) != maxEnd {
			return fmt.Errorf("location prefix")
		}
		prev = rec
	}
	return nil
}

// readFile is the portable fallback; mmap implementations may also use it when
// the kernel or filesystem refuses a read-only mapping.
func readFile(path string) ([]byte, func() error, error) {
	b, err := os.ReadFile(path)
	return b, func() error { return nil }, err
}
