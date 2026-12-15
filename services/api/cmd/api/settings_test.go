package main

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"maach/services/api/internal/vendors"
)

func (a *app) profile(token string) vendors.ProfileResponse {
	a.t.Helper()
	res := a.call(http.MethodGet, "/v1/vendor/profile", token, nil)
	if res.status != http.StatusOK {
		a.t.Fatalf("profile: %d %s", res.status, res.raw)
	}
	var p vendors.ProfileResponse
	res.into(a.t, &p)
	return p
}

func (a *app) patchProfile(token string, body any) (vendors.ProfileResponse, result) {
	a.t.Helper()
	res := a.call(http.MethodPatch, "/v1/vendor/profile", token, body)
	var p vendors.ProfileResponse
	if res.status == http.StatusOK {
		res.into(a.t, &p)
	}
	return p, res
}

func day(weekday int, opens, closes string) map[string]any {
	return map[string]any{"weekday": weekday, "opens": opens, "closes": closes}
}

func TestStoreHours(t *testing.T) {
	a := newApp(t)
	token, _ := a.approvedStore("Hours Fish")

	fresh := a.profile(token)
	if len(fresh.Hours) != 7 || fresh.OpenNow {
		t.Fatalf("new store: %d days, open_now %v", len(fresh.Hours), fresh.OpenNow)
	}
	for i, d := range fresh.Hours {
		if d.Weekday != i || !d.Closed || d.Opens != nil || d.Closes != nil {
			t.Fatalf("new store day %d = %+v, want closed with no times", i, d)
		}
	}

	// Tuesday to Thursday mornings; Sunday explicitly closed.
	got, res := a.patchProfile(token, map[string]any{"hours": []map[string]any{
		day(2, "06:00", "13:00"), day(3, "06:00", "13:00"), day(4, "06:30", "12:30"),
		{"weekday": 0, "closed": true},
	}})
	if res.status != http.StatusOK {
		t.Fatalf("set hours: %d %s", res.status, res.raw)
	}
	if d := got.Hours[4]; d.Closed || *d.Opens != "06:30" || *d.Closes != "12:30" {
		t.Errorf("thursday = %+v", d)
	}
	if d := got.Hours[1]; !d.Closed || d.Opens != nil {
		t.Errorf("monday was never set and should read closed: %+v", d)
	}

	t.Run("days not mentioned are left alone", func(t *testing.T) {
		got, res := a.patchProfile(token, map[string]any{"hours": []map[string]any{day(2, "07:00", "14:00")}})
		if res.status != http.StatusOK || *got.Hours[2].Opens != "07:00" || *got.Hours[3].Opens != "06:00" || *got.Hours[4].Closes != "12:30" {
			t.Fatalf("partial hours: %d %+v", res.status, got.Hours)
		}
	})

	t.Run("a day can be closed without losing its times", func(t *testing.T) {
		got, res := a.patchProfile(token, map[string]any{"hours": []map[string]any{
			{"weekday": 3, "opens": "06:00", "closes": "13:00", "closed": true},
		}})
		if d := got.Hours[3]; res.status != http.StatusOK || !d.Closed || d.Opens == nil || *d.Opens != "06:00" {
			t.Fatalf("closed wednesday: %d %+v", res.status, d)
		}
	})

	t.Run("rejections", func(t *testing.T) {
		cases := map[string]struct {
			hours []map[string]any
			field string
		}{
			"weekday out of range":   {[]map[string]any{day(7, "06:00", "13:00")}, "hours[0].weekday"},
			"no weekday":             {[]map[string]any{{"opens": "06:00", "closes": "13:00"}}, "hours[0].weekday"},
			"same weekday twice":     {[]map[string]any{day(1, "06:00", "13:00"), day(1, "15:00", "20:00")}, "hours[1].weekday"},
			"closes before opening":  {[]map[string]any{day(1, "13:00", "06:00")}, "hours[0]"},
			"zero-length day":        {[]map[string]any{day(1, "06:00", "06:00")}, "hours[0]"},
			"open day with no times": {[]map[string]any{{"weekday": 1}}, "hours[0]"},
			"only one end":           {[]map[string]any{{"weekday": 1, "opens": "06:00"}}, "hours[0]"},
			"12-hour time":           {[]map[string]any{day(1, "6:00 AM", "1:00 PM")}, "hours[0].opens"},
			"hour 24":                {[]map[string]any{day(1, "06:00", "24:00")}, "hours[0].closes"},
			"second good, first bad": {[]map[string]any{day(1, "06:00", "13:00"), day(2, "9", "13:00")}, "hours[1].opens"},
		}
		for name, tt := range cases {
			_, res := a.patchProfile(token, map[string]any{"hours": tt.hours})
			if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields[tt.field] == "" {
				t.Errorf("%s: %d %s, want 422 on %s", name, res.status, res.raw, tt.field)
			}
		}
		eight := make([]map[string]any, 8)
		for i := range eight {
			eight[i] = day(i%7, "06:00", "13:00")
		}
		if _, res := a.patchProfile(token, map[string]any{"hours": eight}); res.status != http.StatusUnprocessableEntity {
			t.Errorf("eight days: %d", res.status)
		}
		// None of the rejected requests may have written anything.
		if after := a.profile(token); *after.Hours[2].Opens != "07:00" || !after.Hours[1].Closed {
			t.Errorf("hours changed by a rejected request: %+v", after.Hours)
		}
	})
}

func TestAcceptingOrdersNeedsAnOpenDay(t *testing.T) {
	a := newApp(t)
	token, _ := a.approvedStore("Switch Fish")

	_, res := a.patchProfile(token, map[string]any{"accepting_orders": true})
	if res.status != http.StatusConflict || res.errorBody(t).Code != "no_open_day" {
		t.Fatalf("switching on with no hours: %d %s", res.status, res.raw)
	}
	if a.profile(token).AcceptingOrders {
		t.Fatal("the refused switch was saved anyway")
	}

	// Hours and the switch in the same request: the check sees the new hours.
	got, res := a.patchProfile(token, map[string]any{
		"accepting_orders": true,
		"hours":            []map[string]any{day(5, "06:00", "13:00")},
	})
	if res.status != http.StatusOK || !got.AcceptingOrders {
		t.Fatalf("hours and switch together: %d %s", res.status, res.raw)
	}

	// Closing the only open day while still switched on is refused, and the
	// whole request is undone: Friday stays open.
	_, res = a.patchProfile(token, map[string]any{
		"delivery_radius_m": 8000,
		"hours":             []map[string]any{{"weekday": 5, "closed": true}},
	})
	if res.status != http.StatusConflict || res.errorBody(t).Code != "no_open_day" {
		t.Fatalf("closing the last open day: %d %s", res.status, res.raw)
	}
	after := a.profile(token)
	if after.Hours[5].Closed || after.DeliveryRadiusM != 5000 || !after.AcceptingOrders {
		t.Fatalf("a refused request was partly applied: %+v", after)
	}

	// Switching off first makes it fine.
	got, res = a.patchProfile(token, map[string]any{
		"accepting_orders": false,
		"hours":            []map[string]any{{"weekday": 5, "closed": true}},
	})
	if res.status != http.StatusOK || got.AcceptingOrders || !got.Hours[5].Closed {
		t.Fatalf("switch off and close: %d %+v", res.status, got)
	}
}

func TestStoreSettings(t *testing.T) {
	a := newApp(t)
	token, store := a.approvedStore("Settings Fish")

	got, res := a.patchProfile(token, map[string]any{
		"delivery_radius_m":         7500,
		"cod_enabled":               false,
		"min_order_paise":           20000,
		"delivery_fee_paise":        3000,
		"free_delivery_above_paise": 60000,
		"vacation_mode":             true,
	})
	if res.status != http.StatusOK {
		t.Fatalf("settings: %d %s", res.status, res.raw)
	}
	if got.DeliveryRadiusM != 7500 || got.CodEnabled || got.MinOrderPaise != 20000 || got.DeliveryFeePaise != 3000 ||
		got.FreeDeliveryAbovePaise == nil || *got.FreeDeliveryAbovePaise != 60000 || !got.VacationMode {
		t.Fatalf("settings = %+v", got.Response)
	}
	if got.ID != store.ID || got.Name != store.Name || got.Slug != store.Slug {
		t.Errorf("identity fields moved: %+v", got.Response)
	}

	t.Run("absent keeps, null clears, zero is a value", func(t *testing.T) {
		got, _ := a.patchProfile(token, map[string]any{"vacation_mode": false})
		if got.FreeDeliveryAbovePaise == nil || got.DeliveryRadiusM != 7500 || got.CodEnabled {
			t.Fatalf("an unrelated patch changed other settings: %+v", got.Response)
		}
		got, _ = a.patchProfile(token, map[string]any{"free_delivery_above_paise": 0})
		if got.FreeDeliveryAbovePaise == nil || *got.FreeDeliveryAbovePaise != 0 {
			t.Fatalf("zero (delivery always free) was not stored: %v", got.FreeDeliveryAbovePaise)
		}
		got, _ = a.patchProfile(token, map[string]any{"free_delivery_above_paise": nil})
		if got.FreeDeliveryAbovePaise != nil {
			t.Fatalf("null did not clear: %v", *got.FreeDeliveryAbovePaise)
		}
		got, _ = a.patchProfile(token, map[string]any{"delivery_fee_paise": 0, "min_order_paise": 0})
		if got.DeliveryFeePaise != 0 || got.MinOrderPaise != 0 {
			t.Fatalf("zero fee and minimum were not stored: %+v", got.Response)
		}
	})

	t.Run("rejections", func(t *testing.T) {
		for field, value := range map[string]any{
			"delivery_radius_m":         499,
			"min_order_paise":           -1,
			"delivery_fee_paise":        50001,
			"free_delivery_above_paise": -1,
		} {
			_, res := a.patchProfile(token, map[string]any{field: value})
			if res.status != http.StatusUnprocessableEntity || res.errorBody(t).Fields[field] == "" {
				t.Errorf("%s=%v: %d %s", field, value, res.status, res.raw)
			}
		}
		_, res := a.patchProfile(token, map[string]any{"delivery_radius_m": 15001})
		if res.status != http.StatusUnprocessableEntity {
			t.Errorf("radius above 15 km: %d", res.status)
		}
		// What a vendor must never be able to set about their own store.
		for _, field := range []string{"status", "commission_bps", "name", "slug", "rating_avg", "approved_at"} {
			if _, res := a.patchProfile(token, map[string]any{field: "x"}); res.status != http.StatusBadRequest {
				t.Errorf("patching %s: %d, want 400 (unknown field)", field, res.status)
			}
		}
	})

	t.Run("open_now is false whenever the store cannot take an order", func(t *testing.T) {
		// Open every day, all day, so that only the switches decide. The
		// boundary cases of the hours themselves are in vendors.TestOpenAt.
		week := make([]map[string]any, 7)
		for i := range week {
			week[i] = day(i, "00:00", "23:59")
		}
		got, res := a.patchProfile(token, map[string]any{"hours": week, "accepting_orders": false, "vacation_mode": false})
		if res.status != http.StatusOK || got.OpenNow {
			t.Fatalf("not accepting orders: %d open_now %v", res.status, got.OpenNow)
		}
		got, _ = a.patchProfile(token, map[string]any{"accepting_orders": true, "vacation_mode": true})
		if got.OpenNow {
			t.Fatal("on holiday but open_now is true")
		}
	})

	t.Run("the write itself refuses a store that is no longer approved", func(t *testing.T) {
		// RequireApproved reads the store before the handler runs, so an admin
		// can suspend it in between. The update re-checks the status in its
		// WHERE clause; calling the service directly is that late moment.
		ctx := context.Background()
		if _, err := a.pool.Exec(ctx, `UPDATE vendors SET status = 'suspended' WHERE id = $1`, store.ID); err != nil {
			t.Fatal(err)
		}
		radius := int32(9000)
		_, _, err := vendors.NewService(a.pool).UpdateSettings(ctx, store.ID, vendors.Settings{
			DeliveryRadiusM: &radius,
			Hours:           []vendors.Day{{Weekday: time.Monday, Closed: true}},
		})
		if !errors.Is(err, vendors.ErrNotApproved) {
			t.Fatalf("err = %v, want ErrNotApproved", err)
		}
		var got int32
		var mondays int
		if err := a.pool.QueryRow(ctx, `
			SELECT delivery_radius_m,
			       (SELECT count(*) FROM vendor_hours WHERE vendor_id = v.id AND weekday = 1 AND closed)
			  FROM vendors v WHERE id = $1`, store.ID).Scan(&got, &mondays); err != nil {
			t.Fatal(err)
		}
		if got == 9000 || mondays != 0 {
			t.Fatalf("a suspended store was changed: radius %d, monday rows %d", got, mondays)
		}

		// And through the API the guard answers first.
		_, res := a.patchProfile(token, map[string]any{"delivery_radius_m": 9000})
		if res.status != http.StatusForbidden || res.errorBody(t).Code != "store_not_approved" {
			t.Fatalf("suspended store over HTTP: %d %s", res.status, res.raw)
		}
	})
}
