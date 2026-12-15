package orders

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"

	"maach/services/api/internal/dbgen"
)

// Who hears about each step. The test walks every arrow of the machine, plus
// the placing of the order, so a step added later without deciding who is told
// fails here.
func TestWhoIsToldAboutEachStep(t *testing.T) {
	customer, owner := uuid.New(), uuid.New()
	// The longest names and reasons the tables allow, to prove the words fit
	// the notifications columns (title 100, body 400 characters).
	order := dbgen.Order{ID: uuid.New(), Number: "FC-2000000001", CustomerID: customer, VendorID: uuid.New()}
	store := dbgen.Vendor{ID: order.VendorID, OwnerUserID: owner, Name: strings.Repeat("ম", 80)}
	reason := strings.Repeat("ক", 200)

	type step struct{ to, role string }
	steps := map[step]bool{{StatusPlaced, RoleCustomer}: true}
	for m, roles := range allowedMoves {
		for _, role := range roles {
			steps[step{m.to, role}] = true
		}
	}

	// The party who acted is not told; the other is. When neither acted
	// (the system, an admin), both are.
	wantRecipients := func(role string) []uuid.UUID {
		switch role {
		case RoleCustomer:
			return []uuid.UUID{owner}
		case RoleVendor:
			return []uuid.UUID{customer}
		default:
			return []uuid.UUID{customer, owner}
		}
	}

	for s := range steps {
		actor := Actor{Role: s.role}
		got := notices(order, store, s.to, actor, &reason)
		want := wantRecipients(s.role)
		if len(got) != len(want) {
			t.Errorf("%s by %s: %d notices, want %d", s.to, s.role, len(got), len(want))
			continue
		}
		for i, n := range got {
			if n.UserID != want[i] {
				t.Errorf("%s by %s: notice %d goes to the wrong person", s.to, s.role, i)
			}
			if n.Kind == "" || strings.TrimSpace(n.Title) == "" || strings.TrimSpace(n.Body) == "" {
				t.Errorf("%s by %s: empty notice %+v", s.to, s.role, n)
			}
			if utf8.RuneCountInString(n.Title) > 100 || utf8.RuneCountInString(n.Body) > 400 {
				t.Errorf("%s by %s: title %d and body %d characters do not fit", s.to, s.role,
					utf8.RuneCountInString(n.Title), utf8.RuneCountInString(n.Body))
			}
			var data noticeData
			if err := json.Unmarshal(n.Data, &data); err != nil || data.OrderID != order.ID || data.OrderNumber != order.Number || data.Status != s.to {
				t.Errorf("%s by %s: data = %s (%v)", s.to, s.role, n.Data, err)
			}
			audience := AudienceCustomer
			if n.UserID == store.OwnerUserID {
				audience = AudienceStore
			}
			if data.Audience != audience {
				t.Errorf("%s by %s: a notice for the %s is marked for the %s", s.to, s.role, audience, data.Audience)
			}
		}
	}
}

func TestWhatNoticesSay(t *testing.T) {
	order := dbgen.Order{ID: uuid.New(), Number: "FC-20491", CustomerID: uuid.New()}
	store := dbgen.Vendor{OwnerUserID: uuid.New(), Name: "Gariahat Fish Centre"}
	reason := "The catch did not come in"

	tests := []struct {
		name  string
		to    string
		actor Actor
		want  []string // title and body per notice, in order: customer's, then the store's
	}{
		{"placed", StatusPlaced, Actor{Role: RoleCustomer},
			[]string{"New order FC-20491", "Accept or decline within 10 minutes."}},
		{"delivered", StatusDelivered, Actor{Role: RoleVendor},
			[]string{"Delivered", "Order FC-20491 from Gariahat Fish Centre has been delivered. Tell us how it was."}},
		{"declined by the store", StatusDeclined, Actor{Role: RoleVendor},
			[]string{"Order declined", "Gariahat Fish Centre could not take order FC-20491: The catch did not come in"}},
		{"timed out", StatusDeclined, System, []string{
			"Order closed", "Gariahat Fish Centre did not respond in time, so order FC-20491 was closed. You have not been charged.",
			"Order FC-20491 timed out", "It was not accepted within 10 minutes and has been declined.",
		}},
		{"cancelled by the customer", StatusCancelled, Actor{Role: RoleCustomer},
			[]string{"Order FC-20491 cancelled", "The customer cancelled it. The fish is back in your stock."}},
		{"cancelled by an admin", StatusCancelled, Actor{Role: RoleAdmin}, []string{
			"Order cancelled", "Order FC-20491 was cancelled by MAACH support: The catch did not come in",
			"Order FC-20491 cancelled", "MAACH support cancelled it: The catch did not come in",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, n := range notices(order, store, tt.to, tt.actor, &reason) {
				got = append(got, n.Title, n.Body)
			}
			if strings.Join(got, "|") != strings.Join(tt.want, "|") {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}
