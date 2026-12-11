package geo_test

import (
	"context"
	"math"
	"testing"
	"time"

	"maach/services/api/internal/geo"
	"maach/services/api/internal/platform/dbtest"
)

func TestPointRoundTripsThroughPostGIS(t *testing.T) {
	pool := dbtest.NewMigratedPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	points := []geo.Point{
		{Lat: 22.5177, Lng: 88.3653},   // Gariahat
		{Lat: 22.5760, Lng: 88.4337},   // Salt Lake Sector V
		{Lat: -33.8688, Lng: 151.2093}, // southern and eastern hemispheres
		{Lat: 40.7128, Lng: -74.0060},  // western hemisphere
		{Lat: 0, Lng: 0},
		{Lat: 22.123456789012, Lng: 88.987654321098},
	}
	for _, want := range points {
		var got geo.Point
		if err := pool.QueryRow(ctx, `SELECT $1::geography`, want).Scan(&got); err != nil {
			t.Fatalf("round trip %+v: %v", want, err)
		}
		if got != want {
			t.Errorf("round trip changed the point: sent %+v, got %+v", want, got)
		}

		// PostGIS agrees about which number is which.
		var lat, lng float64
		if err := pool.QueryRow(ctx, `SELECT ST_Y($1::geography::geometry), ST_X($1::geography::geometry)`, want).Scan(&lat, &lng); err != nil {
			t.Fatalf("ST_X/ST_Y: %v", err)
		}
		if lat != want.Lat || lng != want.Lng {
			t.Errorf("PostGIS sees (lat %v, lng %v), want (%v, %v)", lat, lng, want.Lat, want.Lng)
		}
	}

	t.Run("scans a value built by PostGIS", func(t *testing.T) {
		var got geo.Point
		if err := pool.QueryRow(ctx, `SELECT ST_SetSRID(ST_MakePoint(88.3653, 22.5177), 4326)::geography`).Scan(&got); err != nil {
			t.Fatalf("scan: %v", err)
		}
		if got != (geo.Point{Lat: 22.5177, Lng: 88.3653}) {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("rejects other geometry types", func(t *testing.T) {
		var got geo.Point
		err := pool.QueryRow(ctx, `SELECT ST_GeogFromText('LINESTRING(88.36 22.51, 88.37 22.52)')`).Scan(&got)
		if err == nil {
			t.Fatal("scanned a linestring into a Point")
		}
	})
}

func TestPointValueRejectsInvalidCoordinates(t *testing.T) {
	for _, p := range []geo.Point{
		{Lat: 91, Lng: 0}, {Lat: -91, Lng: 0}, {Lat: 0, Lng: 181}, {Lat: 0, Lng: -181},
		{Lat: math.NaN(), Lng: 0}, {Lat: 0, Lng: math.Inf(1)},
	} {
		if _, err := p.Value(); err == nil {
			t.Errorf("Value accepted %+v", p)
		}
	}
}

func TestPointScanRejectsGarbage(t *testing.T) {
	var p geo.Point
	for _, src := range []any{nil, 42, "not hex", "0101", "01010000", "0101000020E6100000" + "00"} {
		if err := p.Scan(src); err == nil {
			t.Errorf("Scan accepted %v", src)
		}
	}
}

func TestLaunchArea(t *testing.T) {
	inside := map[string]geo.Point{
		"Gariahat":          {Lat: 22.5177, Lng: 88.3653},
		"Howrah station":    {Lat: 22.5839, Lng: 88.3425},
		"Salt Lake Sec V":   {Lat: 22.5760, Lng: 88.4337},
		"New Town":          {Lat: 22.5800, Lng: 88.4700},
		"Behala":            {Lat: 22.4980, Lng: 88.3100},
		"Garia (KMC south)": {Lat: 22.4620, Lng: 88.3930},
	}
	for name, p := range inside {
		if !geo.LaunchArea.Contains(p) {
			t.Errorf("%s %+v should be inside the launch area", name, p)
		}
	}
	outside := map[string]geo.Point{
		"Delhi":       {Lat: 28.6139, Lng: 77.2090},
		"Siliguri":    {Lat: 26.7271, Lng: 88.3953},
		"Durgapur":    {Lat: 23.5204, Lng: 87.3119},
		"Diamond Hbr": {Lat: 22.1910, Lng: 88.1900},
		"Kalyani":     {Lat: 22.9750, Lng: 88.4340},
		"swapped":     {Lat: 88.3653, Lng: 22.5177},
		"NaN":         {Lat: math.NaN(), Lng: 88.3},
	}
	for name, p := range outside {
		if geo.LaunchArea.Contains(p) {
			t.Errorf("%s %+v should be outside the launch area", name, p)
		}
	}
}
