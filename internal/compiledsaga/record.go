package compiledsaga

import (
	"encoding/json"
	"fmt"
	"reflect"
	"time"
)

// MarshalRecord encodes a bounded leaf/compatibility record as canonical JSON
// keyed by exported Go field names. Unlike authored/output JSON, this preserves
// derived exported fields tagged json:"-" (heads, stale state, source paths).
// It never encodes private loader state. These payloads are compiler-versioned;
// the fixed tables and indexes, rather than payload JSON, answer graph queries.
func MarshalRecord(value any) ([]byte, error) {
	v, err := recordValue(reflect.ValueOf(value))
	if err != nil {
		return nil, err
	}
	return json.Marshal(v)
}

var timeType = reflect.TypeOf(time.Time{})

func recordValue(v reflect.Value) (any, error) {
	if !v.IsValid() {
		return nil, nil
	}
	if v.Kind() == reflect.Interface || v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return nil, nil
		}
		return recordValue(v.Elem())
	}
	if v.Type() == timeType {
		return v.Interface(), nil
	}
	switch v.Kind() {
	case reflect.Struct:
		obj := map[string]any{}
		for i := 0; i < v.NumField(); i++ {
			f := v.Type().Field(i)
			if !f.IsExported() {
				continue
			}
			x, err := recordValue(v.Field(i))
			if err != nil {
				return nil, err
			}
			obj[f.Name] = x
		}
		return obj, nil
	case reflect.Slice, reflect.Array:
		if v.Kind() == reflect.Slice && v.IsNil() {
			return nil, nil
		}
		if v.Type() == reflect.TypeOf([]byte{}) {
			return v.Interface(), nil
		}
		items := make([]any, v.Len())
		for i := range items {
			x, err := recordValue(v.Index(i))
			if err != nil {
				return nil, err
			}
			items[i] = x
		}
		return items, nil
	case reflect.Map:
		if v.IsNil() {
			return nil, nil
		}
		if v.Type().Key().Kind() != reflect.String {
			return nil, fmt.Errorf("unsupported record map key %s", v.Type().Key())
		}
		obj := map[string]any{}
		iter := v.MapRange()
		for iter.Next() {
			x, err := recordValue(iter.Value())
			if err != nil {
				return nil, err
			}
			obj[iter.Key().String()] = x
		}
		return obj, nil
	case reflect.Bool, reflect.String, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		return v.Interface(), nil
	default:
		return nil, fmt.Errorf("unsupported record value %s", v.Type())
	}
}
func UnmarshalRecord(data []byte, target any) error {
	v := reflect.ValueOf(target)
	if v.Kind() != reflect.Pointer || v.IsNil() {
		return fmt.Errorf("record target must be a pointer")
	}
	return readRecord(data, v.Elem())
}
func readRecord(data []byte, v reflect.Value) error {
	if string(data) == "null" {
		v.SetZero()
		return nil
	}
	if v.Kind() == reflect.Pointer {
		v.Set(reflect.New(v.Type().Elem()))
		return readRecord(data, v.Elem())
	}
	if v.Type() == timeType {
		return json.Unmarshal(data, v.Addr().Interface())
	}
	switch v.Kind() {
	case reflect.Struct:
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(data, &obj); err != nil {
			return err
		}
		for i := 0; i < v.NumField(); i++ {
			f := v.Type().Field(i)
			if !f.IsExported() {
				continue
			}
			b, ok := obj[f.Name]
			if !ok {
				return fmt.Errorf("missing compiled record field %s.%s", v.Type(), f.Name)
			}
			if err := readRecord(b, v.Field(i)); err != nil {
				return fmt.Errorf("%s.%s: %w", v.Type(), f.Name, err)
			}
			delete(obj, f.Name)
		}
		if len(obj) != 0 {
			return fmt.Errorf("unknown compiled record fields for %s", v.Type())
		}
		return nil
	case reflect.Slice, reflect.Array:
		if v.Type() == reflect.TypeOf([]byte{}) {
			return json.Unmarshal(data, v.Addr().Interface())
		}
		var items []json.RawMessage
		if err := json.Unmarshal(data, &items); err != nil {
			return err
		}
		if v.Kind() == reflect.Slice {
			v.Set(reflect.MakeSlice(v.Type(), len(items), len(items)))
		} else if len(items) != v.Len() {
			return fmt.Errorf("record array length")
		}
		for i, b := range items {
			if err := readRecord(b, v.Index(i)); err != nil {
				return err
			}
		}
		return nil
	case reflect.Map:
		if v.Type().Key().Kind() != reflect.String {
			return fmt.Errorf("unsupported record map")
		}
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(data, &obj); err != nil {
			return err
		}
		v.Set(reflect.MakeMapWithSize(v.Type(), len(obj)))
		for k, b := range obj {
			key := reflect.New(v.Type().Key()).Elem()
			key.SetString(k)
			value := reflect.New(v.Type().Elem()).Elem()
			if err := readRecord(b, value); err != nil {
				return err
			}
			v.SetMapIndex(key, value)
		}
		return nil
	default:
		return json.Unmarshal(data, v.Addr().Interface())
	}
}
