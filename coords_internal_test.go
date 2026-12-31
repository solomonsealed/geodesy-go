package geodesy

import "testing"

// sameDefinition finds without String whether it writes the same for two CRSs,
// for every pair of the built-in ones and of others that are almost the same.
func TestSameDefinition(t *testing.T) {
	defs := []string{
		"+proj=utm +zone=33 +ellps=GRS80", "+proj=utm +zone=32 +ellps=GRS80", "+proj=utm +zone=33 +south +ellps=GRS80",
		"+proj=utm +zone=33 +over +ellps=GRS80", "+proj=utm +zone=33 +units=km +ellps=GRS80", "+proj=utm +zone=33 +ellps=WGS84",
		"+proj=utm +zone=33 +a=6378137 +rf=298.257222101", "+proj=utm +zone=33 +a=6378137 +f=0.0033528106811823184", // the same +rf, another eccentricity
		"+proj=tmerc +lon_0=15 +R=6371000", "+proj=tmerc +lon_0=15 +a=6371000 +b=6371000", "+proj=tmerc +lon_0=15 +R=6371000 +x_0=0",
		"+proj=tmerc +lon_0=15 +R=6371000 +x_0=-0", "+proj=tmerc +lon_0=15 +R=6371000 +y_0=0", "+proj=tmerc +lon_0=15 +R=6371000 +no_defs", // -0 is not 0
		"+proj=geos +h=35785831 +ellps=GRS80", "+proj=geos +h=35785831 +sweep=x +ellps=GRS80", "+proj=geos +h=35785831 +sweep=y +ellps=GRS80",
		"+proj=ob_tran +o_proj=longlat +o_lon_p=0 +o_lat_p=39.25 +lon_0=18", "+proj=ob_tran +o_proj=longlat +o_lon_p=-0 +o_lat_p=39.25 +lon_0=18", "+proj=ob_tran +o_proj=latlong +o_lon_p=0 +o_lat_p=39.25 +lon_0=18",
		"+proj=latlong +ellps=GRS80", "+proj=longlat +ellps=GRS80 +units=km",
	}
	crss := []*CRS{{}} // the zero CRS, too
	for _, def := range append(defs, KnownCodes()...) {
		c, err := ParseCRS(def)
		if err != nil {
			t.Fatal(err)
		}
		crss = append(crss, c)
	}
	strs := make([]string, len(crss))
	for i, c := range crss {
		strs[i] = c.String()
	}
	for i, a := range crss {
		for j, b := range crss {
			if got, want := a.sameDefinition(b), strs[i] == strs[j]; got != want {
				t.Errorf("sameDefinition(%s, %s) = %v, want %v", strs[i], strs[j], got, want)
			}
		}
	}
}
