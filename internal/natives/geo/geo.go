// Package geo is the native module Geo (plan 0030): distances and a grid
// of cells for nearby search. A model declares it:
//
//	native Geo
//	  distanceKm(lat1 float, lon1 float, lat2 float, lon2 float) float
//	  cell(lat float, lon float, precision int) string
//	  ring(cell string) set<string>
//
// The cells are geohashes: a search by cell in Geo.ring(cell: c) over an
// index of the cell field finds the records in the cell and its neighbors.
package geo

import (
	"errors"
	"math"
	"strings"

	reasonr "github.com/tycheg/reasonr-compiler"
)

func init() {
	reasonr.RegisterNative("Geo.distanceKm", func(_ *reasonr.Arena, x []reasonr.Value) (reasonr.Value, error) {
		return reasonr.Float(DistanceKm(x[0].Float(), x[1].Float(), x[2].Float(), x[3].Float())), nil
	})
	reasonr.RegisterNative("Geo.cell", func(a *reasonr.Arena, x []reasonr.Value) (reasonr.Value, error) {
		p := int(x[2].Int())
		if p < 1 || p > 12 {
			return reasonr.None, errors.New("geo: the precision of Geo.cell is 1 to 12")
		}
		return a.String(Encode(x[0].Float(), x[1].Float(), p)), nil
	})
	reasonr.RegisterNative("Geo.ring", func(a *reasonr.Arena, x []reasonr.Value) (reasonr.Value, error) {
		cells, err := Ring(a.Text(x[0]))
		if err != nil {
			return reasonr.None, err
		}
		m := a.Mark()
		for _, c := range cells {
			a.Push(a.String(c))
		}
		return a.End(reasonr.KindSet, 0, m), nil
	})
}

// DistanceKm is the great-circle distance between two points in kilometers.
func DistanceKm(lat1, lon1, lat2, lon2 float64) float64 {
	const r = 6371.0088
	rad := math.Pi / 180
	dLat, dLon := (lat2-lat1)*rad, (lon2-lon1)*rad
	h := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * r * math.Asin(math.Min(1, math.Sqrt(h)))
}

const base32 = "0123456789bcdefghjkmnpqrstuvwxyz"

// Encode is the geohash of a point with precision characters.
func Encode(lat, lon float64, precision int) string {
	latR, lonR := [2]float64{-90, 90}, [2]float64{-180, 180}
	var b strings.Builder
	bit, ch, even := 0, 0, true
	for b.Len() < precision {
		if even {
			mid := (lonR[0] + lonR[1]) / 2
			if lon >= mid {
				ch |= 1 << (4 - bit)
				lonR[0] = mid
			} else {
				lonR[1] = mid
			}
		} else {
			mid := (latR[0] + latR[1]) / 2
			if lat >= mid {
				ch |= 1 << (4 - bit)
				latR[0] = mid
			} else {
				latR[1] = mid
			}
		}
		even = !even
		if bit < 4 {
			bit++
		} else {
			b.WriteByte(base32[ch])
			bit, ch = 0, 0
		}
	}
	return b.String()
}

// Decode is the center of a geohash and the half sizes of its cell.
func Decode(hash string) (lat, lon, dLat, dLon float64, err error) {
	latR, lonR := [2]float64{-90, 90}, [2]float64{-180, 180}
	even := true
	for _, c := range hash {
		i := strings.IndexRune(base32, c)
		if i < 0 {
			return 0, 0, 0, 0, errors.New("geo: not a cell: " + hash)
		}
		for bit := 4; bit >= 0; bit-- {
			on := i&(1<<bit) != 0
			r := &latR
			if even {
				r = &lonR
			}
			mid := (r[0] + r[1]) / 2
			if on {
				r[0] = mid
			} else {
				r[1] = mid
			}
			even = !even
		}
	}
	if hash == "" {
		return 0, 0, 0, 0, errors.New("geo: an empty cell")
	}
	return (latR[0] + latR[1]) / 2, (lonR[0] + lonR[1]) / 2, (latR[1] - latR[0]) / 2, (lonR[1] - lonR[0]) / 2, nil
}

// Ring is a cell and its eight neighbors, without repeats.
func Ring(hash string) ([]string, error) {
	lat, lon, dLat, dLon, err := Decode(hash)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, i := range []float64{0, -1, 1} {
		for _, j := range []float64{0, -1, 1} {
			la := math.Max(-90, math.Min(90, lat+i*2*dLat))
			lo := lon + j*2*dLon
			if lo > 180 {
				lo -= 360
			} else if lo < -180 {
				lo += 360
			}
			c := Encode(la, lo, len(hash))
			if !seen[c] {
				seen[c] = true
				out = append(out, c)
			}
		}
	}
	return out, nil
}
