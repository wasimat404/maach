package geo_test

import (
	"context"
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"maach/services/api/internal/geo"
	"maach/services/api/internal/platform/dbtest"
)

// The API filters stores by distance in Go and the database filters them in
// SQL. If the two ever measured differently, a store could be listed for an
// address and then refused at checkout.
func TestDistanceMatchesPostGIS(t *testing.T) {
	pool := dbtest.NewMigratedPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	gariahat := geo.Point{Lat: 22.5177, Lng: 88.3653}
	pairs := [][2]geo.Point{
		{gariahat, gariahat},
		{gariahat, {Lat: 22.5760, Lng: 88.4337}},                        // Salt Lake Sector V
		{gariahat, {Lat: 22.5177, Lng: 88.3654}},                        // ten metres east
		{{Lat: 22.40, Lng: 88.20}, {Lat: 22.70, Lng: 88.55}},            // across the launch area
		{{Lat: 12.9716, Lng: 77.5946}, {Lat: 28.6139, Lng: 77.2090}},    // Bengaluru to Delhi
		{{Lat: -33.8688, Lng: 151.2093}, {Lat: 40.7128, Lng: -74.0060}}, // across both hemispheres
		{{Lat: 22.5, Lng: 179.9995}, {Lat: 22.5, Lng: -179.9995}},       // across the antimeridian
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for range 200 {
		pairs = append(pairs, [2]geo.Point{randomInLaunchArea(rng), randomInLaunchArea(rng)})
	}

	for _, pair := range pairs {
		var want float64
		err := pool.QueryRow(ctx, `SELECT ST_Distance($1::geography, $2::geography, false)`, pair[0], pair[1]).Scan(&want)
		if err != nil {
			t.Fatalf("ST_Distance %+v: %v", pair, err)
		}
		got := geo.DistanceMeters(pair[0], pair[1])
		// A millimetre, or a part in a billion for the intercontinental pairs.
		if tolerance := math.Max(0.001, want*1e-9); math.Abs(got-want) > tolerance {
			t.Errorf("distance %+v → %+v = %.6f m, PostGIS says %.6f m", pair[0], pair[1], got, want)
		}
	}
}

func TestDistanceIsSymmetric(t *testing.T) {
	a := geo.Point{Lat: 22.5177, Lng: 88.3653}
	b := geo.Point{Lat: 22.5760, Lng: 88.4337}
	if ab, ba := geo.DistanceMeters(a, b), geo.DistanceMeters(b, a); ab != ba {
		t.Errorf("a→b = %v but b→a = %v", ab, ba)
	}
	if d := geo.DistanceMeters(a, a); d != 0 {
		t.Errorf("distance from a point to itself = %v, want 0", d)
	}
}

func TestCellMatchesPostGISGeohash(t *testing.T) {
	pool := dbtest.NewMigratedPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	points := []geo.Point{
		{Lat: 22.5177, Lng: 88.3653},
		{Lat: 22.5760, Lng: 88.4337},
		{Lat: 22.40, Lng: 88.20},
		{Lat: 22.70, Lng: 88.55},
		{Lat: -33.8688, Lng: 151.2093},
		{Lat: 40.7128, Lng: -74.0060},
		{Lat: 0, Lng: 0},
	}
	rng := rand.New(rand.NewPCG(3, 4))
	for range 200 {
		points = append(points, randomInLaunchArea(rng))
	}

	for _, p := range points {
		var want string
		// ST_GeoHash takes a geometry; x is longitude.
		err := pool.QueryRow(ctx, `SELECT ST_GeoHash(ST_SetSRID(ST_MakePoint($1, $2), 4326), 6)`, p.Lng, p.Lat).Scan(&want)
		if err != nil {
			t.Fatalf("ST_GeoHash %+v: %v", p, err)
		}
		cell := geo.CellAt(p)
		if cell.Hash != want {
			t.Errorf("CellAt(%+v).Hash = %q, PostGIS says %q", p, cell.Hash, want)
		}
		if !cell.Bounds.Contains(p) {
			t.Errorf("CellAt(%+v) has bounds %+v, which do not contain the point", p, cell.Bounds)
		}
	}
}

// ReachMeters is what makes a per-cell cache safe: a store that delivers to any
// point of the cell must be within its radius plus the reach of the centre.
func TestCellReachCoversEveryPointInTheCell(t *testing.T) {
	cell := geo.CellAt(geo.Point{Lat: 22.5177, Lng: 88.3653})
	reach := cell.ReachMeters()

	// A six-character cell at this latitude is roughly 1.2 km by 0.6 km, so the
	// half-diagonal is a little under 700 m.
	if reach < 600 || reach > 750 {
		t.Fatalf("reach = %.1f m, want between 600 and 750", reach)
	}

	centre := cell.Centre()
	rng := rand.New(rand.NewPCG(5, 6))
	for range 1000 {
		p := geo.Point{
			Lat: cell.Bounds.MinLat + rng.Float64()*(cell.Bounds.MaxLat-cell.Bounds.MinLat),
			Lng: cell.Bounds.MinLng + rng.Float64()*(cell.Bounds.MaxLng-cell.Bounds.MinLng),
		}
		if d := geo.DistanceMeters(centre, p); d > reach {
			t.Fatalf("point %+v is %.2f m from the centre, beyond the reach of %.2f m", p, d, reach)
		}
	}
}

func randomInLaunchArea(rng *rand.Rand) geo.Point {
	a := geo.LaunchArea
	return geo.Point{
		Lat: a.MinLat + rng.Float64()*(a.MaxLat-a.MinLat),
		Lng: a.MinLng + rng.Float64()*(a.MaxLng-a.MinLng),
	}
}
