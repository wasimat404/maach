// Package orders takes a cart to a delivered order: it prices the cart from the
// store's listings, takes the stock, and moves the order through its statuses,
// writing down every step.
package orders

import (
	"github.com/google/uuid"

	"maach/services/api/internal/dbgen"
)

// Order statuses (orders.status). The machine is in docs/HANDOFF.md section 5.
//
// StatusCreated and StatusPaymentFailed belong to online payment: an order
// waits in created while the customer pays and falls to payment_failed if they
// do not. Nothing reaches either until online payment is switched on, so the
// table below has no moves into or out of them yet.
const (
	StatusCreated        = "created"
	StatusPlaced         = "placed"
	StatusAccepted       = "accepted"
	StatusPreparing      = "preparing"
	StatusReadyForPickup = "ready_for_pickup"
	StatusOutForDelivery = "out_for_delivery"
	StatusDelivered      = "delivered"
	StatusPaymentFailed  = "payment_failed"
	StatusDeclined       = "declined"
	StatusCancelled      = "cancelled"
)

// The capacity in which someone changes an order (order_events.actor_role).
// It is not the account's role: a store owner buying fish from another store
// is that order's customer.
const (
	RoleCustomer = "customer"
	RoleVendor   = "vendor"
	RoleAdmin    = "admin"
	// RoleSystem is the platform itself: a timeout nobody pressed a button for.
	RoleSystem = "system"
)

// Actor is who is changing an order, and in what capacity.
type Actor struct {
	Role string
	// UserID is the account acting. Zero for the system.
	UserID uuid.UUID
	// VendorID is the store a vendor actor runs. Zero for everyone else.
	VendorID uuid.UUID
}

// AsCustomer is the actor for the person who placed an order.
func AsCustomer(userID uuid.UUID) Actor { return Actor{Role: RoleCustomer, UserID: userID} }

// AsVendor is the actor for the owner of a store.
func AsVendor(userID, vendorID uuid.UUID) Actor {
	return Actor{Role: RoleVendor, UserID: userID, VendorID: vendorID}
}

// AsAdmin is the actor for a platform admin.
func AsAdmin(userID uuid.UUID) Actor { return Actor{Role: RoleAdmin, UserID: userID} }

// System is the actor for changes made by the platform itself.
var System = Actor{Role: RoleSystem}

// mayRead reports whether an order is this actor's business at all: a customer
// sees the orders they placed, a store the orders placed with it, and admins
// and the system everything.
func (a Actor) mayRead(o dbgen.Order) bool {
	switch a.Role {
	case RoleCustomer:
		return o.CustomerID == a.UserID
	case RoleVendor:
		return o.VendorID == a.VendorID
	case RoleAdmin, RoleSystem:
		return true
	}
	return false
}

// move is one arrow of the machine.
type move struct{ from, to string }

// allowedMoves is the whole machine: every arrow, and who may follow it. A
// status change that is not in this table does not happen.
//
// The store works an order forward one step at a time. The customer may back
// out until the store starts cutting fish. An admin may cancel anything that
// is still in flight. The system declines an order the store never answered.
var allowedMoves = map[move][]string{
	{StatusPlaced, StatusAccepted}:  {RoleVendor},
	{StatusPlaced, StatusDeclined}:  {RoleVendor, RoleSystem},
	{StatusPlaced, StatusCancelled}: {RoleCustomer, RoleAdmin},

	{StatusAccepted, StatusPreparing}: {RoleVendor},
	{StatusAccepted, StatusCancelled}: {RoleCustomer, RoleAdmin},

	{StatusPreparing, StatusReadyForPickup}: {RoleVendor},
	{StatusPreparing, StatusCancelled}:      {RoleAdmin},

	{StatusReadyForPickup, StatusOutForDelivery}: {RoleVendor},
	{StatusReadyForPickup, StatusCancelled}:      {RoleAdmin},

	{StatusOutForDelivery, StatusDelivered}: {RoleVendor},
	{StatusOutForDelivery, StatusCancelled}: {RoleAdmin},
}

// mayMove reports whether the machine has an arrow from one status to the
// other that this kind of actor may follow.
func mayMove(from, to, role string) bool {
	for _, allowed := range allowedMoves[move{from, to}] {
		if allowed == role {
			return true
		}
	}
	return false
}

// givesStockBack reports whether an order reaching this status returns the
// fish it was holding to the store's stock.
func givesStockBack(status string) bool {
	return status == StatusDeclined || status == StatusCancelled
}

// IsFinal reports whether an order in this status can still change.
func IsFinal(status string) bool {
	switch status {
	case StatusDelivered, StatusPaymentFailed, StatusDeclined, StatusCancelled:
		return true
	}
	return false
}
