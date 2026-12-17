// Package compiledsaga implements an immutable, indexed read image. The format
// contains explicit little-endian integers and relative offsets, never Go layouts.
package compiledsaga

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sort"
)

const (
	Version         = 1
	CompilerVersion = 2
	headerSize      = 192
	entitySize      = 64
	edgeSize        = 40
	locationSize    = 40
)

var le = binary.LittleEndian
var ErrInvalid = errors.New("invalid compiled Saga")
var ErrClosed = errors.New("compiled Saga is closed")

type Entity struct {
	ID, Kind string
	Data     []byte
	Order    uint32
}
type Edge struct {
	From, To, Type string
	Data           []byte
}

// Location indexes an inclusive source range. Zero/zero means the whole file.
type Location struct {
	Path, Commit, Owner, Evidence string
	Start, End                    uint32
}
type Model struct {
	Entities  []Entity
	Edges     []Edge
	Locations []Location
}

// Encode compiles a semantic model. Input order is immaterial except for the
// explicit authored Order field. Duplicate identities are errors.
func Encode(model Model, identity [32]byte) ([]byte, error) {
	entities := append([]Entity(nil), model.Entities...)
	edges := append([]Edge(nil), model.Edges...)
	locations := append([]Location(nil), model.Locations...)
	sort.Slice(entities, func(i, j int) bool { return entities[i].ID < entities[j].ID })
	if uint64(len(entities)) > math.MaxUint32 || uint64(len(edges)) > math.MaxUint32 {
		return nil, fmt.Errorf("%w: too many records", ErrInvalid)
	}
	ids := make(map[string]uint32, len(entities))
	stringsSet := map[string]bool{"": true}
	for i, e := range entities {
		if e.ID == "" {
			return nil, fmt.Errorf("%w: empty entity ID", ErrInvalid)
		}
		if _, ok := ids[e.ID]; ok {
			return nil, fmt.Errorf("%w: duplicate %s", ErrInvalid, e.ID)
		}
		ids[e.ID] = uint32(i)
		stringsSet[e.ID] = true
		stringsSet[e.Kind] = true
	}
	sort.Slice(edges, func(i, j int) bool {
		a, b := edges[i], edges[j]
		if a.From != b.From {
			return a.From < b.From
		}
		if a.Type != b.Type {
			return a.Type < b.Type
		}
		if a.To != b.To {
			return a.To < b.To
		}
		return bytes.Compare(a.Data, b.Data) < 0
	})
	for _, e := range edges {
		if _, ok := ids[e.From]; !ok {
			return nil, fmt.Errorf("%w: missing edge source %s", ErrInvalid, e.From)
		}
		if _, ok := ids[e.To]; !ok {
			return nil, fmt.Errorf("%w: missing edge target %s", ErrInvalid, e.To)
		}
		stringsSet[e.Type] = true
	}
	sort.Slice(locations, func(i, j int) bool {
		a, b := locations[i], locations[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Commit != b.Commit {
			return a.Commit < b.Commit
		}
		if a.Start != b.Start {
			return a.Start < b.Start
		}
		if a.End != b.End {
			return a.End < b.End
		}
		if a.Owner != b.Owner {
			return a.Owner < b.Owner
		}
		return a.Evidence < b.Evidence
	})
	if len(locations) > 0 {
		unique := locations[:1]
		for _, l := range locations[1:] {
			if l != unique[len(unique)-1] {
				unique = append(unique, l)
			}
		}
		locations = unique
	}
	for _, l := range locations {
		if _, ok := ids[l.Owner]; !ok {
			return nil, fmt.Errorf("%w: missing location owner", ErrInvalid)
		}
		if _, ok := ids[l.Evidence]; !ok {
			return nil, fmt.Errorf("%w: missing evidence", ErrInvalid)
		}
		if (l.Start == 0) != (l.End == 0) || l.Start > l.End {
			return nil, fmt.Errorf("%w: invalid source range", ErrInvalid)
		}
		stringsSet[l.Path] = true
		stringsSet[l.Commit] = true
	}
	stringsList := make([]string, 0, len(stringsSet))
	for s := range stringsSet {
		stringsList = append(stringsList, s)
	}
	sort.Strings(stringsList)
	stringsOff := map[string]uint32{}
	var table []byte
	for _, s := range stringsList {
		if uint64(len(table))+uint64(len(s)) > math.MaxUint32 {
			return nil, fmt.Errorf("%w: string table exceeds 4GiB", ErrInvalid)
		}
		stringsOff[s] = uint32(len(table))
		table = append(table, s...)
	}
	n, m, l := uint64(len(entities)), uint64(len(edges)), uint64(len(locations))
	eo := uint64(headerSize)
	ee := eo + n*entitySize
	out := ee + m*edgeSize
	in := out + m*4
	types := in + m*4
	lo := types + m*4
	so := lo + l*locationSize
	po := so + uint64(len(table))
	if po > uint64(int(^uint(0)>>1)) {
		return nil, fmt.Errorf("%w: image too large", ErrInvalid)
	}
	data := make([]byte, int(po))
	copy(data, "SAGAMAP1")
	le.PutUint32(data[8:], Version)
	le.PutUint32(data[12:], CompilerVersion)
	put := func(at int, v uint64) { le.PutUint64(data[at:], v) }
	put(24, eo)
	put(32, n)
	put(40, ee)
	put(48, m)
	put(56, out)
	put(64, in)
	put(72, lo)
	put(80, l)
	put(88, so)
	put(96, uint64(len(table)))
	put(104, po)
	put(184, types)
	copy(data[120:152], identity[:])
	copy(data[so:], table)
	str := func(rec []byte, at int, s string) {
		le.PutUint32(rec[at:], stringsOff[s])
		le.PutUint32(rec[at+4:], uint32(len(s)))
	}
	payload := func(at uint64, b []byte) {
		le.PutUint64(data[at:], uint64(len(data))-po)
		le.PutUint64(data[at+8:], uint64(len(b)))
		data = append(data, b...)
	}
	outgoing := make([][]uint32, len(entities))
	incoming := make([][]uint32, len(entities))
	byType := make([]uint32, len(edges))
	for i, e := range edges {
		rec := data[ee+uint64(i)*edgeSize:]
		a, b := ids[e.From], ids[e.To]
		le.PutUint32(rec, a)
		le.PutUint32(rec[4:], b)
		str(rec, 8, e.Type)
		payload(ee+uint64(i)*edgeSize+16, e.Data)
		outgoing[a] = append(outgoing[a], uint32(i))
		incoming[b] = append(incoming[b], uint32(i))
		byType[i] = uint32(i)
	}
	sort.Slice(byType, func(i, j int) bool {
		a, b := byType[i], byType[j]
		if edges[a].Type != edges[b].Type {
			return edges[a].Type < edges[b].Type
		}
		return a < b
	})
	for i, e := range byType {
		le.PutUint32(data[types+uint64(i)*4:], e)
	}
	var outPos, inPos uint32
	for i, e := range entities {
		at := eo + uint64(i)*entitySize
		rec := data[at:]
		str(rec, 0, e.ID)
		str(rec, 8, e.Kind)
		le.PutUint32(rec[32:], outPos)
		le.PutUint32(rec[36:], uint32(len(outgoing[i])))
		le.PutUint32(rec[40:], inPos)
		le.PutUint32(rec[44:], uint32(len(incoming[i])))
		le.PutUint32(rec[48:], e.Order)
		for _, idx := range outgoing[i] {
			le.PutUint32(data[out+uint64(outPos)*4:], idx)
			outPos++
		}
		for _, idx := range incoming[i] {
			le.PutUint32(data[in+uint64(inPos)*4:], idx)
			inPos++
		}
		payload(at+16, e.Data)
	}
	var maxEnd uint32
	for i, l := range locations {
		if i == 0 || l.Path != locations[i-1].Path || l.Commit != locations[i-1].Commit {
			maxEnd = 0
		}
		end := l.End
		if end == 0 {
			end = math.MaxUint32
		}
		if end > maxEnd {
			maxEnd = end
		}
		rec := data[lo+uint64(i)*locationSize:]
		str(rec, 0, l.Path)
		str(rec, 8, l.Commit)
		le.PutUint32(rec[16:], l.Start)
		le.PutUint32(rec[20:], l.End)
		le.PutUint32(rec[24:], ids[l.Owner])
		le.PutUint32(rec[28:], ids[l.Evidence])
		le.PutUint32(rec[32:], maxEnd)
	}
	put(16, uint64(len(data)))
	put(112, uint64(len(data))-po)
	sum := imageChecksum(data)
	copy(data[152:184], sum[:])
	return data, nil
}

// The checksum excludes only its own field; header identities and offsets are
// protected along with every table and payload byte.
func imageChecksum(data []byte) (sum [32]byte) {
	h := sha256.New()
	h.Write(data[:152])
	h.Write(data[184:])
	h.Sum(sum[:0])
	return
}
