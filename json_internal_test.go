package geodesy

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

// pythonNonFinite replaces Python's bare NaN and Infinity tokens outside
// strings, and nothing else, in a document that is not JSON. The
// placeholders are JSON strings: their NUL is \u0000, not strconv.Quote's
// \x00, which JSON refuses (issue #19).
func TestPythonNonFinite(t *testing.T) {
	doc := `{"s":"NaN \"Infinity\" -Infinity\\","a":[NaN,-Infinity,Infinity,1],"t":"\\"} x NaN`
	got, found := pythonNonFinite([]byte(doc))
	if !found {
		t.Fatalf("pythonNonFinite(%s) found no token", doc)
	}
	want := `{"s":"NaN \"Infinity\" -Infinity\\","a":["\u0000geodesy:NaN","\u0000geodesy:-Infinity","\u0000geodesy:Infinity",1],"t":"\\"} x "\u0000geodesy:NaN"`
	if got != want {
		t.Errorf("pythonNonFinite(%s)\n got %s\nwant %s", doc, got, want)
	}
	if got, found := pythonNonFinite([]byte(`{"s":"NaN"} ` + strings.Repeat("x", 100))); found {
		t.Errorf("pythonNonFinite found a token only in a string: %s", got)
	}
}

// decodeJSON decodes each of Python's tokens to its float, and leaves the
// tokens in strings as they are.
func TestDecodeJSONNonFinite(t *testing.T) {
	doc := `{"s":"NaN \"Infinity\" -Infinity\\","a":[NaN,Infinity,-Infinity,1],"o":{"NaN":-Infinity}}`
	var v any
	if err := decodeJSON([]byte(doc), &v); err != nil {
		t.Fatalf("decodeJSON(%s): %v", doc, err)
	}
	m := v.(map[string]any)
	if s := m["s"]; s != `NaN "Infinity" -Infinity\` {
		t.Errorf("decodeJSON(%s): s = %#v", doc, s)
	}
	a, _ := m["a"].([]any)
	if len(a) != 4 {
		t.Fatalf("decodeJSON(%s): a = %#v", doc, m["a"])
	}
	if f, ok := a[0].(float64); !ok || !math.IsNaN(f) {
		t.Errorf("decodeJSON(%s): a[0] = %#v, want NaN", doc, a[0])
	}
	if a[1] != math.Inf(1) || a[2] != math.Inf(-1) || a[3] != json.Number("1") {
		t.Errorf("decodeJSON(%s): a[1:] = %#v, want +Inf, -Inf, 1", doc, a[1:])
	}
	if o, _ := m["o"].(map[string]any); o["NaN"] != math.Inf(-1) {
		t.Errorf("decodeJSON(%s): o = %#v", doc, m["o"])
	}
}
