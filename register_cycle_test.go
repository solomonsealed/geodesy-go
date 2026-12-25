package geodesy

import (
	"errors"
	"strings"
	"testing"
)

// A code that RegisterCRS maps to itself, or to a code that leads back to
// it, is an error. It used to recurse until the stack was full, which ends
// the process.
func TestRegisterCRSCycle(t *testing.T) {
	RegisterCRS("CYCLE:SELF", "cycle:self")
	RegisterCRS("CYCLE:A", "CYCLE:B")
	RegisterCRS("CYCLE:B", " cycle:a ")
	RegisterCRS("CYCLE:INTO", "CYCLE:A")
	parsers := map[string]func(string) (*CRS, error){"ParseCRS": ParseCRS, "CRSFromCode": CRSFromCode}
	for code, want := range map[string]string{
		"CYCLE:SELF": "CYCLE:SELF is registered as itself: CYCLE:SELF as CYCLE:SELF",
		"cycle:self": "CYCLE:SELF is registered as itself: CYCLE:SELF as CYCLE:SELF",
		"CYCLE:A":    "CYCLE:A is registered as itself: CYCLE:A as CYCLE:B as CYCLE:A",
		"CYCLE:B":    "CYCLE:B is registered as itself: CYCLE:B as CYCLE:A as CYCLE:B",
		"CYCLE:INTO": "CYCLE:A is registered as itself: CYCLE:INTO as CYCLE:A as CYCLE:B as CYCLE:A",
	} {
		for name, parse := range parsers {
			c, err := parse(code)
			if c != nil || err == nil || errors.Is(err, ErrUnsupported) || !strings.Contains(err.Error(), want) {
				t.Errorf("%s(%q) = %v, %v; want an error with %q", name, code, c, err, want)
			}
		}
	}

	// A code registered as another code still resolves, under its own code.
	RegisterCRS("CYCLE:UTM33", "EPSG:32633")
	RegisterCRS("CYCLE:ALIAS", "cycle:utm33")
	for _, code := range []string{"CYCLE:UTM33", "CYCLE:ALIAS"} {
		for name, parse := range parsers {
			c, err := parse(code)
			if err != nil {
				t.Errorf("%s(%q): %v", name, code, err)
				continue
			}
			if c.Code != code || c.Name != "WGS 84 / UTM zone 33N" || c.Builtin() != "EPSG:32633" {
				t.Errorf("%s(%q): code %q, name %q, built in as %q", name, code, c.Code, c.Name, c.Builtin())
			}
		}
	}
}
