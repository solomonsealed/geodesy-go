package geodesy

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// builtinMeta reads testdata/crs_meta.json.gz: for every built-in code, the
// WKT GDAL writes for its CRS and the grid mapping attributes rioxarray's
// write_crs gives it (consistency/gen_crs_meta.py).
func builtinMeta(t *testing.T) map[string]struct {
	WKT   string  `json:"wkt"`
	Attrs [][]any `json:"attrs"`
} {
	t.Helper()
	f, err := os.Open("testdata/crs_meta.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]struct {
		WKT   string  `json:"wkt"`
		Attrs [][]any `json:"attrs"`
	}
	if err := json.NewDecoder(zr).Decode(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

// Every built-in code's datum, from its code and from the WKT GDAL writes
// for it, is the one pyproj gives the grid mapping rioxarray writes for it
// (crs_meta.json.gz's horizontal_datum_name, which omits " ensemble").
func TestBuiltinCRSDatums(t *testing.T) {
	metas := builtinMeta(t)
	for _, code := range KnownCodes() {
		c, err := CRSFromCode(code)
		if err != nil {
			t.Fatal(err)
		}
		meta, ok := metas[strings.ToUpper(code)]
		if !ok {
			t.Fatalf("%s: no metadata", code)
		}
		w, err := ParseWKT(meta.WKT)
		if err != nil {
			t.Fatalf("%s: %v", code, err)
		}
		if w.Code != code && code[:4] == "EPSG" {
			continue // deprecated: GDAL wrote its replacement (EPSG:2163 as EPSG:9311)
		}
		want := strings.TrimSuffix(c.Datum, " ensemble")
		var d any
		var hasDatum bool
		for _, kv := range meta.Attrs {
			if k, _ := kv[0].(string); k == "horizontal_datum_name" {
				d, hasDatum = kv[1], true
			}
		}
		if hasDatum && d != want || c.Datum == "" {
			t.Errorf("%s: datum %q, pyproj %v", code, c.Datum, d)
		}
		if w.Datum != want {
			t.Errorf("%s: datum %q from its WKT, want %q", code, w.Datum, want)
		}
		if c.Builtin() != code {
			t.Errorf("%s: Builtin %q", code, c.Builtin())
		}
	}
}

func TestDatumKey(t *testing.T) {
	for _, tc := range [][2]string{
		{"NAD83_National_Spatial_Reference_System_2011", "NAD83 (National Spatial Reference System 2011)"},
		{"Potsdam_Datum_83", "Potsdam Datum/83"},
		{"north_american_datum_1983", "North American Datum 1983"},
	} {
		if datumKey(tc[0]) != datumKey(tc[1]) {
			t.Errorf("%q and %q differ: %q, %q", tc[0], tc[1], datumKey(tc[0]), datumKey(tc[1]))
		}
	}
}
