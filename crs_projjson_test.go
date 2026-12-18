package geodesy_test

import (
	"runtime"
	"strings"
	"testing"

	geo "github.com/solomonsealed/geodesy-go"
)

// A document that is not JSON goes through the scan for Python's NaN and
// Infinity tokens, which copied the rest of the document at every byte
// (issue #7): 200 kB of it took 3.2 s and allocated about 20 GB. The work
// is now linear in the document's size, so the allocation is held to a
// small multiple of it, here 32 bytes a byte of input.
func TestParsePROJJSONInvalidLinear(t *testing.T) {
	for _, doc := range []string{
		"{" + strings.Repeat("x", 50_000),
		`{"a":` + strings.Repeat(`"\"",NaN,`, 5_000),
	} {
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		_, err := geo.ParseCRS(doc)
		runtime.ReadMemStats(&after)
		if err == nil || !strings.HasPrefix(err.Error(), "geodesy: invalid PROJJSON: ") {
			t.Errorf("ParseCRS(%.20q...) = %v, want invalid PROJJSON", doc, err)
		}
		if n := after.TotalAlloc - before.TotalAlloc; n > 32*uint64(len(doc)) {
			t.Errorf("ParseCRS of %d bytes of invalid PROJJSON allocated %d bytes, more than 32 a byte", len(doc), n)
		}
	}
}
