package currentrecord

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tokenStrict is the previous token-walking check, kept as the reference the
// byte scanner must agree with.
func tokenStrict(data []byte) error {
	tokens := json.NewDecoder(bytes.NewReader(data))
	var walk func() error
	walk = func() error {
		token, err := tokens.Token()
		if err != nil {
			return err
		}
		delim, ok := token.(json.Delim)
		if !ok {
			return nil
		}
		switch delim {
		case '{':
			seen := map[string]bool{}
			for tokens.More() {
				key, err := tokens.Token()
				if err != nil {
					return err
				}
				name, ok := key.(string)
				if !ok || seen[name] {
					return errors.New("duplicate")
				}
				seen[name] = true
				if err := walk(); err != nil {
					return err
				}
			}
		case '[':
			for tokens.More() {
				if err := walk(); err != nil {
					return err
				}
			}
		}
		_, err = tokens.Token()
		return err
	}
	if err := walk(); err != nil {
		return err
	}
	if _, err := tokens.Token(); err != io.EOF {
		return errors.New("trailing")
	}
	return nil
}

func TestCheckStrictJSONAgreesWithTokenWalk(t *testing.T) {
	cases := map[string]bool{ // input -> accepted
		`{}`: true, `[]`: true, `"x"`: true, `1`: true, `null`: true,
		`{"a":1,"b":2}`:                           true,
		`{"a":1,"a":2}`:                           false,
		`{"a":1,"\u0061":2}`:                      false,
		`{"a\"b":1,"a\"b":2}`:                     false,
		`{"a\"b":1,"a\\b":2}`:                     true,
		`{"x":{"a":1},"y":{"a":1}}`:               true,
		`{"x":{"a":1,"a":2}}`:                     false,
		`[{"a":1},{"a":1}]`:                       true,
		`[{"a":1,"b":[{"c":1,"c":2}]}]`:           false,
		`{"s":"} { \"a\": 1, \"a\": 2 }","t":[]}`: true,
		` { "a" : [ 1 , 2 , { "b" : true } ] } `:  true,
		`{} {}`:                                   false,
		`{"a":1}x`:                                false,
		``:                                        false,
		`{"a":}`:                                  false,
	}
	for input, accepted := range cases {
		got := CheckStrictJSON([]byte(input)) == nil
		if got != accepted {
			t.Errorf("CheckStrictJSON(%s) accepted=%v; want %v", input, got, accepted)
		}
		if reference := tokenStrict([]byte(input)) == nil; reference != accepted {
			t.Errorf("reference token walk disagrees on %s: %v", input, reference)
		}
	}
	var dup DuplicateKeyError
	if err := CheckStrictJSON([]byte(`{"k":1,"k":2}`)); !errors.As(err, &dup) || dup.Key != "k" || !strings.Contains(err.Error(), `"k"`) {
		t.Errorf("duplicate error = %v", err)
	}
	if err := CheckStrictJSON([]byte(`{} {}`)); !errors.Is(err, ErrNotOneValue) {
		t.Errorf("trailing value error = %v; want ErrNotOneValue", err)
	}
}

// Every record in this repository's own Saga must get the same verdict from
// both checks.
func TestCheckStrictJSONAgreesOnTheRepositorySaga(t *testing.T) {
	root := filepath.Join("..", "..", "change.saga")
	if _, err := os.Stat(root); err != nil {
		t.Skip("repository Saga not present")
	}
	checked := 0
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".json" {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if got, want := CheckStrictJSON(data) == nil, tokenStrict(data) == nil; got != want {
			t.Errorf("%s: scanner accepted=%v, token walk accepted=%v", path, got, want)
		}
		checked++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 100 {
		t.Fatalf("only %d records checked", checked)
	}
}
