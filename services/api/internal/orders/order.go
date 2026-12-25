package orders

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"maach/services/api/internal/catalog"
	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/geo"
	"maach/services/api/internal/i18n"
	"maach/services/api/internal/inventory"
)

// Payment methods (orders.payment_method) and statuses (orders.payment_status).
// See the column comments in migration 00010.
const (
	PaymentCOD      = "cod"
	PaymentRazorpay = "razorpay"

	// PaymentCODDue is cash still to be collected, or collected and not yet
	// recorded: a delivered order stays here until RecordCash.
	PaymentCODDue = "cod_due"
	// PaymentCODShort is cash recorded as less than the bill.
	PaymentCODShort = "cod_short"
	PaymentPaid     = "paid"
	PaymentVoid     = "void"
)

// AddressSnapshot is the delivery address as it stood when the order was
// placed, stored on the order itself (orders.address_snapshot).
type AddressSnapshot struct {
	Label    string    `json:"label"`
	Line1    string    `json:"line1"`
	Line2    *string   `json:"line2"`
	Landmark *string   `json:"landmark"`
	City     string    `json:"city"`
	Pincode  string    `json:"pincode"`
	Location geo.Point `json:"location"`
}

func snapshotOf(a dbgen.Address) AddressSnapshot {
	return AddressSnapshot{
		Label: a.Label, Line1: a.Line1, Line2: a.Line2, Landmark: a.Landmark,
		City: a.City, Pincode: a.Pincode, Location: a.Location,
	}
}

// Summary is an order with its lines and the two parties to it.
type Summary struct {
	dbgen.Order
	Items   []dbgen.ListOrderItemsRow
	Parties dbgen.ListPartiesForOrdersRow
	// UsualDeliveryMinutes is how long the order's store usually takes to
	// deliver, nil if that cannot be said.
	UsualDeliveryMinutes *int16
	// Review is nil until the customer has reviewed the order.
	Review *Reviewed
	// Issue is nil unless the customer has reported a problem with the order.
	Issue *Reported
	// Cash is nil until the cash for the order has been recorded as taken.
	Cash *Cash
}

// Detail is a Summary with the order's history.
type Detail struct {
	Summary
	Events []dbgen.OrderEvent
}

// StoreResponse is the store an order is from, as much as a customer needs to
// find its page or ring it.
type StoreResponse struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Slug  string    `json:"slug"`
	Phone string    `json:"phone"`
	// UsualDeliveryMinutes is how long the store usually takes from an order
	// being placed to its arriving, measured from its recent deliveries. Null
	// when there are too few to say.
	UsualDeliveryMinutes *int16 `json:"usual_delivery_minutes"`
}

// ItemResponse is one line of an order as JSON.
type ItemResponse struct {
	VendorItemID uuid.UUID `json:"vendor_item_id"`
	// Fish is which fish the line is of, for its picture and its kind.
	Fish                   catalog.FishResponse `json:"fish"`
	Names                  i18n.Names           `json:"names"`
	CutCode                string               `json:"cut_code"`
	CutNames               i18n.Names           `json:"cut_names"`
	QuantityGrams          int32                `json:"quantity_grams"`
	PricePerKgPaise        int32                `json:"price_per_kg_paise"`
	CutSurchargePerKgPaise int32                `json:"cut_surcharge_per_kg_paise"`
	LineTotalPaise         int64                `json:"line_total_paise"`
	// AfterCutPercent and PiecesPerKg are the store's estimates of what the
	// cut leaves of the weight paid for and how many pieces a kilogram makes,
	// as they stood when the line was priced. Null where the store gave none.
	AfterCutPercent *inventory.Span `json:"after_cut_percent"`
	PiecesPerKg     *inventory.Span `json:"pieces_per_kg"`
}

// EventResponse is one step of an order's history as JSON. It says what
// happened and in what capacity someone did it, never which account.
type EventResponse struct {
	ID         int64     `json:"id"`
	FromStatus *string   `json:"from_status"`
	ToStatus   string    `json:"to_status"`
	ActorRole  string    `json:"actor_role"`
	Note       *string   `json:"note"`
	CreatedAt  time.Time `json:"created_at"`
}

// NewEventResponse converts an event to its JSON view.
func NewEventResponse(e dbgen.OrderEvent) EventResponse {
	return EventResponse{
		ID: e.ID, FromStatus: e.FromStatus, ToStatus: e.ToStatus,
		ActorRole: e.ActorRole, Note: e.Note, CreatedAt: e.CreatedAt,
	}
}

// Response is an order as JSON, the same for the customer, the store and an
// admin. All three are party to it: the store delivers the order itself, so it
// needs the address and the customer's number as much as the customer does.
// Events is present on a single order and absent in lists.
type Response struct {
	ID               uuid.UUID       `json:"id"`
	Number           string          `json:"number"`
	Store            StoreResponse   `json:"store"`
	CustomerPhone    *string         `json:"customer_phone"`
	Status           string          `json:"status"`
	PaymentMethod    string          `json:"payment_method"`
	PaymentStatus    string          `json:"payment_status"`
	SubtotalPaise    int32           `json:"subtotal_paise"`
	CuttingPaise     int32           `json:"cutting_paise"`
	DeliveryFeePaise int32           `json:"delivery_fee_paise"`
	DiscountPaise    int32           `json:"discount_paise"`
	TotalPaise       int32           `json:"total_paise"`
	Address          json.RawMessage `json:"address"`
	CustomerNote     *string         `json:"customer_note"`
	DeclineReason    *string         `json:"decline_reason"`
	PlacedAt         *time.Time      `json:"placed_at"`
	AcceptedAt       *time.Time      `json:"accepted_at"`
	ReadyAt          *time.Time      `json:"ready_at"`
	PickedUpAt       *time.Time      `json:"picked_up_at"`
	DeliveredAt      *time.Time      `json:"delivered_at"`
	CancelledAt      *time.Time      `json:"cancelled_at"`
	CreatedAt        time.Time       `json:"created_at"`
	Items            []ItemResponse  `json:"items"`
	Review           *ReviewResponse `json:"review"`
	// Issue is the problem the customer reported with the order, if they did.
	// The customer, the store and an admin all see it.
	Issue *IssueResponse `json:"issue"`
	// Cash is what was collected for a cash order, once whoever took it has
	// said. Null before that, and always for an order paid for online.
	Cash   *CashResponse   `json:"cash"`
	Events []EventResponse `json:"events,omitempty"`
}

// NewResponse converts an order with its lines to its JSON view.
func NewResponse(s Summary) Response {
	o := s.Order
	res := Response{
		ID: o.ID, Number: o.Number,
		Store: StoreResponse{
			ID: o.VendorID, Name: s.Parties.VendorName, Slug: s.Parties.VendorSlug, Phone: s.Parties.VendorPhone,
			UsualDeliveryMinutes: s.UsualDeliveryMinutes,
		},
		CustomerPhone: s.Parties.CustomerPhone,
		Status:        o.Status, PaymentMethod: o.PaymentMethod, PaymentStatus: o.PaymentStatus,
		SubtotalPaise: o.SubtotalPaise, CuttingPaise: o.CuttingPaise,
		DeliveryFeePaise: o.DeliveryFeePaise, DiscountPaise: o.DiscountPaise, TotalPaise: o.TotalPaise,
		Address:      json.RawMessage(o.AddressSnapshot),
		CustomerNote: o.CustomerNote, DeclineReason: o.DeclineReason,
		PlacedAt: o.PlacedAt, AcceptedAt: o.AcceptedAt, ReadyAt: o.ReadyAt,
		PickedUpAt: o.PickedUpAt, DeliveredAt: o.DeliveredAt, CancelledAt: o.CancelledAt,
		CreatedAt: o.CreatedAt,
		Items:     make([]ItemResponse, len(s.Items)),
	}
	for i, row := range s.Items {
		it := row.OrderItem
		res.Items[i] = ItemResponse{
			VendorItemID: it.VendorItemID, Fish: catalog.NewFishResponse(row.Fish),
			Names: it.FishNameSnapshot, CutCode: it.CutCode, CutNames: row.CutNames,
			QuantityGrams: it.QuantityGrams, PricePerKgPaise: it.PricePerKgPaise,
			CutSurchargePerKgPaise: it.CutSurchargePerKgPaise, LineTotalPaise: int64(it.LineTotalPaise),
			AfterCutPercent: inventory.SpanFrom(it.AfterCutMinPercent, it.AfterCutMaxPercent),
			PiecesPerKg:     inventory.SpanFrom(it.PiecesPerKgMin, it.PiecesPerKgMax),
		}
	}
	if s.Review != nil {
		res.Review = newReviewResponse(*s.Review)
	}
	if s.Issue != nil {
		res.Issue = newIssueResponse(*s.Issue)
	}
	if s.Cash != nil {
		res.Cash = newCashResponse(*s.Cash)
	}
	return res
}

// NewDetailResponse converts an order with its lines and history.
func NewDetailResponse(d Detail) Response {
	res := NewResponse(d.Summary)
	res.Events = make([]EventResponse, len(d.Events))
	for i, e := range d.Events {
		res.Events[i] = NewEventResponse(e)
	}
	return res
}
