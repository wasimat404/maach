package vendors_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/vendors"
)

func TestParseClock(t *testing.T) {
	valid := map[string]vendors.Clock{"00:00": 0, "06:30": 390, "13:05": 785, "23:59": 1439}
	for in, want := range valid {
		got, err := vendors.ParseClock(in)
		if err != nil || got != want {
			t.Errorf("ParseClock(%q) = (%d, %v), want %d", in, got, err, want)
		}
		if got.String() != in {
			t.Errorf("Clock(%d).String() = %q, want %q", got, got.String(), in)
		}
	}
	for _, in := range []string{"", "6:30", "06:3", "24:00", "12:60", "0630", "06-30", "ab:cd", "06:30:00", " 6:30", "+6:30"} {
		if _, err := vendors.ParseClock(in); !errors.Is(err, vendors.ErrBadClock) {
			t.Errorf("ParseClock(%q) err = %v, want ErrBadClock", in, err)
		}
	}
}

func pgTime(hour, minute int) pgtype.Time {
	return pgtype.Time{Microseconds: int64(hour*60+minute) * 60_000_000, Valid: true}
}

func TestOpenAt(t *testing.T) {
	// Tuesday 06:00 to 13:00, Wednesday marked closed but with times kept,
	// nothing at all for the other days.
	hours := []dbgen.VendorHour{
		{Weekday: int16(time.Tuesday), Opens: pgTime(6, 0), Closes: pgTime(13, 0)},
		{Weekday: int16(time.Wednesday), Opens: pgTime(6, 0), Closes: pgTime(13, 0), Closed: true},
	}
	ist := func(day, hour, minute int) time.Time {
		return time.Date(2026, time.December, day, hour, minute, 0, 0, vendors.IST)
	}
	// 15 December 2026 is a Tuesday.
	cases := []struct {
		name string
		at   time.Time
		want bool
	}{
		{"a minute before opening", ist(15, 5, 59), false},
		{"opening minute", ist(15, 6, 0), true},
		{"mid-morning", ist(15, 9, 30), true},
		{"last minute", ist(15, 12, 59), true},
		{"closing minute", ist(15, 13, 0), false},
		{"evening", ist(15, 19, 0), false},
		{"closed day inside its usual times", ist(16, 9, 0), false},
		{"day with no hours", ist(17, 9, 0), false},
		// 02:00 UTC on Tuesday is 07:30 IST on Tuesday: open.
		{"instant given in UTC", time.Date(2026, time.December, 15, 2, 0, 0, 0, time.UTC), true},
		// 20:00 UTC on Monday is 01:30 IST on Tuesday: the right day, but closed.
		{"UTC evening is the next morning in India", time.Date(2026, time.December, 14, 20, 0, 0, 0, time.UTC), false},
		// 02:00 UTC on Wednesday must not be read as Tuesday.
		{"UTC day boundary", time.Date(2026, time.December, 16, 2, 0, 0, 0, time.UTC), false},
	}
	for _, tt := range cases {
		if got := vendors.OpenAt(hours, tt.at); got != tt.want {
			t.Errorf("%s: OpenAt = %v, want %v", tt.name, got, tt.want)
		}
	}
	if vendors.OpenAt(nil, ist(15, 9, 0)) {
		t.Error("a store with no hours must be closed")
	}
}

func TestNewWeekResponseFillsMissingDaysAsClosed(t *testing.T) {
	week := vendors.NewWeekResponse([]dbgen.VendorHour{
		{Weekday: 2, Opens: pgTime(6, 0), Closes: pgTime(13, 30)},
	})
	if len(week) != 7 {
		t.Fatalf("week has %d days", len(week))
	}
	for i, day := range week {
		if day.Weekday != i {
			t.Fatalf("day %d has weekday %d", i, day.Weekday)
		}
		if i == 2 {
			if day.Closed || day.Opens == nil || *day.Opens != "06:00" || day.Closes == nil || *day.Closes != "13:30" {
				t.Errorf("tuesday = %+v", day)
			}
			continue
		}
		if !day.Closed || day.Opens != nil || day.Closes != nil {
			t.Errorf("day %d = %+v, want closed with no times", i, day)
		}
	}
}

func TestNextOpening(t *testing.T) {
	// Tuesday and Thursday mornings. Wednesday keeps its times but is closed.
	week := vendors.WeekFrom([]dbgen.VendorHour{
		{Weekday: int16(time.Tuesday), Opens: pgTime(6, 0), Closes: pgTime(13, 0)},
		{Weekday: int16(time.Wednesday), Opens: pgTime(6, 0), Closes: pgTime(13, 0), Closed: true},
		{Weekday: int16(time.Thursday), Opens: pgTime(7, 30), Closes: pgTime(12, 0)},
	})
	// 15 December 2026 is a Tuesday.
	ist := func(day, hour, minute int) time.Time {
		return time.Date(2026, time.December, day, hour, minute, 0, 0, vendors.IST)
	}
	cases := []struct {
		name string
		at   time.Time
		want time.Time
	}{
		{"before opening, the same day", ist(15, 5, 0), ist(15, 6, 0)},
		{"the opening minute itself is not 'after'", ist(15, 6, 0), ist(17, 7, 30)},
		{"while open, the next day of trading", ist(15, 9, 0), ist(17, 7, 30)},
		{"after closing, skipping the closed Wednesday", ist(15, 14, 0), ist(17, 7, 30)},
		{"on the closed day", ist(16, 9, 0), ist(17, 7, 30)},
		{"after the week's last opening, next Tuesday", ist(17, 8, 0), ist(22, 6, 0)},
		{"on a day with no hours", ist(20, 10, 0), ist(22, 6, 0)},
		// 23:00 UTC on Monday is 04:30 IST on Tuesday, so the store opens the same Indian day.
		{"instant given in UTC", time.Date(2026, time.December, 14, 23, 0, 0, 0, time.UTC), ist(15, 6, 0)},
	}
	for _, tt := range cases {
		got, ok := week.NextOpening(tt.at)
		if !ok || !got.Equal(tt.want) {
			t.Errorf("%s: NextOpening = %v (%v), want %v", tt.name, got, ok, tt.want)
		}
	}

	// A store that opens one day a week, asked just after it opened today.
	weekly := vendors.WeekFrom([]dbgen.VendorHour{{Weekday: int16(time.Tuesday), Opens: pgTime(6, 0), Closes: pgTime(13, 0)}})
	if got, ok := weekly.NextOpening(ist(15, 6, 1)); !ok || !got.Equal(ist(22, 6, 0)) {
		t.Errorf("once-a-week store: NextOpening = %v (%v), want next Tuesday 06:00", got, ok)
	}

	if _, ok := (vendors.Week{}).NextOpening(ist(15, 9, 0)); ok {
		t.Error("a store with no open day has no next opening")
	}
}

func TestWeekSurvivesTheCache(t *testing.T) {
	week := vendors.WeekFrom([]dbgen.VendorHour{
		{Weekday: int16(time.Tuesday), Opens: pgTime(6, 0), Closes: pgTime(13, 0)},
	})
	encoded, err := json.Marshal(week)
	if err != nil {
		t.Fatal(err)
	}
	var decoded vendors.Week
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, time.December, 15, 9, 0, 0, 0, vendors.IST)
	if !decoded.OpenAt(at) || decoded[time.Wednesday] != nil || *decoded[time.Tuesday] != *week[time.Tuesday] {
		t.Errorf("week changed across JSON: %s", encoded)
	}
}
