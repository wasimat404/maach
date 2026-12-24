package orders

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"maach/services/api/internal/dbgen"
)

// Kinds of notification an order produces, one per status it can reach.
const (
	NoticePlaced         = "order_placed"
	NoticeAccepted       = "order_accepted"
	NoticePreparing      = "order_preparing"
	NoticeReady          = "order_ready"
	NoticeOutForDelivery = "order_out_for_delivery"
	NoticeDelivered      = "order_delivered"
	NoticeDeclined       = "order_declined"
	NoticeCancelled      = "order_cancelled"
)

// Kinds of notification a report of a problem produces.
const (
	// NoticeIssueReported tells a store that a customer found something wrong.
	NoticeIssueReported = "issue_reported"
	// NoticeIssueResolved tells the customer what was decided.
	NoticeIssueResolved = "issue_resolved"
)

// Which side of an order a notice was written for.
const (
	AudienceCustomer = "customer"
	AudienceStore    = "store"
)

// noticeData is what a client needs to open the order a notice is about.
type noticeData struct {
	// Audience says which of the client's screens shows this order: the
	// customer's order page or the store's. One person can be both, a store
	// owner who also buys, and their inbox holds both kinds.
	Audience    string    `json:"audience"`
	OrderID     uuid.UUID `json:"order_id"`
	OrderNumber string    `json:"order_number"`
	Status      string    `json:"status"`
}

// notices says who is told what when an order reaches a status.
//
// The rule is that the two people an order belongs to, its customer and the
// owner of its store, each hear about every step the other one took, and both
// hear about a step neither took (a timeout, an admin's cancellation). Nobody
// is told about what they did themselves.
//
// The words are written here, once, at the moment of the step, and stored. A
// notification is a record of what someone was told, so it does not change if
// the wording does later.
func notices(order dbgen.Order, store dbgen.Vendor, to string, actor Actor, note *string) []dbgen.CreateNotificationsParams {
	data := func(audience string) []byte {
		raw, err := json.Marshal(noticeData{Audience: audience, OrderID: order.ID, OrderNumber: order.Number, Status: to})
		if err != nil {
			// Unreachable: the struct holds an id and three strings.
			panic(fmt.Sprintf("orders: notice data: %v", err))
		}
		return raw
	}
	reason := ""
	if note != nil {
		reason = *note
	}

	var forCustomer, forStore *notice
	switch to {
	case StatusPlaced:
		forStore = &notice{NoticePlaced, "New order " + order.Number,
			fmt.Sprintf("Accept or decline within %d minutes.", int(VendorTimeout.Minutes()))}
	case StatusAccepted:
		forCustomer = &notice{NoticeAccepted, "Order accepted",
			fmt.Sprintf("%s has accepted order %s.", store.Name, order.Number)}
	case StatusPreparing:
		forCustomer = &notice{NoticePreparing, "Your fish is being prepared",
			fmt.Sprintf("%s is preparing order %s.", store.Name, order.Number)}
	case StatusReadyForPickup:
		forCustomer = &notice{NoticeReady, "Order packed",
			fmt.Sprintf("Order %s is packed and about to leave %s.", order.Number, store.Name)}
	case StatusOutForDelivery:
		forCustomer = &notice{NoticeOutForDelivery, "On its way",
			fmt.Sprintf("Order %s from %s is on its way to you.", order.Number, store.Name)}
	case StatusDelivered:
		forCustomer = &notice{NoticeDelivered, "Delivered",
			fmt.Sprintf("Order %s from %s has been delivered. Tell us how it was.", order.Number, store.Name)}
	case StatusDeclined:
		if actor.Role == RoleSystem {
			forCustomer = &notice{NoticeDeclined, "Order closed",
				fmt.Sprintf("%s did not respond in time, so order %s was closed. You have not been charged.", store.Name, order.Number)}
			forStore = &notice{NoticeDeclined, "Order " + order.Number + " timed out",
				fmt.Sprintf("It was not accepted within %d minutes and has been declined.", int(VendorTimeout.Minutes()))}
		} else {
			forCustomer = &notice{NoticeDeclined, "Order declined",
				fmt.Sprintf("%s could not take order %s: %s", store.Name, order.Number, reason)}
		}
	case StatusCancelled:
		if actor.Role == RoleCustomer {
			forStore = &notice{NoticeCancelled, "Order " + order.Number + " cancelled",
				"The customer cancelled it. The fish is back in your stock."}
		} else {
			forCustomer = &notice{NoticeCancelled, "Order cancelled",
				fmt.Sprintf("Order %s was cancelled by MAACH support: %s", order.Number, reason)}
			forStore = &notice{NoticeCancelled, "Order " + order.Number + " cancelled",
				"MAACH support cancelled it: " + reason}
		}
	}

	var out []dbgen.CreateNotificationsParams
	if forCustomer != nil {
		out = append(out, forCustomer.to(order.CustomerID, data(AudienceCustomer)))
	}
	if forStore != nil {
		out = append(out, forStore.to(store.OwnerUserID, data(AudienceStore)))
	}
	return out
}

type notice struct {
	kind, title, body string
}

// orderNoticeData is the data of a notice about an order as it stands,
// written for one side of it.
func orderNoticeData(order dbgen.Order, audience string) []byte {
	raw, err := json.Marshal(noticeData{Audience: audience, OrderID: order.ID, OrderNumber: order.Number, Status: order.Status})
	if err != nil {
		// Unreachable: the struct holds an id and three strings.
		panic(fmt.Sprintf("orders: notice data: %v", err))
	}
	return raw
}

// issueWords is how each kind of problem is put to the store.
var issueWords = map[string]string{
	IssueShortWeight: "the weight was short",
	IssueNotFresh:    "the fish was not fresh",
	IssueWrongItem:   "the wrong fish was sent",
	IssueWrongCut:    "the fish was not cut as asked",
	IssueMissingItem: "something was missing",
	IssueDamaged:     "the fish arrived damaged",
	IssueOther:       "there was a problem",
}

// issueReportedNotice tells the owner of the store that the customer has
// reported a problem with an order of theirs.
func issueReportedNotice(order dbgen.Order, store dbgen.Vendor, kind string) dbgen.CreateNotificationsParams {
	n := notice{NoticeIssueReported, "Problem reported with order " + order.Number,
		fmt.Sprintf("The customer says %s. MAACH support will look at it and may ring you.", issueWords[kind])}
	return n.to(store.OwnerUserID, orderNoticeData(order, AudienceStore))
}

// issueResolvedNotice tells the customer what was decided about their report,
// in the words of whoever decided.
func issueResolvedNotice(order dbgen.Order, resolution string) dbgen.CreateNotificationsParams {
	n := notice{NoticeIssueResolved, "About your report on order " + order.Number, resolution}
	return n.to(order.CustomerID, orderNoticeData(order, AudienceCustomer))
}

func (n notice) to(userID uuid.UUID, data []byte) dbgen.CreateNotificationsParams {
	return dbgen.CreateNotificationsParams{UserID: userID, Kind: n.kind, Title: n.title, Body: n.body, Data: data}
}

// notify writes the notices for a step inside the transaction that takes it,
// and returns their ids for the caller to hand to Service.notified once that
// transaction has committed.
func notify(ctx context.Context, q *dbgen.Queries, rows []dbgen.CreateNotificationsParams) ([]uuid.UUID, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	var err error
	ids := make([]uuid.UUID, 0, len(rows))
	q.CreateNotifications(ctx, rows).QueryRow(func(_ int, id uuid.UUID, rowErr error) {
		if rowErr != nil {
			if err == nil {
				err = fmt.Errorf("orders: write notification: %w", rowErr)
			}
			return
		}
		ids = append(ids, id)
	})
	return ids, err
}
