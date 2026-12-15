package orders

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/i18n"
	"maach/services/api/internal/platform/httpx"
	"maach/services/api/internal/vendors"
)

// MaxLowStockItems is how many low-stock listings the stats carry. A store
// with more than this running out has a longer list to look at than a
// dashboard should hold; the inventory screen has them all.
const MaxLowStockItems = 20

// Stats is a store's day at a glance.
type Stats struct {
	Day      time.Time // midnight, Indian time, that "today" is counted from
	Orders   dbgen.VendorOrderStatsRow
	LowStock []dbgen.ListLowStockItemsRow
}

// StatsFor counts a store's open orders, what it received and delivered
// today, and the listings that are running out. "Today" starts at midnight in
// India, whatever zone the server keeps.
func (s *Service) StatsFor(ctx context.Context, vendorID uuid.UUID) (Stats, error) {
	local := s.now().In(vendors.IST)
	midnight := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, vendors.IST)

	counts, err := s.q.VendorOrderStats(ctx, dbgen.VendorOrderStatsParams{VendorID: vendorID, Since: &midnight})
	if err != nil {
		return Stats{}, fmt.Errorf("orders: stats: %w", err)
	}
	low, err := s.q.ListLowStockItems(ctx, dbgen.ListLowStockItemsParams{VendorID: vendorID, MaxItems: MaxLowStockItems})
	if err != nil {
		return Stats{}, fmt.Errorf("orders: low stock: %w", err)
	}
	return Stats{Day: midnight, Orders: counts, LowStock: low}, nil
}

// StatsResponse is the store dashboard's numbers as JSON.
type StatsResponse struct {
	// Since is the midnight that today's figures are counted from.
	Since time.Time `json:"since"`
	// AwaitingCount is orders waiting for the store to accept or decline.
	AwaitingCount int32 `json:"awaiting_count"`
	// InProgressCount is orders accepted and not yet delivered.
	InProgressCount int32 `json:"in_progress_count"`
	// ReceivedToday counts every order placed today, whatever became of it.
	ReceivedToday  int32 `json:"received_today"`
	DeliveredToday int32 `json:"delivered_today"`
	// RevenueTodayPaise is the total of the orders delivered today.
	RevenueTodayPaise int64              `json:"revenue_today_paise"`
	LowStock          []LowStockResponse `json:"low_stock"`
}

// LowStockResponse is a listing that is running out.
type LowStockResponse struct {
	ID            uuid.UUID  `json:"id"`
	Names         i18n.Names `json:"names"`
	Status        string     `json:"status"`
	StockGrams    int32      `json:"stock_grams"`
	MinOrderGrams int32      `json:"min_order_grams"`
}

// Stats answers GET /v1/vendor/stats for the caller's store.
func (h *Handler) Stats(w http.ResponseWriter, r *http.Request) {
	who, ok := storeOwner(r)
	if !ok {
		httpx.WriteError(w, r, http.StatusForbidden, "forbidden", "this account cannot do that")
		return
	}
	stats, err := h.svc.StatsFor(r.Context(), who.VendorID)
	if err != nil {
		httpx.WriteInternal(w, r, h.log, "store stats", err)
		return
	}
	res := StatsResponse{
		Since:         stats.Day,
		AwaitingCount: stats.Orders.Awaiting, InProgressCount: stats.Orders.InProgress,
		ReceivedToday: stats.Orders.Received, DeliveredToday: stats.Orders.Delivered,
		RevenueTodayPaise: stats.Orders.RevenuePaise,
		LowStock:          make([]LowStockResponse, len(stats.LowStock)),
	}
	for i, row := range stats.LowStock {
		names := row.FishNames
		if len(row.VendorItem.NamesOverride) > 0 {
			names = row.VendorItem.NamesOverride
		}
		res.LowStock[i] = LowStockResponse{
			ID: row.VendorItem.ID, Names: names, Status: row.VendorItem.Status,
			StockGrams: row.VendorItem.StockGrams, MinOrderGrams: row.VendorItem.MinOrderGrams,
		}
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}
