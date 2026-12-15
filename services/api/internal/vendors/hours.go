package vendors

import (
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"maach/services/api/internal/dbgen"
)

// IST is the zone store hours are kept in. India has one time zone and no
// daylight saving, so a fixed offset is exact and needs no zone database.
var IST = time.FixedZone("IST", 5*60*60+30*60)

// Clock is a wall-clock time of day in minutes after midnight.
type Clock int

// ErrBadClock means a time of day was not written as HH:MM.
var ErrBadClock = errors.New("vendors: time must be HH:MM, 00:00 to 23:59")

// ParseClock reads "06:30". The format is strict (two digits each side) so
// that what the vendor app sends and what the API echoes back are identical.
func ParseClock(s string) (Clock, error) {
	if len(s) != 5 || s[2] != ':' {
		return 0, ErrBadClock
	}
	for _, i := range []int{0, 1, 3, 4} {
		if s[i] < '0' || s[i] > '9' {
			return 0, ErrBadClock
		}
	}
	hour := int(s[0]-'0')*10 + int(s[1]-'0')
	minute := int(s[3]-'0')*10 + int(s[4]-'0')
	if hour > 23 || minute > 59 {
		return 0, ErrBadClock
	}
	return Clock(hour*60 + minute), nil
}

func (c Clock) String() string {
	return fmt.Sprintf("%02d:%02d", int(c)/60, int(c)%60)
}

func (c Clock) pg() pgtype.Time {
	return pgtype.Time{Microseconds: int64(c) * int64(time.Minute/time.Microsecond), Valid: true}
}

func clockFrom(t pgtype.Time) *Clock {
	if !t.Valid {
		return nil
	}
	c := Clock(t.Microseconds / int64(time.Minute/time.Microsecond))
	return &c
}

// Day is one weekday of a store's opening hours. A closed day may still carry
// its usual times, so that reopening it does not lose them.
type Day struct {
	Weekday time.Weekday
	Closed  bool
	Opens   *Clock
	Closes  *Clock
}

// ErrBadHours means a day is open without valid times, or closes before it opens.
var ErrBadHours = errors.New("vendors: an open day needs opens before closes")

func (d Day) validate() error {
	if d.Weekday < time.Sunday || d.Weekday > time.Saturday {
		return ErrBadHours
	}
	switch {
	case d.Opens != nil && d.Closes != nil:
		if *d.Opens >= *d.Closes {
			return ErrBadHours
		}
	case d.Opens != nil || d.Closes != nil:
		// Half a pair is never meaningful, open or closed.
		return ErrBadHours
	case !d.Closed:
		return ErrBadHours
	}
	return nil
}

// Span is the part of a day a store is open: from Opens up to, but not
// including, Closes.
type Span struct {
	Opens  Clock `json:"opens"`
	Closes Clock `json:"closes"`
}

// Week is a store's opening hours, indexed by time.Weekday. A nil day is
// closed. It holds nothing but the hours, so it can be cached and asked about
// any instant later.
type Week [7]*Span

// WeekFrom builds a Week from stored rows. A weekday without a row is closed,
// and so is a day flagged closed, whatever times it still carries.
func WeekFrom(hours []dbgen.VendorHour) Week {
	var week Week
	for _, h := range hours {
		opens, closes := clockFrom(h.Opens), clockFrom(h.Closes)
		if h.Closed || opens == nil || closes == nil || h.Weekday < 0 || int(h.Weekday) >= len(week) {
			continue
		}
		week[h.Weekday] = &Span{Opens: *opens, Closes: *closes}
	}
	return week
}

// OpenAt reports whether the store is open at the instant t. The closing
// minute itself is closed: 06:00 to 13:00 means the last order is taken at
// 12:59.
func (w Week) OpenAt(t time.Time) bool {
	local := t.In(IST)
	span := w[local.Weekday()]
	if span == nil {
		return false
	}
	now := Clock(local.Hour()*60 + local.Minute())
	return span.Opens <= now && now < span.Closes
}

// NextOpening returns the first time after t at which the store opens, and
// false if it has no open day at all. While the store is open, that is the
// start of its next day of trading, not the one in progress.
func (w Week) NextOpening(t time.Time) (time.Time, bool) {
	local := t.In(IST)
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, IST)
	// Seven days ahead is today's weekday again, for the store that opens once
	// a week and has already opened today.
	for ahead := 0; ahead <= 7; ahead++ {
		day := midnight.AddDate(0, 0, ahead)
		span := w[day.Weekday()]
		if span == nil {
			continue
		}
		if opening := day.Add(time.Duration(span.Opens) * time.Minute); opening.After(t) {
			return opening, true
		}
	}
	return time.Time{}, false
}

// Response lays the week out for an API response, Sunday first. A closed day
// carries no times.
func (w Week) Response() []HoursResponse {
	days := make([]HoursResponse, len(w))
	for i, span := range w {
		days[i] = HoursResponse{Weekday: i, Closed: span == nil}
		if span != nil {
			opens, closes := span.Opens.String(), span.Closes.String()
			days[i].Opens, days[i].Closes = &opens, &closes
		}
	}
	return days
}

// OpenAt reports whether the given stored hours have the store open at t.
func OpenAt(hours []dbgen.VendorHour, t time.Time) bool {
	return WeekFrom(hours).OpenAt(t)
}

// HoursResponse is the JSON view of one weekday. weekday 0 is Sunday.
type HoursResponse struct {
	Weekday int     `json:"weekday"`
	Opens   *string `json:"opens"`
	Closes  *string `json:"closes"`
	Closed  bool    `json:"closed"`
}

// NewWeekResponse lays stored hours out as a full week, Sunday first. Days the
// vendor has never set are shown closed, which is how they behave.
func NewWeekResponse(hours []dbgen.VendorHour) []HoursResponse {
	week := make([]HoursResponse, 7)
	for i := range week {
		week[i] = HoursResponse{Weekday: i, Closed: true}
	}
	for _, h := range hours {
		day := HoursResponse{Weekday: int(h.Weekday), Closed: h.Closed}
		if c := clockFrom(h.Opens); c != nil {
			s := c.String()
			day.Opens = &s
		}
		if c := clockFrom(h.Closes); c != nil {
			s := c.String()
			day.Closes = &s
		}
		week[h.Weekday] = day
	}
	return week
}
