package geodesy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
)

// PROJJSON is handled as JSON values the way zarr-go decodes them: objects
// as map[string]any, arrays as []any, integers as int64 (uint64 above
// int64's range, json.Number beyond 64 bits), other numbers as float64.
// Values built in Go (a []string, an int, a float32) are normalized to that
// form first.

// normalize returns v as a JSON value of the canonical form. It refuses a
// value whose objects, arrays and pointers nest deeper than maxNesting
// levels: PROJJSON's reader recurses once a level, and Go values can be
// cyclic.
func normalize(v any) (any, error) { return normalizeAt(v, 0) }

// normalizeAt normalizes v, which is inside depth objects, arrays or
// pointers.
func normalizeAt(v any, depth int) (any, error) {
	switch x := v.(type) {
	case nil, string, bool, int64, uint64, float64:
		return v, nil
	case json.Number:
		return exactNumber(x), nil
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Map, reflect.Slice, reflect.Array, reflect.Pointer, reflect.Interface, reflect.Struct:
		if depth == maxNesting {
			return nil, fmt.Errorf("geodesy: invalid PROJJSON: nested deeper than %d levels", maxNesting)
		}
	}
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			n, err := normalizeAt(e, depth+1)
			if err != nil {
				return nil, err
			}
			out[k] = n
		}
		return out, nil
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			n, err := normalizeAt(e, depth+1)
			if err != nil {
				return nil, err
			}
			out[i] = n
		}
		return out, nil
	}
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int(), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		u := rv.Uint()
		if u <= math.MaxInt64 {
			return int64(u), nil
		}
		return u, nil
	case reflect.Float32, reflect.Float64:
		return rv.Float(), nil
	case reflect.String:
		return rv.String(), nil
	case reflect.Bool:
		return rv.Bool(), nil
	case reflect.Slice, reflect.Array:
		if rv.Kind() == reflect.Slice && rv.IsNil() {
			return []any{}, nil
		}
		out := make([]any, rv.Len())
		for i := range out {
			n, err := normalizeAt(rv.Index(i).Interface(), depth+1)
			if err != nil {
				return nil, err
			}
			out[i] = n
		}
		return out, nil
	case reflect.Map:
		if rv.Type().Key().Kind() != reflect.String {
			return nil, fmt.Errorf("geodesy: JSON object keys must be strings, got %s", rv.Type().Key())
		}
		out := make(map[string]any, rv.Len())
		it := rv.MapRange()
		for it.Next() {
			n, err := normalizeAt(it.Value().Interface(), depth+1)
			if err != nil {
				return nil, err
			}
			out[it.Key().String()] = n
		}
		return out, nil
	case reflect.Pointer, reflect.Interface:
		if rv.IsNil() {
			return nil, nil
		}
		return normalizeAt(rv.Elem().Interface(), depth+1)
	}
	// Anything else (structs, mostly) goes through encoding/json.
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("geodesy: %T is not a JSON value: %w", v, err)
	}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.UseNumber()
	var out any
	if err := dec.Decode(&out); err != nil {
		return nil, err
	}
	return normalizeAt(out, depth)
}

// normalizeObject normalizes a JSON object.
func normalizeObject(m map[string]any) (map[string]any, error) {
	if m == nil {
		return map[string]any{}, nil
	}
	n, err := normalize(m)
	if err != nil {
		return nil, err
	}
	return n.(map[string]any), nil
}

// exactNumber converts a json.Number as zarr-go does: integers to int64 (or
// uint64), integers beyond 64 bits stay json.Number, others to float64.
func exactNumber(n json.Number) any {
	s := n.String()
	if !strings.ContainsAny(s, ".eE") {
		if i, err := strconv.ParseInt(s, 10, 64); err == nil {
			return i
		}
		if u, err := strconv.ParseUint(s, 10, 64); err == nil {
			return u
		}
		return n
	}
	f, _ := n.Float64()
	return f
}

// toFloat returns a number as float64.
func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case int64:
		return float64(x), true
	case uint64:
		return float64(x), true
	case float64:
		return x, true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	}
	return 0, false
}

// decodeJSON decodes a JSON document with its numbers as json.Number, for
// normalize, and accepts Python's bare NaN and Infinity tokens as Python's
// json writes them.
func decodeJSON(doc []byte, v *any) error {
	dec := json.NewDecoder(strings.NewReader(string(doc)))
	dec.UseNumber()
	if err := dec.Decode(v); err != nil {
		fixed, ok := pythonNonFinite(doc)
		if !ok {
			return err
		}
		dec = json.NewDecoder(strings.NewReader(fixed))
		dec.UseNumber()
		if err := dec.Decode(v); err != nil {
			return err
		}
		*v = restoreNonFinite(*v)
	}
	return nil
}

// Python's json writes NaN and ±Infinity as bare tokens. pythonNonFinite
// replaces them, outside strings, with these sentinel strings, which
// restoreNonFinite turns into float64 values after decoding.
const (
	nanToken    = "\x00geodesy:NaN"
	infToken    = "\x00geodesy:Infinity"
	negInfToken = "\x00geodesy:-Infinity"
)

// The sentinels as JSON strings, their NUL written \u0000 (strconv.Quote
// writes \x00, which JSON refuses: issue #19).
var nanJSON, infJSON, negInfJSON = jsonString(nanToken), jsonString(infToken), jsonString(negInfToken)

// jsonString returns s as a JSON string.
func jsonString(s string) string {
	b, _ := json.Marshal(s) // a string always marshals
	return string(b)
}

func pythonNonFinite(doc []byte) (string, bool) {
	var b strings.Builder
	found, inString := false, false
	for i := 0; i < len(doc); i++ {
		c := doc[i]
		if inString {
			b.WriteByte(c)
			switch c {
			case '\\':
				if i+1 < len(doc) {
					i++
					b.WriteByte(doc[i])
				}
			case '"':
				inString = false
			}
			continue
		}
		rest := doc[i:] // string(doc[i:]) would copy the rest at every byte
		switch {
		case c == '"':
			inString = true
			b.WriteByte(c)
		case bytes.HasPrefix(rest, []byte("NaN")):
			b.WriteString(nanJSON)
			i += len("NaN") - 1
			found = true
		case bytes.HasPrefix(rest, []byte("-Infinity")):
			b.WriteString(negInfJSON)
			i += len("-Infinity") - 1
			found = true
		case bytes.HasPrefix(rest, []byte("Infinity")):
			b.WriteString(infJSON)
			i += len("Infinity") - 1
			found = true
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), found
}

func restoreNonFinite(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			x[k] = restoreNonFinite(e)
		}
	case []any:
		for i, e := range x {
			x[i] = restoreNonFinite(e)
		}
	case string:
		switch x {
		case nanToken:
			return math.NaN()
		case infToken:
			return math.Inf(1)
		case negInfToken:
			return math.Inf(-1)
		}
	}
	return v
}
