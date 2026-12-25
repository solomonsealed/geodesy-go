package geodesy

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// PROJJSON (https://proj.org/specifications/projjson.html).

// ParsePROJJSON parses a PROJJSON CRS definition. It refuses one whose
// objects and arrays nest deeper than 64 levels; PROJ writes 9 at most.
// It reads the bare NaN, Infinity and -Infinity that Python's json writes
// as float64 values, which CRSFromPROJJSON refuses where it reads them.
func ParsePROJJSON(doc []byte) (*CRS, error) {
	var v any
	if err := decodeJSON(doc, &v); err != nil {
		return nil, fmt.Errorf("geodesy: invalid PROJJSON: %w", err)
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("geodesy: invalid PROJJSON: not an object")
	}
	return CRSFromPROJJSON(m)
}

// CRSFromPROJJSON reads a decoded PROJJSON CRS definition. It refuses one
// whose objects, arrays and pointers nest deeper than 64 levels, and a
// number that is not finite (NaN, ±Inf, or 1e400 decoded) in a member it
// reads: an ellipsoid's, a prime meridian's, a unit's, a parameter's or an
// id's. One in a member it ignores, such as a bounding box, is ignored.
func CRSFromPROJJSON(m map[string]any) (*CRS, error) {
	m, err := normalizeObject(m)
	if err != nil {
		return nil, err
	}
	typ, _ := m["type"].(string)
	switch typ {
	case "BoundCRS":
		src, ok := m["source_crs"].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("geodesy: PROJJSON BoundCRS without source_crs")
		}
		return CRSFromPROJJSON(src)
	case "CompoundCRS":
		comps, _ := m["components"].([]any)
		var failed componentErrors
		for _, c := range comps {
			cm, ok := c.(map[string]any)
			if !ok {
				continue
			}
			crs, err := CRSFromPROJJSON(cm)
			if err != nil {
				failed.add(err)
				continue
			}
			for _, v := range comps {
				if vm, ok := v.(map[string]any); ok && crs.VerticalDatum == "" && crs.vunit == 0 {
					if crs.VerticalDatum, crs.vunit, err = projjsonVertical(vm); err != nil {
						return nil, err
					}
				}
			}
			return crs, nil
		}
		return nil, failed.err()
	case "GeographicCRS", "GeodeticCRS":
		if cs, ok := m["coordinate_system"].(map[string]any); ok {
			if sub, _ := cs["subtype"].(string); sub != "" && sub != "ellipsoidal" {
				return nil, fmt.Errorf("%w: geodetic CRS with a %s coordinate system", ErrUnsupported, sub)
			}
			u, err := csUnit(cs, "angular")
			if err != nil {
				return nil, err
			}
			if u != 0 && !isDegree(u) {
				return nil, fmt.Errorf("%w: geographic CRS in units of %v radians", ErrUnsupported, u)
			}
		}
		if err := projjsonGreenwich(m); err != nil {
			return nil, err
		}
		ell, rf, err := projjsonEllipsoid(m)
		if err != nil {
			return nil, err
		}
		c, err := newCRS("longlat", ell, rf, nil, nil, 1)
		if err != nil {
			return nil, err
		}
		return projjsonNamed(c, m)
	case "ProjectedCRS", "DerivedProjectedCRS":
		base, ok := m["base_crs"].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("geodesy: PROJJSON ProjectedCRS without base_crs")
		}
		if err := projjsonGreenwich(base); err != nil {
			return nil, err
		}
		ell, rf, err := projjsonEllipsoid(base)
		if err != nil {
			return nil, err
		}
		conv, ok := m["conversion"].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("geodesy: PROJJSON ProjectedCRS without conversion")
		}
		code, name, err := projjsonMethod(conv)
		if err != nil {
			return nil, err
		}
		meth := findMethod(code, name)
		if meth == nil {
			return nil, fmt.Errorf("%w: conversion method %q", ErrUnsupported, name)
		}
		linear := 1.0
		if cs, ok := m["coordinate_system"].(map[string]any); ok {
			u, err := csUnit(cs, "linear")
			if err != nil {
				return nil, err
			}
			if u != 0 {
				linear = u
			}
		}
		angular := degToRad
		if cs, ok := base["coordinate_system"].(map[string]any); ok {
			u, err := csUnit(cs, "angular")
			if err != nil {
				return nil, err
			}
			if u != 0 {
				angular = u
			}
		}
		values, err := projjsonParams(conv)
		if err != nil {
			return nil, err
		}
		proj, params, strs, err := projParamsOf(meth, values, angular, linear)
		if err != nil {
			return nil, err
		}
		c, err := newCRSWithAux(proj, ell, rf, params, strs, linear)
		if err != nil {
			return nil, err
		}
		return projjsonNamed(c, m)
	case "DerivedGeographicCRS":
		base, ok := m["base_crs"].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("geodesy: PROJJSON DerivedGeographicCRS without base_crs")
		}
		if err := projjsonGreenwich(base); err != nil {
			return nil, err
		}
		ell, rf, err := projjsonEllipsoid(base)
		if err != nil {
			return nil, err
		}
		conv, _ := m["conversion"].(map[string]any)
		_, name, err := projjsonMethod(conv)
		if err != nil {
			return nil, err
		}
		values, err := projjsonParams(conv)
		if err != nil {
			return nil, err
		}
		params, err := rotatedPoleParams(name, values)
		if err != nil {
			return nil, err
		}
		c, err := newCRS("ob_tran", ell, rf, params, map[string]string{"o_proj": "longlat"}, 1)
		if err != nil {
			return nil, err
		}
		return projjsonNamed(c, m)
	}
	return nil, otherKind(fmt.Sprintf("PROJJSON %q", typ))
}

func projjsonNamed(c *CRS, m map[string]any) (*CRS, error) {
	c.Name, _ = m["name"].(string)
	c.Datum = projjsonDatum(m)
	if id, ok := m["id"].(map[string]any); ok {
		auth, _ := id["authority"].(string)
		switch code := id["code"].(type) {
		case string:
			c.Code = auth + ":" + code
		default:
			if f, ok := toFloat(code); ok {
				if !finite(f) {
					return nil, fmt.Errorf("geodesy: invalid PROJJSON id %v", id)
				}
				c.Code = auth + ":" + strconv.FormatFloat(f, 'f', -1, 64)
			}
		}
	}
	return c, nil
}

// finite reports whether f is neither NaN nor infinite.
func finite(f float64) bool { return !math.IsNaN(f) && !math.IsInf(f, 0) }

// projjsonDatum returns the name of a CRS's datum or datum ensemble (its
// base CRS's, for a derived CRS).
func projjsonDatum(m map[string]any) string {
	for _, k := range []string{"datum", "datum_ensemble"} {
		if d, ok := m[k].(map[string]any); ok {
			name, _ := d["name"].(string)
			return name
		}
	}
	if base, ok := m["base_crs"].(map[string]any); ok {
		return projjsonDatum(base)
	}
	return ""
}

// projjsonVertical returns the datum name and the unit (metres) of a
// vertical CRS: "" and 0 for other CRSs.
func projjsonVertical(m map[string]any) (datum string, unit float64, err error) {
	switch m["type"] {
	case "BoundCRS":
		if src, ok := m["source_crs"].(map[string]any); ok {
			return projjsonVertical(src)
		}
	case "VerticalCRS":
		if cs, ok := m["coordinate_system"].(map[string]any); ok {
			// The horizontal coordinates do not depend on a unit of 0.
			if unit, err = csUnit(cs, "linear"); err != nil && !errors.Is(err, errZeroUnit) {
				return "", 0, err
			}
		}
		return projjsonDatum(m), unit, nil
	}
	return "", 0, nil
}

// projjsonEllipsoid reads the ellipsoid of a geographic or geodetic CRS.
func projjsonEllipsoid(crs map[string]any) (ellipsoidParams, float64, error) {
	datum, ok := crs["datum"].(map[string]any)
	if !ok {
		datum, ok = crs["datum_ensemble"].(map[string]any)
	}
	if !ok {
		return ellipsoidParams{}, 0, fmt.Errorf("geodesy: PROJJSON CRS without a datum")
	}
	e, ok := datum["ellipsoid"].(map[string]any)
	if !ok {
		return ellipsoidParams{}, 0, fmt.Errorf("geodesy: PROJJSON datum without an ellipsoid")
	}
	return ellipsoidOf(e)
}

// projjsonGreenwich refuses a geographic or geodetic CRS whose datum's
// prime meridian is not Greenwich (see wktGreenwich).
func projjsonGreenwich(crs map[string]any) error {
	for _, k := range []string{"datum", "datum_ensemble"} {
		d, _ := crs[k].(map[string]any)
		pm, ok := d["prime_meridian"].(map[string]any)
		if !ok {
			continue
		}
		lon := pm["longitude"]
		if v, ok := lon.(map[string]any); ok {
			lon = v["value"]
		}
		f, ok := toFloat(lon)
		if !ok || !finite(f) {
			return fmt.Errorf("geodesy: invalid PROJJSON prime meridian %v", pm)
		}
		if f != 0 {
			name, _ := pm["name"].(string)
			return fmt.Errorf("%w: prime meridian %q", ErrUnsupported, name)
		}
	}
	return nil
}

// ellipsoidOf reads a PROJJSON ellipsoid, with PROJ's precedence: a
// semi-major axis with a semi-minor axis or (else) an inverse flattening
// (0 for a sphere), or (else) a radius.
func ellipsoidOf(e map[string]any) (ellipsoidParams, float64, error) {
	if _, ok := e["semi_major_axis"]; ok {
		a, ok := projjsonLength(e["semi_major_axis"])
		if !ok || a <= 0 || !finite(a) {
			return ellipsoidParams{}, 0, fmt.Errorf("geodesy: invalid semi-major axis %v", e["semi_major_axis"])
		}
		if _, ok := e["semi_minor_axis"]; ok {
			b, ok := projjsonLength(e["semi_minor_axis"])
			if !ok || b <= 0 || !finite(b) {
				return ellipsoidParams{}, 0, fmt.Errorf("geodesy: invalid semi-minor axis %v", e["semi_minor_axis"])
			}
			ell, inv, ok := ellipsoidFromDef(a, 0, 0, b)
			if !ok {
				return ellipsoidParams{}, 0, fmt.Errorf("geodesy: invalid semi-minor axis %v", e["semi_minor_axis"])
			}
			return ell, inv, nil
		}
		if _, ok := e["inverse_flattening"]; ok {
			rf, ok := toFloat(e["inverse_flattening"])
			if !ok || rf < 0 || !finite(rf) {
				return ellipsoidParams{}, 0, fmt.Errorf("geodesy: invalid inverse flattening %v", e["inverse_flattening"])
			}
			ell, inv, ok := ellipsoidFromDef(a, rf, 0, 0)
			if !ok {
				return ellipsoidParams{}, 0, fmt.Errorf("geodesy: invalid inverse flattening %v", e["inverse_flattening"])
			}
			return ell, inv, nil
		}
		return ellipsoidParams{}, 0, fmt.Errorf("geodesy: missing semi_minor_axis or inverse_flattening")
	}
	if _, ok := e["radius"]; ok {
		r, ok := projjsonLength(e["radius"])
		if !ok || r <= 0 || !finite(r) {
			return ellipsoidParams{}, 0, fmt.Errorf("geodesy: invalid radius %v", e["radius"])
		}
		return newEllipsoidParams(r, 0), 0, nil
	}
	return ellipsoidParams{}, 0, fmt.Errorf("geodesy: missing semi_major_axis or radius")
}

// projjsonLength reads a length in metres: a number, or {"value", "unit"}.
// It returns false for a unit whose conversion factor is not finite.
func projjsonLength(v any) (float64, bool) {
	if f, ok := toFloat(v); ok {
		return f, true
	}
	m, ok := v.(map[string]any)
	if !ok {
		return 0, false
	}
	f, ok := toFloat(m["value"])
	if !ok {
		return 0, false
	}
	u, err := unitFactor(m["unit"])
	if err != nil {
		return 0, false
	}
	if u != 0 {
		f *= u
	}
	return f, true
}

// errZeroUnit is wrapped by unitFactor's error for a conversion factor of 0.
var errZeroUnit = errors.New("a conversion factor of 0")

// unitFactor returns the conversion factor of a PROJJSON unit (to metres
// or radians), 0 if unknown. It refuses one that is not finite, and one of
// 0, which converts nothing.
func unitFactor(u any) (float64, error) {
	switch x := u.(type) {
	case string:
		switch strings.ToLower(x) {
		case "metre", "meter", "m":
			return 1, nil
		case "degree", "deg":
			return degToRad, nil
		case "radian":
			return 1, nil
		case "us survey foot":
			return 1200 / 3937.0, nil
		case "foot":
			return 0.3048, nil
		case "unity":
			return 1, nil
		}
	case map[string]any:
		if f, ok := toFloat(x["conversion_factor"]); ok {
			if !finite(f) {
				return 0, fmt.Errorf("geodesy: invalid PROJJSON unit %v", x)
			}
			if f == 0 {
				return 0, fmt.Errorf("geodesy: invalid PROJJSON unit %v: %w", x, errZeroUnit)
			}
			return f, nil
		}
	}
	return 0, nil
}

// csUnit returns the unit of a coordinate system's axes.
func csUnit(cs map[string]any, kind string) (float64, error) {
	axes, _ := cs["axis"].([]any)
	for _, a := range axes {
		ax, ok := a.(map[string]any)
		if !ok {
			continue
		}
		f, err := unitFactor(ax["unit"])
		if err != nil {
			return 0, err
		}
		if f != 0 {
			return f, nil
		}
		if ax["unit"] == nil {
			if kind == "linear" {
				return 1, nil
			}
			return degToRad, nil
		}
	}
	return 0, nil
}

func projjsonMethod(conv map[string]any) (int, string, error) {
	m, _ := conv["method"].(map[string]any)
	name, _ := m["name"].(string)
	code, err := projjsonID(m)
	return code, name, err
}

// projjsonID returns an EPSG id of an object, 0 if none.
func projjsonID(m map[string]any) (int, error) {
	ids := []any{m["id"]}
	if l, ok := m["ids"].([]any); ok {
		ids = l
	}
	for _, i := range ids {
		id, ok := i.(map[string]any)
		if !ok || id["authority"] != "EPSG" {
			continue
		}
		switch c := id["code"].(type) {
		case string:
			n, _ := strconv.Atoi(c)
			return n, nil
		default:
			if f, ok := toFloat(c); ok {
				if !finite(f) {
					return 0, fmt.Errorf("geodesy: invalid PROJJSON id %v", id)
				}
				return int(f), nil
			}
		}
	}
	return 0, nil
}

func projjsonParams(conv map[string]any) ([]paramValue, error) {
	ps, _ := conv["parameters"].([]any)
	var out []paramValue
	for _, p := range ps {
		pm, ok := p.(map[string]any)
		if !ok {
			continue
		}
		v, ok := toFloat(pm["value"])
		if !ok {
			continue
		}
		name, _ := pm["name"].(string)
		if !finite(v) {
			return nil, fmt.Errorf("geodesy: invalid PROJJSON parameter %q value %v", name, v)
		}
		code, err := projjsonID(pm)
		if err != nil {
			return nil, err
		}
		// A value of 0 is 0 in any unit (see wkt2Params).
		unit, err := unitFactor(pm["unit"])
		if err != nil && !(v == 0 && errors.Is(err, errZeroUnit)) {
			return nil, err
		}
		pv := paramValue{name: name, value: v, code: code, unit: unit}
		if pm["unit"] == nil {
			pv.unit = 0
		}
		out = append(out, pv)
	}
	return out, nil
}
