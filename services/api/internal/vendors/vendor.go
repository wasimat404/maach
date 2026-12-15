// Package vendors owns fish shops: registration, the store profile and the
// middleware that scopes vendor endpoints to the caller's own store.
package vendors

import (
	"time"

	"github.com/google/uuid"

	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/geo"
)

// Store statuses (vendors.status).
const (
	StatusDraft         = "draft"
	StatusPendingReview = "pending_review"
	StatusApproved      = "approved"
	StatusRejected      = "rejected"
	StatusSuspended     = "suspended"
)

// Response is the JSON view of a store, shared by the vendor and admin APIs.
type Response struct {
	ID                     uuid.UUID  `json:"id"`
	Name                   string     `json:"name"`
	Slug                   string     `json:"slug"`
	Description            *string    `json:"description"`
	Phone                  string     `json:"phone"`
	Email                  *string    `json:"email"`
	Line1                  string     `json:"line1"`
	Line2                  *string    `json:"line2"`
	City                   string     `json:"city"`
	Pincode                string     `json:"pincode"`
	Location               geo.Point  `json:"location"`
	DeliveryRadiusM        int32      `json:"delivery_radius_m"`
	AcceptingOrders        bool       `json:"accepting_orders"`
	VacationMode           bool       `json:"vacation_mode"`
	Status                 string     `json:"status"`
	CodEnabled             bool       `json:"cod_enabled"`
	MinOrderPaise          int32      `json:"min_order_paise"`
	DeliveryFeePaise       int32      `json:"delivery_fee_paise"`
	FreeDeliveryAbovePaise *int32     `json:"free_delivery_above_paise"`
	CommissionBps          int32      `json:"commission_bps"`
	RatingCount            int32      `json:"rating_count"`
	RejectedReason         *string    `json:"rejected_reason"`
	ApprovedAt             *time.Time `json:"approved_at"`
	CreatedAt              time.Time  `json:"created_at"`
}

// NewResponse converts a vendors row to its JSON view.
func NewResponse(v dbgen.Vendor) Response {
	return Response{
		ID: v.ID, Name: v.Name, Slug: v.Slug, Description: v.Description, Phone: v.Phone, Email: v.Email,
		Line1: v.Line1, Line2: v.Line2, City: v.City, Pincode: v.Pincode, Location: v.Location,
		DeliveryRadiusM: v.DeliveryRadiusM, AcceptingOrders: v.AcceptingOrders, VacationMode: v.VacationMode,
		Status: v.Status, CodEnabled: v.CodEnabled, MinOrderPaise: v.MinOrderPaise,
		DeliveryFeePaise: v.DeliveryFeePaise, FreeDeliveryAbovePaise: v.FreeDeliveryAbovePaise,
		CommissionBps: v.CommissionBps, RatingCount: v.RatingCount, RejectedReason: v.RejectedReason,
		ApprovedAt: v.ApprovedAt, CreatedAt: v.CreatedAt,
	}
}
