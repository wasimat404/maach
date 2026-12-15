package orders

import "testing"

// The machine, written out a second time as a grid: for each status, where
// each kind of actor may take it. The test walks every (from, to, role)
// combination, so an arrow added to or dropped from allowedMoves by accident
// fails here.
func TestTheMachineIsExactlyThis(t *testing.T) {
	all := []string{
		StatusCreated, StatusPlaced, StatusAccepted, StatusPreparing, StatusReadyForPickup,
		StatusOutForDelivery, StatusDelivered, StatusPaymentFailed, StatusDeclined, StatusCancelled,
	}
	roles := []string{RoleCustomer, RoleVendor, RoleAdmin, RoleSystem}

	type from = string
	type role = string
	want := map[from]map[role][]string{
		StatusPlaced: {
			RoleVendor:   {StatusAccepted, StatusDeclined},
			RoleCustomer: {StatusCancelled},
			RoleAdmin:    {StatusCancelled},
			RoleSystem:   {StatusDeclined},
		},
		StatusAccepted: {
			RoleVendor:   {StatusPreparing},
			RoleCustomer: {StatusCancelled},
			RoleAdmin:    {StatusCancelled},
		},
		StatusPreparing: {
			RoleVendor: {StatusReadyForPickup},
			RoleAdmin:  {StatusCancelled},
		},
		StatusReadyForPickup: {
			RoleVendor: {StatusOutForDelivery},
			RoleAdmin:  {StatusCancelled},
		},
		StatusOutForDelivery: {
			RoleVendor: {StatusDelivered},
			RoleAdmin:  {StatusCancelled},
		},
	}

	for _, f := range all {
		for _, to := range all {
			for _, r := range roles {
				expected := false
				for _, allowed := range want[f][r] {
					expected = expected || allowed == to
				}
				if got := mayMove(f, to, r); got != expected {
					t.Errorf("mayMove(%s -> %s as %s) = %v, want %v", f, to, r, got, expected)
				}
			}
		}
	}
}

func TestFinalStatusesHaveNoWayOut(t *testing.T) {
	for m := range allowedMoves {
		if IsFinal(m.from) {
			t.Errorf("%s is final but the machine lets it move to %s", m.from, m.to)
		}
	}
	for _, s := range []string{StatusPlaced, StatusAccepted, StatusPreparing, StatusReadyForPickup, StatusOutForDelivery} {
		if IsFinal(s) {
			t.Errorf("%s is still in flight and must not be final", s)
		}
	}
}

func TestOnlyAnOrderThatFellThroughGivesStockBack(t *testing.T) {
	for _, s := range []string{StatusDeclined, StatusCancelled} {
		if !givesStockBack(s) {
			t.Errorf("%s must return the stock", s)
		}
	}
	for _, s := range []string{StatusPlaced, StatusAccepted, StatusPreparing, StatusReadyForPickup, StatusOutForDelivery, StatusDelivered} {
		if givesStockBack(s) {
			t.Errorf("%s must keep the stock", s)
		}
	}
}
