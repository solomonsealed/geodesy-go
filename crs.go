package geodesy

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// A CRS is a coordinate reference system: geographic (longitude and
// latitude), or projected with one of the projections this package
// implements (the PROJ projections tmerc, utm, lcc, merc, webmerc, stere,
// ups, sterea, aea, laea, geos, sinu, cea and eqc), or rotated
// longitude and latitude (PROJ's ob_tran).
//
// Coordinates go from the CRS's own geographic coordinates: longitude and
// latitude in degrees on its ellipsoid, relative to its prime meridian.
// Datum shifts (from WGS 84, say) are not applied, except by a
// Transformer: between WGS 84, NAD83 and ETRS89 they are a few metres at
// most, but they can reach some hundred metres for older datums.
type CRS struct {
	// Name is the CRS's name, if its definition gives one.
	Name string
	// Code is its authority code ("EPSG:32633"), if known.
	Code string
	// Datum is the name of its datum (geodetic reference frame) or datum
	// ensemble, as PROJ names it: "World Geodetic System 1984 ensemble"
	// for EPSG:4326, and "NAD83 (National Spatial Reference System 2011)"
	// for NAD83(2011) whether its definition is a code, WKT2, PROJJSON or
	// WKT1, which spells it "NAD83_National_Spatial_Reference_System_2011"
	// (GDAL) or "D_NAD_1983_2011" (ESRI). It is empty if the definition
	// names none (a PROJ string with +ellps and no +datum, say).
	Datum string
	// VerticalDatum is the name of the vertical datum of a compound CRS
	// ("North American Vertical Datum 1988" for NAVD88 heights), as PROJ
	// names it, if the definition has one.
	VerticalDatum string

	ell      ellipsoidParams
	rf       float64 // inverse flattening as defined (0: sphere)
	projName string  // PROJ projection: "longlat" for geographic CRSs
	params   map[string]float64
	strs     map[string]string
	toMeter  float64
	vunit    float64 // metres per unit of a compound CRS's heights, 0 if not given
	over     bool

	pp       *projParams
	proj     projection
	rot      *obTran
	err      error  // why the projection cannot be set up
	fromCode string // the built-in code it was made from, if so
}

// ErrUnsupported is wrapped by errors for definitions and operations this
// package does not implement: a projection, datum or unit it does not
// know, or a datum shift between datums it has no transformation for.
var ErrUnsupported = errors.New("geodesy: unsupported")

// ErrOutsideDomain is wrapped by errors for coordinates a projection
// cannot transform, and for points a vertical grid does not cover.
var ErrOutsideDomain = errors.New("geodesy: coordinate outside the projection domain")

// A domainError is the ErrOutsideDomain of one point. It is not formatted until
// someone reads it: some data has many such points, the corners of a satellite's
// image say, and most callers only test their errors with errors.Is.
type domainError struct {
	x, y   float64
	format string // the message about the point: "(%v, %v) is outside the vertical grid"
}

func (e *domainError) Error() string {
	return fmt.Sprintf("%v: "+e.format, ErrOutsideDomain, e.x, e.y)
}

func (e *domainError) Unwrap() error { return ErrOutsideDomain }

// ErrInvalidProjection is wrapped by the errors of a CRS whose projection
// parameters PROJ would not project with (UTM on a sphere, say): as with
// PROJ, the CRS reads, but transformations fail.
var ErrInvalidProjection = errors.New("geodesy: invalid projection parameters")

// Err returns the error the CRS's transformations fail with, if its
// projection parameters are invalid (see ErrInvalidProjection).
func (c *CRS) Err() error { return c.err }

// IsGeographic reports whether the CRS is geographic (not projected, and
// not rotated).
func (c *CRS) IsGeographic() bool { return c.projName == "longlat" }

// IsRotated reports whether the CRS is a rotated-pole longitude and
// latitude, whose coordinates are degrees too.
func (c *CRS) IsRotated() bool { return c.projName == "ob_tran" }

// Ellipsoid returns the semi-major axis (metres) and inverse flattening (0
// for a sphere) of the CRS's ellipsoid.
func (c *CRS) Ellipsoid() (a, rf float64) { return c.ell.a, c.rf }

// Units returns the size of the CRS's linear unit in metres (1 for
// geographic CRSs, whose unit is the degree).
func (c *CRS) Units() float64 { return c.toMeter }

// VerticalUnits returns the size in metres of the unit of a compound CRS's
// heights, as its WKT or PROJJSON gives it for its vertical CRS: 0 if the
// definition has no vertical CRS, or gives it no unit or one of 0.
func (c *CRS) VerticalUnits() float64 { return c.vunit }

// Geographic returns the geographic CRS of the CRS: longitude and
// latitude in degrees on its ellipsoid, with its Datum, and no name or
// code. A geographic CRS returns a copy of itself without its name and
// code.
func (c *CRS) Geographic() *CRS {
	return &CRS{Datum: c.Datum, ell: c.ell, rf: c.rf, projName: "longlat", params: map[string]float64{}, strs: map[string]string{}, toMeter: 1}
}

// Builtin returns the code of the built-in definition CRSFromCode made the
// CRS from ("EPSG:32633"), or "" if it was parsed, registered with
// RegisterCRS, or made otherwise. Code, by contrast, also holds codes a
// definition names.
func (c *CRS) Builtin() string { return c.fromCode }

// Projection returns the PROJ name of the CRS's projection ("longlat" for
// geographic CRSs) and its parameters in degrees and metres.
func (c *CRS) Projection() (string, map[string]float64) {
	out := map[string]float64{}
	for k, v := range c.params {
		out[k] = v
	}
	return c.projName, out
}

// String returns the CRS as a PROJ string, without its Datum. ParseProjString
// reads the same projection in it, but for two scale factors that no PROJ string
// gives a CRS: one above 1 for +proj=cea, from the EXTENSION["PROJ4"] of WKT1, and
// one below 0 for +proj=tmerc, from WKT or PROJJSON. Those read with Err() set.
func (c *CRS) String() string {
	var b strings.Builder
	b.WriteString("+proj=" + c.projName)
	keys := make([]string, 0, len(c.params)+len(c.strs))
	for k := range c.params {
		keys = append(keys, k)
	}
	for k := range c.strs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if s, ok := c.strs[k]; ok {
			fmt.Fprintf(&b, " +%s=%s", k, s)
		} else if k == "south" {
			b.WriteString(" +south")
		} else {
			fmt.Fprintf(&b, " +%s=%s", k, strconv.FormatFloat(c.params[k], 'g', -1, 64))
		}
	}
	fmt.Fprintf(&b, " +a=%s", strconv.FormatFloat(c.ell.a, 'g', -1, 64))
	if c.rf != 0 {
		fmt.Fprintf(&b, " +rf=%s", strconv.FormatFloat(c.rf, 'g', -1, 64))
	} else if c.ell.es != 0 {
		fmt.Fprintf(&b, " +es=%s", strconv.FormatFloat(c.ell.es, 'g', -1, 64))
	}
	if c.toMeter != 1 && !c.IsGeographic() {
		fmt.Fprintf(&b, " +to_meter=%s", strconv.FormatFloat(c.toMeter, 'g', -1, 64))
	}
	if c.over {
		b.WriteString(" +over")
	}
	return b.String()
}

// newCRS sets up a CRS from PROJ parameters (angles in degrees, lengths
// in metres) on the ellipsoid ell.
func newCRS(projName string, ell ellipsoidParams, rf float64, params map[string]float64, strs map[string]string, toMeter float64) (*CRS, error) {
	return setupCRS(projName, ell, rf, params, strs, toMeter, false)
}

// setupCRS is newCRS, which with mirrored also projects with a scale factor
// below 0 (see newCRSWithAux).
func setupCRS(projName string, ell ellipsoidParams, rf float64, params map[string]float64, strs map[string]string, toMeter float64, mirrored bool) (*CRS, error) {
	if toMeter == 0 {
		toMeter = 1
	}
	c := &CRS{ell: ell, rf: rf, projName: projName, params: params, strs: strs, toMeter: toMeter}
	if c.params == nil {
		c.params = map[string]float64{}
	}
	if c.strs == nil {
		c.strs = map[string]string{}
	}
	_, c.over = c.params["over"]
	// PROJ checks the scale factor as it is given, before the projection
	// is set up, so also where the projection takes no scale factor or
	// sets its own: "Invalid value for k/k_0: it should be > 0".
	k0 := scaleFactor(c.params)
	if !(k0 > 0 || mirrored && k0 < 0) {
		c.err = fmt.Errorf("%w: geodesy: %s: k_0 should be > 0", ErrInvalidProjection, projName)
	}
	if projName == "longlat" || projName == "latlong" || projName == "lonlat" || projName == "latlon" {
		c.projName = "longlat"
		c.toMeter = 1
		return c, nil
	}
	pp := &projParams{ell: ell, p: c.params, s: c.strs, k0: k0}
	pp.phi0 = pp.rad("lat_0")
	pp.lam0 = pp.rad("lon_0")
	pp.x0, pp.y0 = c.params["x_0"], c.params["y_0"]
	c.pp = pp
	if projName == "ob_tran" {
		rot, err := newObTran(pp)
		if err != nil {
			return nil, err
		}
		c.rot = rot
		c.toMeter = 1
		return c, nil
	}
	p, err := newProjection(projName, pp)
	switch {
	case errors.Is(err, ErrUnsupported):
		return nil, err
	case err != nil && c.err == nil:
		c.err = fmt.Errorf("%w: %v", ErrInvalidProjection, err)
	}
	c.proj = p
	return c, nil
}

// scaleFactor returns the scale factor of PROJ parameters: +k_0, or else +k.
func scaleFactor(p map[string]float64) float64 {
	if k, ok := p["k_0"]; ok {
		return k
	}
	if k, ok := p["k"]; ok {
		return k
	}
	return 1
}

const radToDeg = 1 / degToRad

// Forward transforms the CRS's geographic coordinates (degrees) to its
// coordinates: projected coordinates in its linear unit, or rotated
// longitude and latitude in degrees. Geographic CRSs return them as they
// are.
func (c *CRS) Forward(lon, lat float64) (float64, float64, error) {
	if c.err != nil {
		return 0, 0, c.err
	}
	if c.IsGeographic() {
		return lon, lat, nil
	}
	lam, phi := lon*degToRad, lat*degToRad
	if math.Abs(phi)-halfPi > 1e-12 || lam > 10 || lam < -10 || math.IsNaN(lam) || math.IsNaN(phi) {
		return 0, 0, &domainError{lon, lat, "(%v, %v)"}
	}
	phi = math.Max(-halfPi, math.Min(halfPi, phi))
	if !c.over {
		lam = adjlon(lam)
	}
	lam -= c.pp.lam0
	if !c.over {
		lam = adjlon(lam)
	}
	if c.rot != nil {
		x, y, _ := c.rot.fwd(lam, phi)
		return x * radToDeg, y * radToDeg, nil
	}
	x, y, ok := c.proj.fwd(lam, phi)
	if !ok || math.IsInf(x, 0) || math.IsInf(y, 0) || math.IsNaN(x) || math.IsNaN(y) {
		return 0, 0, &domainError{lon, lat, "(%v, %v)"}
	}
	fr := 1 / c.toMeter
	x *= c.ell.a
	y *= c.ell.a
	return fr * (x + c.pp.x0), fr * (y + c.pp.y0), nil
}

// Inverse transforms the CRS's coordinates to its geographic coordinates
// (degrees). Infinite coordinates, which PROJ gives a point that it could not
// transform, wrap ErrOutsideDomain. Geographic CRSs return them as they are.
func (c *CRS) Inverse(x, y float64) (float64, float64, error) {
	if c.err != nil {
		return 0, 0, c.err
	}
	if c.IsGeographic() {
		return x, y, nil
	}
	if math.IsInf(x, 0) || math.IsInf(y, 0) { // where many formulas have a limit, a pole say
		return 0, 0, &domainError{x, y, "(%v, %v)"}
	}
	var lam, phi float64
	if c.rot != nil {
		lam, phi, _ = c.rot.inv(x*degToRad, y*degToRad)
	} else {
		x = c.toMeter*x - c.pp.x0
		y = c.toMeter*y - c.pp.y0
		ra := 1 / c.ell.a
		var ok bool
		lam, phi, ok = c.proj.inv(x*ra, y*ra)
		if !ok || math.IsNaN(lam) || math.IsNaN(phi) || math.IsInf(lam, 0) {
			return 0, 0, &domainError{x, y, "(%v, %v)"}
		}
	}
	lam += c.pp.lam0
	if !c.over {
		lam = adjlon(lam)
	}
	return lam * radToDeg, phi * radToDeg, nil
}

// ---------------------------------------------------------------------------
// PROJ strings.

// The ellipsoids of PROJ's ellps.cpp: a, and rf or b.
var namedEllipsoids = map[string][3]float64{ // a, rf, b
	"MERIT": {6378137.0, 298.257, 0}, "SGS85": {6378136.0, 298.257, 0},
	"GRS80": {6378137.0, 298.257222101, 0}, "IAU76": {6378140.0, 298.257, 0},
	"airy": {6377563.396, 299.3249646, 0}, "APL4.9": {6378137.0, 298.25, 0},
	"NWL9D": {6378145.0, 298.25, 0}, "mod_airy": {6377340.189, 0, 6356034.446},
	"andrae": {6377104.43, 300.0, 0}, "danish": {6377019.2563, 300.0, 0},
	"aust_SA": {6378160.0, 298.25, 0}, "GRS67": {6378160.0, 298.2471674270, 0},
	"GSK2011": {6378136.5, 298.2564151, 0}, "bessel": {6377397.155, 299.1528128, 0},
	"bess_nam": {6377483.865, 299.1528128, 0}, "clrk66": {6378206.4, 0, 6356583.8},
	"clrk80": {6378249.145, 293.4663, 0}, "clrk80ign": {6378249.2, 293.4660212936269, 0},
	"CPM": {6375738.7, 334.29, 0}, "delmbr": {6376428., 311.5, 0},
	"engelis": {6378136.05, 298.2566, 0}, "evrst30": {6377276.345, 300.8017, 0},
	"evrst48": {6377304.063, 300.8017, 0}, "evrst56": {6377301.243, 300.8017, 0},
	"evrst69": {6377295.664, 300.8017, 0}, "evrstSS": {6377298.556, 300.8017, 0},
	"fschr60": {6378166., 298.3, 0}, "fschr60m": {6378155., 298.3, 0},
	"fschr68": {6378150., 298.3, 0}, "helmert": {6378200., 298.3, 0},
	"hough": {6378270.0, 297., 0}, "intl": {6378388.0, 297., 0},
	"krass": {6378245.0, 298.3, 0}, "kaula": {6378163., 298.24, 0},
	"lerch": {6378139., 298.257, 0}, "mprts": {6397300., 191., 0},
	"new_intl": {6378157.5, 0, 6356772.2}, "plessis": {6376523., 0, 6355863.},
	"PZ90": {6378136.0, 298.25784, 0}, "SEasia": {6378155.0, 0, 6356773.3205},
	"walbeck": {6376896.0, 0, 6355834.8467}, "WGS60": {6378165.0, 298.3, 0},
	"WGS66": {6378145.0, 298.25, 0}, "WGS72": {6378135.0, 298.26, 0},
	"WGS84": {6378137.0, 298.257223563, 0}, "sphere": {6370997.0, 0, 6370997.0},
}

// The datums of PROJ's datums.cpp: their ellipsoid, and the name PROJ
// gives them.
var projDatums = map[string][2]string{
	"WGS84": {"WGS84", "World Geodetic System 1984"}, "GGRS87": {"GRS80", "Greek Geodetic Reference System 1987"},
	"NAD83": {"GRS80", "North American Datum 1983"}, "NAD27": {"clrk66", "North American Datum 1927"},
	"potsdam": {"bessel", "Deutsches Hauptdreiecksnetz"}, "carthage": {"clrk80ign", "Carthage"},
	"hermannskogel": {"bessel", "Militar-Geographische Institut"}, "ire65": {"mod_airy", "TM65"},
	"nzgd49": {"intl", "New Zealand Geodetic Datum 1949"}, "OSGB36": {"airy", "OSGB 1936"},
}

// The linear units of PROJ's units.cpp, in metres.
var linearUnits = map[string]float64{
	"km": 1000.0, "m": 1.0, "dm": 0.1, "cm": 0.01, "mm": 0.001, "kmi": 1852.0,
	"in": 0.0254, "ft": 0.3048, "yd": 0.9144, "mi": 1609.344, "fath": 1.8288,
	"ch": 20.1168, "link": 0.201168, "us-in": 100 / 3937.0, "us-ft": 1200 / 3937.0,
	"us-yd": 3600 / 3937.0, "us-ch": 79200 / 3937.0, "us-mi": 6336000 / 3937.0,
	"ind-yd": 0.91439523, "ind-ft": 0.30479841, "ind-ch": 20.11669506,
}

// NamedEllipsoid returns an ellipsoid of PROJ's ellps.cpp by its +ellps
// name ("GRS80", "WGS84", "clrk66"): its semi-major axis a (metres), and
// either its inverse flattening rf or its semi-minor axis b (metres), the
// other 0, as PROJ defines it.
func NamedEllipsoid(name string) (a, rf, b float64, ok bool) {
	e, ok := namedEllipsoids[name]
	return e[0], e[1], e[2], ok
}

// ellipsoidFromDef builds PROJ's ellipsoid from a semi-major axis and one
// shape value: rf, f or b, as PROJ's ellps_shape does. A shape value of 0
// is one that was not given, and with none given the ellipsoid is a sphere.
// It reports whether the ellipsoid is one PROJ projects with: a semi-major
// axis above 0, and a flattening from 0 to below 1, which is an inverse
// flattening above 1 or a semi-minor axis above 0 and no longer than the
// semi-major one.
func ellipsoidFromDef(a, rf, f, b float64) (ell ellipsoidParams, invF float64, ok bool) {
	if !(a > 0) || math.IsInf(a, 1) {
		return ellipsoidParams{}, 0, false
	}
	flattening := func(f float64) bool { return f > 0 && f < 1 }
	switch {
	case rf != 0:
		return newEllipsoidParams(a, rf), rf, flattening(1 / rf)
	case f != 0:
		p := ellipsoidParams{a: a}
		p.es = 2*f - f*f
		return finishEllipsoid(p), 1 / f, flattening(f)
	case b != 0 && b != a:
		ff := (a - b) / a
		p := ellipsoidParams{a: a, es: 2*ff - ff*ff}
		return finishEllipsoid(p), 1 / ff, b > 0 && flattening(ff)
	}
	return newEllipsoidParams(a, 0), 0, true
}

func finishEllipsoid(p ellipsoidParams) ellipsoidParams {
	p.e = math.Sqrt(p.es)
	p.n = math.Pow(math.Tan(math.Asin(p.e)/2), 2)
	p.oneEs = 1 - p.es
	return p
}

// ParseProjString parses a PROJ string ("+proj=utm +zone=33
// +datum=WGS84"), for the projections this package implements. It reads the
// CRS that PROJ's cs2cs, projinfo and pyproj read in it. For a few strings,
// such as +proj=lcc with only +lat_1, that is not what proj and cct project
// with.
func ParseProjString(s string) (*CRS, error) {
	// PROJ sets up the projection first, and refuses the string if that fails.
	c, err := parseProjString(s, false)
	if err != nil || c.err != nil {
		return c, err
	}
	return parseProjString(s, true)
}

// parseProjString parses a PROJ string as the projection it describes, as proj
// and cct do, or with asCRS as the CRS that PROJ reads in it.
func parseProjString(s string, asCRS bool) (*CRS, error) {
	params := map[string]float64{}
	strs := map[string]string{}
	var a, b, rf, f, r, es, e float64
	given := map[string]string{} // the datum and the ellipsoid, as written
	proj := ""
	toMeter := 1.0
	toks := strings.Fields(s)
	seen := make([]string, 0, len(toks)) // every parameter
	for _, tok := range toks {
		tok = strings.TrimPrefix(tok, "+")
		k, v, hasV := strings.Cut(tok, "=")
		seen = append(seen, k)
		num := func() (float64, error) {
			x, err := parseProjNumber(v)
			if err != nil {
				return 0, fmt.Errorf("geodesy: PROJ string: +%s: %w", k, err)
			}
			if !finite(x) {
				return 0, fmt.Errorf("geodesy: PROJ string: non-finite +%s=%s", k, v)
			}
			return x, nil
		}
		var err error
		switch k {
		case "proj":
			proj = v
		case "ellps", "datum":
			given[k] = v
		case "a":
			a, err = num()
			given[k] = v
		case "b":
			b, err = num()
			given[k] = v
		case "rf":
			rf, err = num()
			given[k] = v
		case "f":
			f, err = num()
			given[k] = v
		case "es":
			given[k] = v
			if es, err = num(); err == nil && !(es >= 0 && es < 1) {
				err = fmt.Errorf("geodesy: PROJ string: invalid +es=%s", v)
			}
		case "e":
			given[k] = v
			if e, err = num(); err == nil && !(e >= 0 && e < 1) {
				err = fmt.Errorf("geodesy: PROJ string: invalid +e=%s", v)
			}
		case "R":
			r, err = num()
			given[k] = v
		case "R_A":
		case "R_V", "R_a", "R_g", "R_h", "R_lat_a", "R_lat_g":
			return nil, fmt.Errorf("%w: +%s", ErrUnsupported, k)
		case "units":
			u, ok := linearUnits[v]
			if !ok {
				return nil, fmt.Errorf("%w: PROJ units %q", ErrUnsupported, v)
			}
			toMeter = u
		case "to_meter":
			if numer, denom, ok := strings.Cut(v, "/"); ok {
				n, err1 := strconv.ParseFloat(numer, 64)
				d, err2 := strconv.ParseFloat(denom, 64)
				if err1 != nil || err2 != nil || !finite(n) || !finite(d) || d == 0 {
					return nil, fmt.Errorf("geodesy: PROJ string: invalid +to_meter=%s", v)
				}
				toMeter = n / d
				if !finite(toMeter) || toMeter <= 0 {
					return nil, fmt.Errorf("geodesy: PROJ string: invalid +to_meter=%s", v)
				}
			} else if toMeter, err = num(); err == nil && toMeter <= 0 {
				err = fmt.Errorf("geodesy: PROJ string: invalid +to_meter=%s", v)
			}
		case "o_proj", "sweep", "type", "towgs84", "nadgrids", "no_defs", "wktext", "geoidgrids", "vunits", "title":
			if k == "o_proj" || k == "sweep" {
				strs[k] = v
			}
		case "south", "over":
			params[k] = 1
		case "pm":
			if pm, ok := primeMeridians[v]; ok && pm != 0 || !ok && v != "0" {
				return nil, fmt.Errorf("%w: prime meridian %q", ErrUnsupported, v)
			}
		case "axis":
			if v != "enu" {
				return nil, fmt.Errorf("%w: axis order %q", ErrUnsupported, v)
			}
		case "approx", "algo":
			if k == "approx" || v != "poder_engsager" {
				return nil, fmt.Errorf("%w: +%s", ErrUnsupported, tok)
			}
		default:
			if !hasV {
				params[k] = 1
				continue
			}
			params[k], err = num()
		}
		if err != nil {
			return nil, err
		}
	}
	if proj == "" {
		return nil, fmt.Errorf("geodesy: PROJ string without +proj: %q", s)
	}
	has := func(k string) bool { _, ok := given[k]; return ok }
	asCRS, refused := settleParams(proj, params, seen, asCRS)
	if len(given) == 0 && asCRS {
		given["datum"] = "WGS84" // PROJ's default for a CRS
	} else if len(given) == 0 {
		given["ellps"] = "GRS80" // and for a projection
	}
	ellps, datumName := given["ellps"], ""
	if has("datum") {
		d, ok := projDatums[given["datum"]]
		if !ok {
			return nil, fmt.Errorf("%w: datum %q", ErrUnsupported, given["datum"])
		}
		datumName = d[1]
		if asCRS || !has("ellps") {
			ellps = d[0] // a projection takes +ellps first
		}
	}
	invalid := func(k string) error {
		v, ok := given[k]
		if !ok {
			return fmt.Errorf("geodesy: PROJ string: invalid ellipsoid")
		}
		return fmt.Errorf("geodesy: PROJ string: invalid +%s=%s", k, v)
	}
	var ell ellipsoidParams
	var invF float64
	switch {
	case has("R"):
		// PROJ takes +R for the ellipsoid, and checks nothing else of it.
		if !(r > 0) {
			return nil, invalid("R")
		}
		ell = newEllipsoidParams(r, 0)
	default:
		if has("a") && !(a > 0) {
			return nil, invalid("a")
		}
		// PROJ takes the shape from the first of rf, f, es, e and b given,
		// and checks none after it. +f=0, +es=0 or +e=0 is a sphere; +rf=0
		// and +b=0 are refused.
		shape := ""
		switch {
		case has("rf"):
			shape = "rf"
		case has("f"):
			shape = "f"
		case has("es") || has("e"):
			shape = "es"
		case has("b"):
			shape = "b"
		}
		if has("ellps") || has("datum") {
			def, ok := namedEllipsoids[ellps]
			if !ok {
				return nil, fmt.Errorf("%w: ellipsoid %q", ErrUnsupported, ellps)
			}
			if asCRS && given["datum"] == "ire65" {
				def = [3]float64{def[0], 299.3249646} // a projection has b, 2 mm away
			}
			if !has("a") {
				a = def[0]
			}
			// Beside +ellps or +datum, a CRS takes its shape from +b or +rf
			// only, and not from +rf if +ellps is one that PROJ defines by b.
			// PROJ has no method for ups and leaves it +es and +e.
			byB := asCRS && !has("datum") && def[2] != 0
			if asCRS && (shape == "f" || shape == "es" && proj != "ups") || byB && shape == "rf" {
				shape = ""
			}
			if shape == "" {
				rf, f, b = def[1], 0, def[2]
				if has("a") && !byB {
					b = a * (def[2] / def[0]) // +a keeps the flattening
				}
			}
		} else if !has("a") {
			return nil, fmt.Errorf("geodesy: PROJ string: +%s without +a, +ellps or +datum", shape)
		}
		switch shape {
		case "rf":
			if rf == 0 {
				return nil, invalid("rf")
			}
			f, b = 0, 0
		case "f":
			rf, b = 0, 0
		case "es":
			// An eccentricity becomes the flattening 1 - sqrt(1 - es),
			// written without cancellation.
			if !has("es") {
				es = e * e
			}
			rf, f, b = 0, es/(1+math.Sqrt(1-es)), 0
		case "b":
			if b == 0 {
				return nil, invalid("b")
			}
			rf, f = 0, 0
		}
		var ok bool
		if ell, invF, ok = ellipsoidFromDef(a, rf, f, b); !ok {
			return nil, invalid(shape)
		}
	}
	if slices.Contains(seen, "R_A") && ell.es != 0 { // with +R, which hides +R_A, it is 0
		ell, invF = sphereRA(ell), 0
	}
	c, err := newCRS(proj, ell, invF, params, strs, toMeter)
	if err != nil {
		return nil, err
	}
	if refused != nil {
		c.err = fmt.Errorf("%w: %v", ErrInvalidProjection, refused)
	}
	c.Datum = datumName
	return c, nil
}

// settleParams settles the parameters of a PROJ string that PROJ reads in one
// way for a CRS (asCRS) and in another for a projection. seen names all of
// them, and p has the numbers. It fails where PROJ reads no CRS. It reports
// whether the string is read as a CRS: if it has a parameter that projections
// read and the CRS has no place for, PROJ projects with the string itself.
func settleParams(proj string, p map[string]float64, seen []string, asCRS bool) (bool, error) {
	has := func(keys ...string) bool {
		return slices.ContainsFunc(keys, func(k string) bool { return slices.Contains(seen, k) })
	}
	k0 := scaleFactor(p)
	extra := !asCRS || has("over", "lon_wrap", "z_0", "t_0") || has("R_A") && !has("R") && proj != "laea" && proj != "cea"
	switch proj {
	case "lcc":
		// With neither +lat_0 nor +lat_2, a projection is 1SP with +lat_1 for
		// both, and a CRS is 2SP with 0 for both.
		switch {
		case has("lat_0", "lat_2"):
		case extra:
			p["lat_0"] = p["lat_1"]
		default:
			p["lat_0"], p["lat_2"] = 0, 0
		}
	case "stere":
		polar := math.Abs(math.Abs(p["lat_0"])-90) < 1e-10
		switch {
		case !has("lat_ts"):
		case !polar:
			extra = true
		case math.Abs(p["lat_ts"]-p["lat_0"]) < 1e-10:
		case asCRS && math.Abs(k0-1) > 1e-10:
			// Polar Stereographic has a scale factor (variant A) or a
			// standard parallel (variant B). The projection ignores +k_0.
			return true, fmt.Errorf("geodesy: stere: both +lat_ts and +k_0")
		case !extra:
			// Variant B is at the pole of its standard parallel.
			p["lat_0"] = 90
			if p["lat_ts"] < 0 {
				p["lat_0"] = -90
			}
		default:
			settlePole(p)
		}
	case "cea", "merc":
		if proj == "cea" && asCRS && !has("lat_ts") && k0 > 1 {
			return true, fmt.Errorf("geodesy: cea: k_0 should be <= 1")
		}
		extra = extra || has("lat_0") || has("lat_ts") && has("k", "k_0")
	case "geos", "sinu":
		extra = extra || has("lat_0", "k", "k_0")
	case "aea", "laea", "eqc", "webmerc":
		extra = extra || has("k", "k_0")
	case "tmerc":
		extra = extra || has("algo")
	case "utm":
		extra = extra || has("lat_0", "lon_0", "x_0", "y_0", "k", "k_0", "algo")
	case "ups":
		extra = extra || has("lat_0", "lon_0", "x_0", "y_0", "k", "k_0", "south")
	case "longlat", "latlong", "lonlat", "latlon":
		extra = extra || has("lat_0", "lon_0", "x_0", "y_0", "k", "k_0") || has("to_meter") && !has("units")
	case "ob_tran":
		extra = !asCRS // its CRS has a place for any parameter
	}
	return !extra, nil
}

// settlePole writes the parameters of a polar stereographic projection with
// +lat_ts so that a CRS with them projects the same, for String. The projection
// has the pole of +lat_0, whatever the sign of +lat_ts, and ignores +k_0 unless
// +lat_ts is a pole.
func settlePole(p map[string]float64) {
	if math.Abs(math.Abs(p["lat_ts"])*degToRad-halfPi) < eps10 {
		p["lat_ts"] = p["lat_0"]
		return
	}
	if k0 := scaleFactor(p); k0 > 0 && k0 != 1 {
		delete(p, "k")
		delete(p, "k_0")
	}
	if p["lat_ts"] != 0 {
		p["lat_ts"] = math.Copysign(p["lat_ts"], p["lat_0"])
	} else if _, ok := p["z_0"]; !ok && p["lat_0"] < 0 {
		p["z_0"] = 0 // 0 has no sign, but with +z_0 PROJ keeps the string as it is
	}
}

// sphereRA is the sphere of the ellipsoid's area (PROJ's R_A).
func sphereRA(ell ellipsoidParams) ellipsoidParams {
	const sixth, ra4, ra6 = 1. / 6, 17. / 360, 67. / 3024
	es := ell.es
	return newEllipsoidParams(ell.a*(1.-es*(sixth+es*(ra4+es*ra6))), 0)
}

// The prime meridians of PROJ's units.cpp, in degrees east of Greenwich.
var primeMeridians = map[string]float64{
	"greenwich": 0, "lisbon": -9.131906111111111, "paris": 2.337229166666667,
	"bogota": -74.08091666666667, "madrid": -3.687938888888889, "rome": 12.452333333333334,
	"bern": 7.439583333333333, "jakarta": 106.80771944444444, "ferro": -17.666666666666668,
	"brussels": 4.367975, "stockholm": 18.05827777777778, "athens": 23.7163375,
	"oslo": 10.722916666666667, "copenhagen": 12.57788,
}

// parseProjNumber parses a PROJ number, which may be in DMS form
// ("10d30'15\"E"). As in PROJ's dmstor, the sign is the leading + or -
// ("-0d30'" is -0.5), and a hemisphere letter replaces it.
func parseProjNumber(v string) (float64, error) {
	if f, err := strconv.ParseFloat(v, 64); err == nil {
		return f, nil
	}
	s := strings.TrimSpace(v)
	sign := 1.0
	if rest, ok := strings.CutPrefix(s, "-"); ok {
		sign, s = -1, rest
	} else {
		s = strings.TrimPrefix(s, "+")
	}
	switch {
	case strings.HasSuffix(s, "W") || strings.HasSuffix(s, "S"):
		sign, s = -1, s[:len(s)-1]
	case strings.HasSuffix(s, "E") || strings.HasSuffix(s, "N"):
		sign, s = 1, s[:len(s)-1]
	}
	var total float64
	for _, part := range []struct {
		sep string
		div float64
	}{{"d", 1}, {"'", 60}, {"\"", 3600}} {
		before, after, ok := strings.Cut(s, part.sep)
		if !ok {
			continue
		}
		n, err := strconv.ParseFloat(before, 64)
		if err != nil || strings.HasPrefix(before, "-") || strings.HasPrefix(before, "+") {
			return 0, fmt.Errorf("invalid number %q", v)
		}
		total += n / part.div
		s = after
	}
	if s != "" {
		return 0, fmt.Errorf("invalid number %q", v)
	}
	return sign * total, nil
}

// maxNesting is the deepest a WKT or PROJJSON definition may nest: brackets
// in WKT, objects and arrays in PROJJSON. PROJ 9.7.1's projinfo nests 9
// levels at most, in the PROJJSON of a bound compound CRS or of a
// coordinate operation. The parsers recurse once a level, and Go cannot
// recover from a stack overflow, so a deeper definition is refused.
const maxNesting = 64

// ParseCRS parses a CRS definition: an authority code ("EPSG:4326",
// "OGC:CRS84"), WKT (WKT1, as GDAL or ESRI write it, or WKT2), PROJJSON,
// or a PROJ string. It refuses WKT or PROJJSON nested deeper than 64
// levels.
func ParseCRS(def string) (*CRS, error) {
	return parseCRS(def, nil)
}

// parseCRS parses the definition that the last code of via was registered
// as (see crsFromCode).
func parseCRS(def string, via []string) (*CRS, error) {
	s := strings.TrimSpace(def)
	switch {
	case s == "":
		return nil, fmt.Errorf("geodesy: empty CRS definition")
	case strings.HasPrefix(s, "{"):
		return ParsePROJJSON([]byte(s))
	case strings.HasPrefix(s, "+") || strings.HasPrefix(s, "proj="):
		return ParseProjString(s)
	case isCode(s):
		return crsFromCode(s, via)
	}
	return ParseWKT(s)
}

func isCode(s string) bool {
	auth, code, ok := strings.Cut(s, ":")
	if !ok || strings.ContainsAny(s, "[( ") {
		return false
	}
	return auth != "" && code != ""
}

// isUTM reports the UTM zone of transverse Mercator parameters, as PROJ's
// Conversion::isUTM does, so that such CRSs are projected as PROJ projects
// them (with +proj=utm).
func isUTM(p map[string]float64) (zone int, south bool, ok bool) {
	if math.Abs(p["lat_0"]) >= 1e-10 || math.Abs(p["k_0"]-0.9996) >= 1e-10 || p["x_0"] != 500000 {
		return 0, false, false
	}
	switch {
	case math.Abs(p["y_0"]) < 1e-10:
	case math.Abs(p["y_0"]-10000000) < 1e-10:
		south = true
	default:
		return 0, false, false
	}
	z := (p["lon_0"] + 183) / 6
	if z <= 0.9 || z >= 60.1 || math.Abs(z-math.Round(z)) >= 1e-10 {
		return 0, false, false
	}
	return int(math.Round(z)), south, true
}
