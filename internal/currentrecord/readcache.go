package currentrecord

import (
	"bytes"
	"container/list"
	"crypto/sha256"
	"sync"
)

// The envelope validator depends only on these bytes. Share accepted records
// across callers/commits; filesystem checks and reading still happen on every
// Read, and domain Project keeps its own unknown-field/type validation.
var validatedRecords = recordReadCache{limit: 8 << 20}

type recordReadEntry struct {
	done  chan struct{}
	value *Record
	err   error
	size  int
	order *list.Element
}
type recordReadCache struct {
	mu           sync.Mutex
	entries      map[[32]byte]*recordReadEntry
	order        list.List
	bytes, limit int
}

func (c *recordReadCache) read(data []byte, decode func([]byte) (*Record, error)) (*Record, error) {
	key := sha256.Sum256(data)
	c.mu.Lock()
	if c.entries == nil {
		c.entries = map[[32]byte]*recordReadEntry{}
	}
	if e := c.entries[key]; e != nil {
		c.mu.Unlock()
		<-e.done
		c.mu.Lock()
		if e.order != nil {
			c.order.MoveToFront(e.order)
		}
		c.mu.Unlock()
		return cloneReadRecord(e.value), e.err
	}
	e := &recordReadEntry{done: make(chan struct{})}
	c.entries[key] = e
	c.mu.Unlock()
	e.value, e.err = decode(data)
	c.mu.Lock()
	if e.err == nil && len(data) <= c.limit {
		e.size = len(data)
		e.order = c.order.PushFront(key)
		c.bytes += e.size
		for c.bytes > c.limit || c.order.Len() > 1024 {
			last := c.order.Back()
			k := last.Value.([32]byte)
			old := c.entries[k]
			c.order.Remove(last)
			old.order = nil
			delete(c.entries, k)
			c.bytes -= old.size
		}
	} else {
		delete(c.entries, key)
	}
	close(e.done)
	c.mu.Unlock()
	return cloneReadRecord(e.value), e.err
}
func cloneReadRecord(v *Record) *Record {
	if v == nil {
		return nil
	}
	result := *v
	result.Content = bytes.Clone(v.Content)
	result.State = bytes.Clone(v.State)
	return &result
}

// Raw content is canonicalized repeatedly by independent native projections.
// Its digest is a pure function of the bytes; memoize the small result rather
// than retaining another copy of the content.
var rawContentDigests = rawDigestCache{}

type rawDigestValue struct {
	key    [32]byte
	digest string
}
type rawDigestCache struct {
	mu     sync.Mutex
	values map[[32]byte]*list.Element
	order  list.List
}

func (c *rawDigestCache) digest(data []byte, load func() (string, error)) (string, error) {
	key := sha256.Sum256(data)
	c.mu.Lock()
	if e := c.values[key]; e != nil {
		c.order.MoveToFront(e)
		v := e.Value.(rawDigestValue).digest
		c.mu.Unlock()
		return v, nil
	}
	c.mu.Unlock()
	value, err := load()
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.values == nil {
		c.values = map[[32]byte]*list.Element{}
	}
	if c.values[key] == nil {
		c.values[key] = c.order.PushFront(rawDigestValue{key, value})
	}
	if c.order.Len() > 4096 {
		old := c.order.Back()
		delete(c.values, old.Value.(rawDigestValue).key)
		c.order.Remove(old)
	}
	return value, nil
}
