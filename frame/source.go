package frame

import (
	"errors"
	"fmt"
	"strings"

	geodesy "github.com/solomonsealed/geodesy-go"
)

// A Datum is a horizontal (geodetic) datum this package can shift to a
// Target's frame.
type Datum string

// The datums.
const (
	// WGS84 is any realisation of WGS 84, or an ITRF. It is taken to be the
	// target's frame, unshifted: recent realisations of WGS 84 and the ITRFs
	// agree to a few centimetres, below what a source can usually claim.
	WGS84 Datum = "WGS 84"
	// NAD83_2011 is NAD83(2011), the datum of US LiDAR since 2012. It is
	// shifted with EPSG's 14-parameter transformation from ITRF2020.
	NAD83_2011 Datum = "NAD83(2011)"
	// NAD83_CSRS is NAD83(CSRS), Canada's. Its v7 and NAD83(2011) agree to a
	// few centimetres, so it takes the same shift.
	NAD83_CSRS Datum = "NAD83(CSRS)"
)

// A Vertical is a vertical datum: what heights are measured from.
type Vertical string

// The vertical datums.
const (
	// EGM2008 heights are above the EGM2008 geoid, which PROJ takes to be
	// on WGS 84: us_nga_egm08_25.tif.
	EGM2008 Vertical = "EGM2008"
	// EGM96 heights are above the EGM96 geoid, also on WGS 84:
	// us_nga_egm96_15.tif.
	EGM96 Vertical = "EGM96"
	// NAVD88 heights are moved through GEOID18 (us_noaa_g2018u0.tif), which
	// NGS defines over the contiguous United States and Puerto Rico, on
	// NAD83(2011).
	NAVD88 Vertical = "NAVD88"
	// Ellipsoidal heights are above the datum's ellipsoid.
	Ellipsoidal Vertical = "ellipsoidal"
)

// A Source says where a source's coordinates are.
type Source struct {
	// CRS projects horizontal coordinates, in its own linear unit.
	CRS *geodesy.CRS
	// Datum is the horizontal datum.
	Datum Datum
	// Vertical is what heights are measured from.
	Vertical Vertical
	// ZToMetre converts heights to metres.
	ZToMetre float64
	// Name describes the source's CRS, for provenance.
	Name string
	// Assumed lists what was assumed rather than read, for provenance.
	Assumed []string
}

// ErrUnknownFrame is wrapped by errors for a CRS whose datum or vertical datum
// this package can't place, and for a target it can't shift to.
var ErrUnknownFrame = errors.New("frame: unknown frame")

// Overrides fill in what a file doesn't say, or correct what it gets wrong.
type Overrides struct {
	Datum    Datum
	Vertical Vertical
	// ZToMetre is the vertical unit in metres.
	ZToMetre float64
}

// Inspect reads a source's frame from the WKT of its CRS, compound or not.
// Overrides win over the WKT. A WKT without a vertical CRS needs Vertical
// overridden: heights in an unnamed datum are refused, not guessed.
func Inspect(wkt string, o *Overrides) (*Source, error) {
	if o == nil {
		o = &Overrides{}
	}
	root, err := parseWKT(wkt)
	if err != nil {
		return nil, err
	}
	crs, err := geodesy.ParseWKT(wkt)
	if err != nil {
		return nil, fmt.Errorf("frame: horizontal CRS: %w", err)
	}
	s := &Source{CRS: crs, Name: root.name()}

	horiz := root.find("PROJCS", "PROJCRS", "PROJECTEDCRS", "GEOGCS", "GEOGCRS", "GEOGRAPHICCRS", "GEODCRS", "GEODETICCRS")
	datum := root.find("DATUM", "GEODETICDATUM", "TRF")
	switch {
	case o.Datum != "":
		s.Datum = o.Datum
	case datum != nil:
		d, ok := datumOf(datum.name(), datum.code())
		if !ok {
			return nil, fmt.Errorf("%w: horizontal datum %q", ErrUnknownFrame, datum.name())
		}
		s.Datum = d
		if d == NAD83_2011 && datum.code() != 1116 && !strings.Contains(datum.name(), "2011") {
			s.Assumed = append(s.Assumed, fmt.Sprintf("datum %q taken as NAD83(2011)", datum.name()))
		}
	default:
		return nil, fmt.Errorf("%w: no horizontal datum", ErrUnknownFrame)
	}

	vert := root.find("VERT_CS", "VERTCRS", "VERTICALCRS")
	switch {
	case o.Vertical != "":
		s.Vertical = o.Vertical
	case vert != nil:
		vd := vert.child("VERT_DATUM", "VDATUM", "VERTICALDATUM")
		v, ok := verticalOf(vert.name(), vd.name(), vert.code(), vd.code())
		if !ok {
			return nil, fmt.Errorf("%w: vertical datum %q", ErrUnknownFrame, vd.name())
		}
		s.Vertical = v
	default:
		return nil, fmt.Errorf("%w: no vertical CRS; name the vertical datum", ErrUnknownFrame)
	}

	switch {
	case o.ZToMetre != 0:
		s.ZToMetre = o.ZToMetre
	case vert != nil && vert.unitFactor() != 0:
		s.ZToMetre = vert.unitFactor()
	case horiz != nil && horiz.unitFactor() != 0 && !crs.IsGeographic():
		// LAS writers that leave out the vertical CRS usually keep Z in the
		// horizontal unit.
		s.ZToMetre = horiz.unitFactor()
		s.Assumed = append(s.Assumed, "vertical unit taken from the horizontal CRS")
	default:
		s.ZToMetre = 1
		s.Assumed = append(s.Assumed, "vertical unit taken as metres")
	}
	return s, nil
}

func datumOf(name string, code int) (Datum, bool) {
	switch code {
	case 1116, 6269, 6152, 6759, 1133: // NAD83(2011), NAD83, (HARN), (NSRS2007), (CORS96)
		return NAD83_2011, true
	case 6140, 1197, 1198, 1199, 1200, 1201: // NAD83(CSRS) and its versions
		return NAD83_CSRS, true
	case 6326, 1309: // WGS 84, WGS 84 (G2296) ensemble member
		return WGS84, true
	}
	n := strings.ToUpper(strings.NewReplacer("_", " ", "-", " ").Replace(name))
	switch {
	case strings.Contains(n, "CSRS"):
		return NAD83_CSRS, true
	case strings.Contains(n, "NAD83") || strings.Contains(n, "NORTH AMERICAN DATUM 1983") || strings.Contains(n, "NORTH AMERICAN 1983"):
		return NAD83_2011, true
	case strings.Contains(n, "WGS 84") || strings.Contains(n, "WGS84") || strings.Contains(n, "WGS 1984") ||
		strings.Contains(n, "WORLD GEODETIC SYSTEM 1984") || strings.HasPrefix(n, "ITRF") ||
		strings.Contains(n, "INTERNATIONAL TERRESTRIAL REFERENCE FRAME"):
		return WGS84, true
	}
	return "", false
}

func verticalOf(crsName, datumName string, crsCode, datumCode int) (Vertical, bool) {
	switch {
	case datumCode == 5103 || crsCode == 5703 || crsCode == 6360 || crsCode == 8228:
		return NAVD88, true
	case datumCode == 1027 || crsCode == 3855:
		return EGM2008, true
	case datumCode == 5171 || crsCode == 5773:
		return EGM96, true
	}
	n := strings.ToUpper(crsName + " " + datumName)
	switch {
	case strings.Contains(n, "NAVD88") || strings.Contains(n, "NORTH AMERICAN VERTICAL DATUM 1988"):
		return NAVD88, true
	case strings.Contains(n, "EGM2008") || strings.Contains(n, "EGM08"):
		return EGM2008, true
	case strings.Contains(n, "EGM96"):
		return EGM96, true
	case strings.Contains(n, "ELLIPSOID"):
		return Ellipsoidal, true
	}
	return "", false
}
