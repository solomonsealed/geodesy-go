package geodesy

import (
	"strings"
	"sync"
)

// DatumName returns the name PROJ reads a datum name in WKT1 as: names
// with underscores, as GDAL writes them, by their equivalent names in
// PROJ's database ("NAD83_National_Spatial_Reference_System_2011" as "NAD83
// (National Spatial Reference System 2011)"), for the datums this package
// knows. Others are returned as they are.
func DatumName(name string) string { return datumName(name, false) }

// datumName returns the name PROJ reads a datum name in WKT as. It looks
// ESRI's names up as aliases, in WKT it reads as ESRI's (esri), and names
// with underscores, as WKT1 spells them, by equivalent names and aliases,
// in its database; this package knows those of datumAliases, and keeps
// others as they are written.
func datumName(s string, esri bool) string {
	if name, ok := datumAliases[s]; ok && esri {
		return name
	}
	if !strings.Contains(s, "_") {
		return s
	}
	if name, ok := datumKeys()[datumKey(s)]; ok {
		return name
	}
	return s
}

var datumKeys = sync.OnceValue(func() map[string]string {
	m := make(map[string]string, 2*len(datumAliases))
	for alias, name := range datumAliases {
		m[datumKey(alias)] = name
		m[datumKey(name)] = name
	}
	return m
})

// datumKey is s without the case and the characters PROJ ignores in
// comparing names (Identifier::isEquivalentName).
func datumKey(s string) string {
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case strings.IndexByte(" _-/().&,", c) >= 0:
			continue
		case 'A' <= c && c <= 'Z':
			c += 'a' - 'A'
		}
		b = append(b, c)
	}
	return string(b)
}
