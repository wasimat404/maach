// Package geo holds the geographic primitives shared by addresses, vendors and
// orders: a point type that round-trips through PostGIS, distance measured the
// way PostGIS measures it, the grid that nearby-store results are cached on,
// and the launch area.
package geo

import (
	"database/sql/driver"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strconv"
)

// Point is a WGS 84 coordinate. It maps to a PostGIS geography(Point, 4326)
// column: it scans the hex EWKB that Postgres returns and is written as EWKT.
type Point struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

// Valid reports whether p is a finite coordinate on the globe.
func (p Point) Valid() bool {
	return !math.IsNaN(p.Lat) && !math.IsNaN(p.Lng) &&
		p.Lat >= -90 && p.Lat <= 90 && p.Lng >= -180 && p.Lng <= 180
}

// Value implements driver.Valuer. PostGIS parses the EWKT text into the column type.
func (p Point) Value() (driver.Value, error) {
	if !p.Valid() {
		return nil, fmt.Errorf("geo: invalid point (%v, %v)", p.Lat, p.Lng)
	}
	return "SRID=4326;POINT(" + strconv.FormatFloat(p.Lng, 'f', -1, 64) + " " + strconv.FormatFloat(p.Lat, 'f', -1, 64) + ")", nil
}

const (
	wkbPoint    = 1
	ewkbSRIDBit = 0x20000000
)

// Scan implements sql.Scanner for the hex-encoded EWKB point that Postgres
// sends for geography values.
func (p *Point) Scan(src any) error {
	var encoded string
	switch v := src.(type) {
	case string:
		encoded = v
	case []byte:
		encoded = string(v)
	case nil:
		return errors.New("geo: cannot scan NULL into Point")
	default:
		return fmt.Errorf("geo: cannot scan %T into Point", src)
	}
	raw, err := hex.DecodeString(encoded)
	if err != nil {
		return fmt.Errorf("geo: point is not hex EWKB: %w", err)
	}
	if len(raw) < 5 {
		return errors.New("geo: EWKB is too short")
	}

	var order binary.ByteOrder
	switch raw[0] {
	case 0:
		order = binary.BigEndian
	case 1:
		order = binary.LittleEndian
	default:
		return fmt.Errorf("geo: unknown EWKB byte order %d", raw[0])
	}
	kind := order.Uint32(raw[1:5])
	body := raw[5:]
	if kind&ewkbSRIDBit != 0 {
		if len(body) < 4 {
			return errors.New("geo: EWKB is too short")
		}
		body = body[4:]
		kind &^= ewkbSRIDBit
	}
	if kind != wkbPoint {
		return fmt.Errorf("geo: expected a 2D point, got EWKB type %#x", kind)
	}
	if len(body) != 16 {
		return fmt.Errorf("geo: point body is %d bytes, want 16", len(body))
	}
	p.Lng = math.Float64frombits(order.Uint64(body[0:8]))
	p.Lat = math.Float64frombits(order.Uint64(body[8:16]))
	return nil
}

// LaunchArea is the region MAACH serves at launch: Kolkata Municipal
// Corporation plus Howrah, Salt Lake and New Town (handoff OPEN item 6).
//
// It is a bounding box, not ward polygons, so it also admits a margin of
// neighbouring localities. That is deliberate for now: the box only needs to
// keep out addresses that are plainly in another city.
var LaunchArea = Bounds{MinLat: 22.40, MaxLat: 22.70, MinLng: 88.20, MaxLng: 88.55}

// LaunchAreaName says where LaunchArea is, for messages shown to people.
const LaunchAreaName = "Kolkata, Howrah, Salt Lake and New Town"

// Bounds is a latitude/longitude bounding box.
type Bounds struct {
	MinLat, MaxLat, MinLng, MaxLng float64
}

// Contains reports whether p lies inside the box (edges included).
func (b Bounds) Contains(p Point) bool {
	return p.Valid() && p.Lat >= b.MinLat && p.Lat <= b.MaxLat && p.Lng >= b.MinLng && p.Lng <= b.MaxLng
}
