package geo

import "math"

// earthRadiusMeters is the mean radius of the WGS 84 ellipsoid, (2a + b) / 3.
// PostGIS uses this same sphere when a geography function is called with
// use_spheroid = false, which is how every coverage query in this service is
// written. Both sides measuring on one sphere is what lets the API decide "this
// store delivers here" in Go, from cached data, and have the database agree when
// the order is placed.
const earthRadiusMeters = 6371008.7714150598

// DistanceMeters is the great-circle distance between two points.
//
// It differs from the true (ellipsoidal) distance by at most 0.3%, about 15 m
// over a 5 km delivery radius. A delivery radius is not surveyed to that
// precision; what matters is that every check gives the same answer.
func DistanceMeters(a, b Point) float64 {
	lat1, lat2 := radians(a.Lat), radians(b.Lat)
	dLat := lat2 - lat1
	dLng := radians(b.Lng - a.Lng)

	// The haversine form stays accurate for the short distances we care about,
	// where the plain spherical law of cosines loses precision.
	h := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1)*math.Cos(lat2)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * earthRadiusMeters * math.Asin(math.Min(1, math.Sqrt(h)))
}

func radians(degrees float64) float64 { return degrees * math.Pi / 180 }
