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
	// ErrReviewNotFound means there is no review with the id an admin named.
	ErrReviewNotFound = errors.New("orders: no such review")
)

// MaxReviewLength is the most text a review may carry, in characters.
const MaxReviewLength = 1000

// ReviewResponse is a review as JSON, as it appears on its order.
type ReviewResponse struct {
	ID     uuid.UUID `json:"id"`
	Rating int16     `json:"rating"`
	// FishRating and DeliveryRating are what the customer thought of each on
	// its own; null where they did not say.
	FishRating     *int16  `json:"fish_rating"`
	DeliveryRating *int16  `json:"delivery_rating"`
	Text           *string `json:"text"`
	Photos         []Photo `json:"photos"`
	// HiddenAt is when an admin took the review down, if one has.
	HiddenAt  *time.Time `json:"hidden_at"`
	CreatedAt time.Time  `json:"created_at"`
}

// Reviewed is a review with its photographs, ready to be shown.
type Reviewed struct {
	dbgen.Review
	Photos []Photo
}

func newReviewResponse(r Reviewed) *ReviewResponse {
	return &ReviewResponse{
		ID: r.ID, Rating: r.Rating, FishRating: r.FishRating, DeliveryRating: r.DeliveryRating,
		Text: r.Text, Photos: r.Photos, HiddenAt: r.HiddenAt, CreatedAt: r.CreatedAt,
	}
}

// NewReview is what a customer says about a delivered order.
type NewReview struct {
	Rating int16
	// FishRating and DeliveryRating are optional.
	FishRating, DeliveryRating *int16
	Text                       *string
	// Photos are the keys of uploads made through PresignReviewPhoto, in the
	// order they are to be shown. At most MaxReviewPhotos.
	Photos []string
}

// reviewable loads an order for the customer who wants to review it, and says
// whether they may. It takes no lock: it is the check made before any work is
// done, and Review's transaction makes it again where it counts.
func (s *Service) reviewable(ctx context.Context, customerID, orderID uuid.UUID) (dbgen.Order, error) {
	order, err := s.q.GetOrder(ctx, orderID)
	// Only the person who ordered may review; to anyone else there is no
	// such order.
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && order.CustomerID != customerID) {
		return dbgen.Order{}, ErrNotFound
	}
	if err != nil {
		return dbgen.Order{}, fmt.Errorf("orders: load order %s: %w", orderID, err)
	}
	if order.Status != StatusDelivered {
		return dbgen.Order{}, ErrNotDelivered
	}
	if _, err := s.q.GetReviewByOrder(ctx, orderID); err == nil {
		return dbgen.Order{}, ErrAlreadyReviewed
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return dbgen.Order{}, fmt.Errorf("orders: load review of %s: %w", orderID, err)
	}
	return order, nil
}

// PresignReviewPhoto hands the customer a URL to upload one photograph for
// the review of a delivered order they have not reviewed yet. size is the
// file's exact size in bytes; the URL accepts no other.
func (s *Service) PresignReviewPhoto(ctx context.Context, customerID, orderID uuid.UUID, size int64) (PhotoUpload, error) {
	if size < 1 || size > MaxPhotoBytes {
		return PhotoUpload{}, ErrPhotoInvalid
	}
	if _, err := s.reviewable(ctx, customerID, orderID); err != nil {
		return PhotoUpload{}, err
	}
	return s.photos.presign(ctx, customerID, reviewUploads(orderID), size, s.now())
}

// Review records what the customer thought of a delivered order, once, and
// brings the store's rating up to date in the same transaction.
//
// The photographs are filed first, outside the transaction: reading them from
// the bucket and writing them back takes far longer than anything should hold
// a row lock for. They are written under the id the review is about to have.
// If the transaction then finds the order reviewed already, or not the
// customer's after all, they are removed again.
//
// Inside the transaction the order is locked, so two submissions for one
// order are decided one after the other and the second is told it is too
// late. The store's row is locked as well, because its rating is recomputed
// from all its reviews: without that, two reviews of the same store written
// at the same moment would each compute a rating that leaves the other out.
func (s *Service) Review(ctx context.Context, customerID, orderID uuid.UUID, in NewReview) (Detail, error) {
	seen, err := s.reviewable(ctx, customerID, orderID)
	if err != nil {
		return Detail{}, err
	}
	reviewID := uuid.New()
	photos, err := s.photos.file(ctx, customerID, reviewAlbum(orderID, seen.VendorID, reviewID), in.Photos)
	if err != nil {
		return Detail{}, err
	}

	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)

		order, err := q.LockOrder(ctx, orderID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if order.CustomerID != customerID {
			return ErrNotFound
		}
		if order.Status != StatusDelivered {
			return ErrNotDelivered
		}

		if err := q.LockVendorFigures(ctx, order.VendorID); err != nil {
			return err
		}
		if _, err := q.CreateReview(ctx, dbgen.CreateReviewParams{
			ID: reviewID, OrderID: orderID, CustomerID: customerID, VendorID: order.VendorID,
			Rating: in.Rating, FishRating: in.FishRating, DeliveryRating: in.DeliveryRating, Text: in.Text,
		}); err != nil {
			return err
		}
		for i, photo := range photos {
			if err := q.AddReviewPhoto(ctx, dbgen.AddReviewPhotoParams{
				ReviewID: reviewID, Position: int16(i + 1), //nolint:gosec // at most MaxReviewPhotos
				Key: photo.key, Width: photo.width, Height: photo.height,
			}); err != nil {
				return err
			}
		}
		return q.RefreshVendorRating(ctx, order.VendorID)
	})
	if err != nil {
		s.photos.discard(ctx, photos)
	}

	var pgErr *pgconn.PgError
	switch {
	case errors.As(err, &pgErr) && pgErr.ConstraintName == "reviews_one_per_order":
		return Detail{}, ErrAlreadyReviewed
	case err != nil && isOurs(err):
		return Detail{}, err
	case err != nil:
		return Detail{}, fmt.Errorf("orders: review %s: %w", orderID, err)
	}
	s.photos.forget(ctx, in.Photos)

	detail, err := s.Get(ctx, orderID)
	if err == nil {
		s.pageChanged(ctx, detail.VendorID)
	}
	return detail, err
}

// withPhotos attaches to each review its photographs, with a link to each,
// in one query however many reviews there are.
func (s *Service) withPhotos(ctx context.Context, reviews []dbgen.Review) ([]Reviewed, error) {
	out := make([]Reviewed, len(reviews))
	at := make(map[uuid.UUID]int, len(reviews))
	ids := make([]uuid.UUID, len(reviews))
	for i, r := range reviews {
		out[i] = Reviewed{Review: r, Photos: []Photo{}}
		at[r.ID], ids[i] = i, r.ID
	}
	if len(reviews) == 0 {
		return out, nil
	}
	rows, err := s.q.ListPhotosForReviews(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("orders: list review photographs: %w", err)
	}
	for _, row := range rows {
		url, err := s.photos.Link(ctx, row.Key)
		if err != nil {
			return nil, err
		}
		i := at[row.ReviewID]
		out[i].Photos = append(out[i].Photos, Photo{URL: url, Width: row.Width, Height: row.Height})
	}
	return out, nil
}

// SetReviewHidden takes a review down, or puts it back, on an admin's word,
// and brings the store's rating into line: a hidden review does not count.
// Doing it twice changes nothing.
func (s *Service) SetReviewHidden(ctx context.Context, reviewID uuid.UUID, hidden bool) (Reviewed, error) {
	var review dbgen.Review
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		found, err := q.LockReview(ctx, reviewID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrReviewNotFound
		}
		if err != nil {
			return err
		}
		// The store's row is locked for the reason it is when a review is
		// written: its rating is about to be recomputed from all of them.
		if err := q.LockVendorFigures(ctx, found.VendorID); err != nil {
			return err
		}
		if err := q.SetReviewHidden(ctx, dbgen.SetReviewHiddenParams{ID: reviewID, Hidden: hidden, At: s.now()}); err != nil {
			return err
		}
		if err := q.RefreshVendorRating(ctx, found.VendorID); err != nil {
			return err
		}
		review, err = q.LockReview(ctx, reviewID)
		return err
	})
	if errors.Is(err, ErrReviewNotFound) {
		return Reviewed{}, err
	}
	if err != nil {
		return Reviewed{}, fmt.Errorf("orders: hide review %s: %w", reviewID, err)
	}
	s.pageChanged(ctx, review.VendorID)
	reviewed, err := s.withPhotos(ctx, []dbgen.Review{review})
	if err != nil {
		return Reviewed{}, err
	}
	return reviewed[0], nil
}
