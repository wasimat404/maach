package geo

import "strings"

// Nearby-store results are cached per cell of a fixed grid, so that everyone
// standing in the same few streets shares one cache entry. The grid is geohash
// at six characters: cells of about 1.2 km by 0.6 km at Kolkata's latitude.
const cellPrecision = 6

const geohashAlphabet = "0123456789bcdefghjkmnpqrstuvwxyz"

// Cell is one square of the grid.
type Cell struct {
	// Hash is the cell's geohash, usable as a cache key.
	Hash   string
	Bounds Bounds
}

// CellAt returns the grid cell that contains p. p must be valid.
func CellAt(p Point) Cell {
	b := Bounds{MinLat: -90, MaxLat: 90, MinLng: -180, MaxLng: 180}

	var hash strings.Builder
	hash.Grow(cellPrecision)
	// A geohash halves the box once per bit, longitude first and then
	// alternating, and writes five bits per character.
	splitLng := true
	for range cellPrecision {
		var char int
		for range 5 {
			char <<= 1
			if splitLng {
				if mid := (b.MinLng + b.MaxLng) / 2; p.Lng >= mid {
					char |= 1
					b.MinLng = mid
				} else {
					b.MaxLng = mid
				}
			} else {
				if mid := (b.MinLat + b.MaxLat) / 2; p.Lat >= mid {
					char |= 1
					b.MinLat = mid
				} else {
					b.MaxLat = mid
				}
			}
			splitLng = !splitLng
		}
		hash.WriteByte(geohashAlphabet[char])
	}
	return Cell{Hash: hash.String(), Bounds: b}
}

// Centre is the middle of the cell.
func (c Cell) Centre() Point {
	return Point{
		Lat: (c.Bounds.MinLat + c.Bounds.MaxLat) / 2,
		Lng: (c.Bounds.MinLng + c.Bounds.MaxLng) / 2,
	}
}

// ReachMeters is the distance from the cell's centre to its farthest corner: no
// point in the cell is farther than this from the centre.
func (c Cell) ReachMeters() float64 {
	centre := c.Centre()
	var reach float64
	for _, lat := range []float64{c.Bounds.MinLat, c.Bounds.MaxLat} {
		for _, lng := range []float64{c.Bounds.MinLng, c.Bounds.MaxLng} {
			reach = max(reach, DistanceMeters(centre, Point{Lat: lat, Lng: lng}))
		}
	}
	return reach
}
