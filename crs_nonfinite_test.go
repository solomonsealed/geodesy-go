package geodesy_test

import (
	"strings"
	"testing"

	geo "github.com/solomonsealed/geodesy-go"
)

func TestProjStringNonFinite(t *testing.T) {
	for _, param := range []string{
		"+a=NaN", "+b=Inf", "+rf=-Inf", "+f=NaN", "+R=Inf",
		"+x_0=inf", "+y_0=-inf", "+lon_0=NaNd", "+lat_0=Infd",
		"+to_meter=NaN", "+to_meter=NaN/1", "+to_meter=1/Inf",
		"+to_meter=1e308/1e-308", "+to_meter=-1/2",
	} {
		t.Run(param, func(t *testing.T) {
			key, _, _ := strings.Cut(param, "=")
			if _, err := geo.ParseProjString("+proj=merc " + param); err == nil || !strings.Contains(err.Error(), key) {
				t.Fatalf("ParseProjString(%q): %v, want error naming %s", param, err, key)
			}
		})
	}
}
