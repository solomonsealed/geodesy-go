package geodesy

import (
	"strconv"
	"strings"
	"testing"
)

// pythonNonFinite replaces Python's bare NaN and Infinity tokens outside
// strings, and nothing else, in a document that is not JSON.
func TestPythonNonFinite(t *testing.T) {
	doc := `{"s":"NaN \"Infinity\" -Infinity\\","a":[NaN,-Infinity,Infinity,1],"t":"\\"} x NaN`
	got, found := pythonNonFinite([]byte(doc))
	if !found {
		t.Fatalf("pythonNonFinite(%s) found no token", doc)
	}
	want := `{"s":"NaN \"Infinity\" -Infinity\\","a":[` + strconv.Quote(nanToken) + "," + strconv.Quote(negInfToken) + "," + strconv.Quote(infToken) + `,1],"t":"\\"} x ` + strconv.Quote(nanToken)
	if got != want {
		t.Errorf("pythonNonFinite(%s)\n got %s\nwant %s", doc, got, want)
	}
	if got, found := pythonNonFinite([]byte(`{"s":"NaN"} ` + strings.Repeat("x", 100))); found {
		t.Errorf("pythonNonFinite found a token only in a string: %s", got)
	}
}
