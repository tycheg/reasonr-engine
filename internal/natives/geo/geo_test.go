package geo

import (
	"math"
	"testing"
)

func TestGeo(t *testing.T) {
	if got := Encode(57.64911, 10.40744, 11); got != "u4pruydqqvj" {
		t.Errorf("Encode = %s", got)
	}
	lat, lon, _, _, err := Decode("u4pruydqqvj")
	if err != nil || math.Abs(lat-57.64911) > 1e-4 || math.Abs(lon-10.40744) > 1e-4 {
		t.Errorf("Decode = %v %v %v", lat, lon, err)
	}
	ring, _ := Ring("9v6kn")
	if len(ring) != 9 || ring[0] != "9v6kn" {
		t.Errorf("Ring = %v", ring)
	}
	// Austin to Dallas is about 293 km.
	if d := DistanceKm(30.2672, -97.7431, 32.7767, -96.7970); math.Abs(d-293) > 3 {
		t.Errorf("DistanceKm = %v", d)
	}
}
