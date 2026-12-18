package geodesy_test

import (
	"fmt"

	"github.com/solomonsealed/geodesy-go"
)

func ExampleNewTransformer() {
	// A point of a 3DEP survey: NAD83(2011) / UTM zone 10N, with an
	// ellipsoidal height.
	src, err := geodesy.ParseProjString("+proj=utm +zone=10 +ellps=GRS80")
	if err != nil {
		panic(err)
	}
	src.Datum = "NAD83 (National Spatial Reference System 2011)"
	// WGS 84 / UTM zone 10N, in WGS 84's G2296 realization.
	dst, err := geodesy.CRSFromCode("EPSG:32610")
	if err != nil {
		panic(err)
	}
	dst.Datum = "World Geodetic System 1984 (G2296)"

	t, err := geodesy.NewTransformer(src, dst)
	if err != nil {
		panic(err)
	}
	x, y, z, err := t.Transform(550000, 5272000, 0, 2020.0)
	if err != nil {
		panic(err)
	}
	fmt.Printf("%.3f %.3f %.3f\n", x, y, z)
	for _, op := range t.Operations() {
		fmt.Println(op)
	}
	// Output:
	// 549998.516 5272000.309 -0.316
	// Inverse of ITRF2020 to NAD83(2011) (1)
	// Inverse of WGS 84 (G2296) to ITRF2020 (1)
}

func ExampleParseCRS() {
	// The WKT1 of a compound CRS, as ESRI writes it: a horizontal CRS, a
	// comma and its vertical CRS.
	c, err := geodesy.ParseCRS(`PROJCS["NAD_1983_2011_UTM_Zone_10N",GEOGCS["GCS_NAD_1983_2011",DATUM["D_NAD_1983_2011",SPHEROID["GRS_1980",6378137.0,298.257222101]],PRIMEM["Greenwich",0.0],UNIT["Degree",0.0174532925199433]],PROJECTION["Transverse_Mercator"],PARAMETER["False_Easting",500000.0],PARAMETER["False_Northing",0.0],PARAMETER["Central_Meridian",-123.0],PARAMETER["Scale_Factor",0.9996],PARAMETER["Latitude_Of_Origin",0.0],UNIT["Meter",1.0]],VERTCS["NAVD_1988",VDATUM["North_American_Vertical_Datum_1988"],PARAMETER["Vertical_Shift",0.0],PARAMETER["Direction",1.0],UNIT["Meter",1.0]]`)
	if err != nil {
		panic(err)
	}
	name, params := c.Projection()
	fmt.Println(name, params)
	fmt.Println(c.Datum)
	fmt.Println(c.VerticalDatum)
	// Seattle, as PROJ projects it:
	//	echo "-122.3321 47.6062" | cs2cs -d 3 +proj=longlat +ellps=GRS80 +to +proj=utm +zone=10 +ellps=GRS80
	x, y, err := c.Forward(-122.3321, 47.6062)
	if err != nil {
		panic(err)
	}
	fmt.Printf("%.3f %.3f\n", x, y)
	// Output:
	// utm map[zone:10]
	// NAD83 (National Spatial Reference System 2011)
	// North American Vertical Datum 1988
	// 550200.213 5272748.591
}
