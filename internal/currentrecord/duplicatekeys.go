package currentrecord

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ErrNotOneValue reports data that holds no JSON value or more than one.
var ErrNotOneValue = fmt.Errorf("record must contain exactly one JSON value")

// CheckStrictJSON reports whether data is exactly one JSON value whose
// objects never repeat a key. It is a single byte scan, many times cheaper
// than walking json.Decoder tokens, and it compares keys after unescaping, so
// "a" and "\u0061" count as the same key.
func CheckStrictJSON(data []byte) error {
	if !json.Valid(data) {
		// Let the standard decoder describe the syntax problem.
		var discard any
		err := json.Unmarshal(data, &discard)
		if err == nil || strings.Contains(err.Error(), "after top-level value") {
			return ErrNotOneValue
		}
		return err
	}
	s := duplicateScanner{data: data}
	return s.value()
}

// DuplicateKeyError names a key an object repeats.
type DuplicateKeyError struct{ Key string }

func (e DuplicateKeyError) Error() string {
	return fmt.Sprintf("duplicate or invalid JSON key %q", e.Key)
}

// duplicateScanner walks JSON that json.Valid has already accepted, so it only
// tracks structure and object keys.
type duplicateScanner struct {
	data []byte
	i    int
}

func (s *duplicateScanner) space() {
	for s.i < len(s.data) {
		switch s.data[s.i] {
		case ' ', '\t', '\n', '\r':
			s.i++
		default:
			return
		}
	}
}

func (s *duplicateScanner) value() error {
	s.space()
	if s.i >= len(s.data) {
		return nil
	}
	switch s.data[s.i] {
	case '{':
		return s.object()
	case '[':
		s.i++
		for {
			s.space()
			if s.data[s.i] == ']' {
				s.i++
				return nil
			}
			if err := s.value(); err != nil {
				return err
			}
			s.space()
			if s.data[s.i] == ',' {
				s.i++
			}
		}
	case '"':
		_, _ = s.str()
		return nil
	default:
		for s.i < len(s.data) {
			switch s.data[s.i] {
			case ',', '}', ']', ' ', '\t', '\n', '\r':
				return nil
			}
			s.i++
		}
		return nil
	}
}

func (s *duplicateScanner) object() error {
	s.i++ // {
	var seen map[string]struct{}
	for {
		s.space()
		if s.data[s.i] == '}' {
			s.i++
			return nil
		}
		raw, escaped := s.str()
		key := string(raw)
		if escaped {
			var decoded string
			if err := json.Unmarshal(s.data[s.i-len(raw)-2:s.i], &decoded); err != nil {
				return err
			}
			key = decoded
		}
		if seen == nil {
			seen = map[string]struct{}{}
		}
		if _, dup := seen[key]; dup {
			return DuplicateKeyError{Key: key}
		}
		seen[key] = struct{}{}
		s.space()
		s.i++ // :
		if err := s.value(); err != nil {
			return err
		}
		s.space()
		if s.data[s.i] == ',' {
			s.i++
		}
	}
}

// str consumes a string and returns its raw contents (without quotes) and
// whether it contains escapes.
func (s *duplicateScanner) str() ([]byte, bool) {
	s.i++ // opening quote
	start, escaped := s.i, false
	for s.i < len(s.data) {
		switch s.data[s.i] {
		case '\\':
			escaped = true
			s.i += 2
			continue
		case '"':
			raw := s.data[start:s.i]
			s.i++
			return raw, escaped
		}
		s.i++
	}
	return s.data[start:], escaped
}
