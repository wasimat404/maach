package orders

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"maach/services/api/internal/dbgen"
)

// Reviewing an order: why it can be refused.
var (
	ErrNotDelivered    = errors.New("orders: only a delivered order can be reviewed")
	ErrAlreadyReviewed = errors.New("orders: the order has been reviewed already")
)

// MaxReviewLength is the most text a review may carry, in characters.
const MaxReviewLength = 1000

// ReviewResponse is a review as JSON, as it appears on its order.
type ReviewResponse struct {
	Rating    int16     `json:"rating"`
	Text      *string   `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}

// Review records what the customer thought of a delivered order, once, and
// brings the store's rating up to date in the same transaction.
//
// The order is locked while this runs, so two submissions for one order are
// decided one after the other and the second is told it is too late. The
// store's row is locked as well, because its rating is recomputed from all its
// reviews: without that, two reviews of the same store written at the same
// moment would each compute a rating that leaves the other out.
func (s *Service) Review(ctx context.Context, customerID, orderID uuid.UUID, rating int16, text *string) (Detail, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)

		order, err := q.LockOrder(ctx, orderID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		// Only the person who ordered may review; to anyone else there is no
		// such order.
		if order.CustomerID != customerID {
			return ErrNotFound
		}
		if order.Status != StatusDelivered {
			return ErrNotDelivered
		}

		if err := q.LockVendorForRating(ctx, order.VendorID); err != nil {
			return err
		}
		if _, err := q.CreateReview(ctx, dbgen.CreateReviewParams{
			OrderID: orderID, CustomerID: customerID, VendorID: order.VendorID, Rating: rating, Text: text,
		}); err != nil {
			return err
		}
		return q.RefreshVendorRating(ctx, order.VendorID)
	})

	var pgErr *pgconn.PgError
	switch {
	case errors.As(err, &pgErr) && pgErr.ConstraintName == "reviews_one_per_order":
		return Detail{}, ErrAlreadyReviewed
	case err != nil && isOurs(err):
		return Detail{}, err
	case err != nil:
		return Detail{}, fmt.Errorf("orders: review %s: %w", orderID, err)
	}
	detail, err := s.Get(ctx, orderID)
	if err == nil {
		s.pageChanged(ctx, detail.VendorID)
	}
	return detail, err
}
