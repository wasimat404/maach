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

// What a customer can say was wrong with a delivered order.
const (
	IssueShortWeight = "short_weight"
	IssueNotFresh    = "not_fresh"
	IssueWrongItem   = "wrong_item"
	IssueWrongCut    = "wrong_cut"
	IssueMissingItem = "missing_item"
	IssueDamaged     = "damaged"
	IssueOther       = "other"
)

// Where a report stands.
const (
	IssueOpen     = "open"
	IssueResolved = "resolved"
)

// IssueWindow is how long after delivery a problem can be reported. Fish does
// not keep: a day later nobody can tell from a photograph how it arrived.
const IssueWindow = 24 * time.Hour

// Limits on the words of a report and of its answer.
const (
	MaxIssueNoteLength = 1000
	// MaxResolutionLength is a notification's body, where the customer reads it.
	MaxResolutionLength = 400
)

// photographed are the problems a photograph shows, and so the ones that
// cannot be reported without one. Whoever settles the report has nothing else
// to go on. A missing line cannot be photographed, and few kitchens have
// scales to show a short weight on.
var photographed = map[string]bool{
	IssueNotFresh: true, IssueWrongItem: true, IssueWrongCut: true, IssueDamaged: true,
}

// Reporting a problem, or answering a report: why it can be refused.
var (
	ErrIssueNotDelivered = errors.New("orders: a problem can be reported once the order has been delivered")
	// ErrIssueTooLate means the order was delivered more than IssueWindow ago.
	ErrIssueTooLate    = errors.New("orders: too long since delivery to report a problem")
	ErrAlreadyReported = errors.New("orders: a problem has been reported with the order already")
	// ErrIssueNeedsPhoto means the kind of problem is one a photograph shows
	// and none was sent.
	ErrIssueNeedsPhoto = errors.New("orders: this kind of problem needs a photograph")
	// ErrIssueNeedsNote means the problem is "something else" and nothing says what.
	ErrIssueNeedsNote = errors.New("orders: say what the problem was")
	// ErrNoIssue means an admin answered a report that was never made.
	ErrNoIssue = errors.New("orders: no problem has been reported with the order")
	// ErrIssueResolved means the report has been answered already.
	ErrIssueResolved = errors.New("orders: the report has been answered already")
)

// IssueResponse is a report of a problem as JSON, as it appears on its order.
type IssueResponse struct {
	ID   uuid.UUID `json:"id"`
	Kind string    `json:"kind"`
	// Note is the customer's own words; null if they gave none.
	Note   *string `json:"note"`
	Photos []Photo `json:"photos"`
	Status string  `json:"status"`
	// Resolution is what was decided, in words written for the customer. Null
	// while the report is open.
	Resolution *string    `json:"resolution"`
	ResolvedAt *time.Time `json:"resolved_at"`
	CreatedAt  time.Time  `json:"created_at"`
}

// Reported is a report with its photographs, ready to be shown.
type Reported struct {
	dbgen.OrderIssue
	Photos []Photo
}

func newIssueResponse(r Reported) *IssueResponse {
	return &IssueResponse{
		ID: r.ID, Kind: r.Kind, Note: r.Note, Photos: r.Photos, Status: r.Status,
		Resolution: r.Resolution, ResolvedAt: r.ResolvedAt, CreatedAt: r.CreatedAt,
	}
}

// NewIssue is what a customer says was wrong with a delivered order.
type NewIssue struct {
	Kind string
	Note *string
	// Photos are the keys of uploads made through PresignIssuePhoto, in the
	// order they are to be shown. At most MaxReviewPhotos.
	Photos []string
}

// reportable says whether a problem may be reported with an order now.
func reportable(order dbgen.Order, now time.Time) error {
	if order.Status != StatusDelivered || order.DeliveredAt == nil {
		return ErrIssueNotDelivered
	}
	if !now.Before(order.DeliveredAt.Add(IssueWindow)) {
		return ErrIssueTooLate
	}
	return nil
}

// reportableBy loads an order for the customer who wants to report a problem
// with it, and says whether they may. Like reviewable it takes no lock: it is
// the check made before any work is done, and ReportIssue's transaction makes
// it again where it counts.
func (s *Service) reportableBy(ctx context.Context, customerID, orderID uuid.UUID) (dbgen.Order, error) {
	order, err := s.q.GetOrder(ctx, orderID)
	// Only the person who ordered may report; to anyone else there is no such order.
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && order.CustomerID != customerID) {
		return dbgen.Order{}, ErrNotFound
	}
	if err != nil {
		return dbgen.Order{}, fmt.Errorf("orders: load order %s: %w", orderID, err)
	}
	if err := reportable(order, s.now()); err != nil {
		return dbgen.Order{}, err
	}
	if _, err := s.q.GetOrderIssueByOrder(ctx, orderID); err == nil {
		return dbgen.Order{}, ErrAlreadyReported
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return dbgen.Order{}, fmt.Errorf("orders: load report on %s: %w", orderID, err)
	}
	return order, nil
}

// PresignIssuePhoto hands the customer a URL to upload one photograph for a
// report they may still make. size is the file's exact size in bytes; the URL
// accepts no other.
func (s *Service) PresignIssuePhoto(ctx context.Context, customerID, orderID uuid.UUID, size int64) (PhotoUpload, error) {
	if size < 1 || size > MaxPhotoBytes {
		return PhotoUpload{}, ErrPhotoInvalid
	}
	if _, err := s.reportableBy(ctx, customerID, orderID); err != nil {
		return PhotoUpload{}, err
	}
	return s.photos.presign(ctx, customerID, issueUploads(orderID), size, s.now())
}

// ReportIssue records that the customer found something wrong with a
// delivered order, once, and tells the store.
//
// It is built as Review is. The photographs are filed first, outside the
// transaction, under the id the report is about to have; inside it the order
// is locked, so two reports of one order are decided one after the other and
// the second is told there is one already. If the transaction fails the
// photographs are removed again.
func (s *Service) ReportIssue(ctx context.Context, customerID, orderID uuid.UUID, in NewIssue) (Detail, error) {
	if photographed[in.Kind] && len(in.Photos) == 0 {
		return Detail{}, ErrIssueNeedsPhoto
	}
	if in.Kind == IssueOther && in.Note == nil {
		return Detail{}, ErrIssueNeedsNote
	}
	seen, err := s.reportableBy(ctx, customerID, orderID)
	if err != nil {
		return Detail{}, err
	}
	issueID := uuid.New()
	photos, err := s.photos.file(ctx, customerID, issueAlbum(orderID, seen.VendorID, issueID), in.Photos)
	if err != nil {
		return Detail{}, err
	}

	var told []uuid.UUID
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)

		order, err := q.LockOrder(ctx, orderID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && order.CustomerID != customerID) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := reportable(order, s.now()); err != nil {
			return err
		}
		if _, err := q.CreateOrderIssue(ctx, dbgen.CreateOrderIssueParams{
			ID: issueID, OrderID: orderID, CustomerID: customerID, VendorID: order.VendorID,
			Kind: in.Kind, Note: in.Note,
		}); err != nil {
			return err
		}
		for i, photo := range photos {
			if err := q.AddOrderIssuePhoto(ctx, dbgen.AddOrderIssuePhotoParams{
				IssueID: issueID, Position: int16(i + 1), //nolint:gosec // at most MaxReviewPhotos
				Key: photo.key, Width: photo.width, Height: photo.height,
			}); err != nil {
				return err
			}
		}
		store, err := q.GetVendorByID(ctx, order.VendorID)
		if err != nil {
			return fmt.Errorf("load store for notices: %w", err)
		}
		told, err = notify(ctx, q, []dbgen.CreateNotificationsParams{issueReportedNotice(order, store, in.Kind)})
		return err
	})
	if err != nil {
		s.photos.discard(ctx, photos)
	}

	var pgErr *pgconn.PgError
	switch {
	case errors.As(err, &pgErr) && pgErr.ConstraintName == "order_issues_one_per_order":
		return Detail{}, ErrAlreadyReported
	case err != nil && isOurs(err):
		return Detail{}, err
	case err != nil:
		return Detail{}, fmt.Errorf("orders: report a problem with %s: %w", orderID, err)
	}
	s.photos.forget(ctx, in.Photos)
	s.notified(ctx, told)
	return s.Get(ctx, orderID)
}

// ResolveIssue closes the report on an order with what an admin decided, and
// tells the customer in those words. A report is answered once: the second of
// two answers is refused, and the first one's words stand.
//
// Nothing else happens here. If the decision is to give money back or to send
// the fish again, whoever decided does that, and says so in the resolution.
func (s *Service) ResolveIssue(ctx context.Context, adminID, orderID uuid.UUID, resolution string) (Detail, error) {
	var told []uuid.UUID
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)

		// The order's row is the lock every change to an order takes.
		order, err := q.LockOrder(ctx, orderID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		at := s.now()
		_, err = q.ResolveOrderIssue(ctx, dbgen.ResolveOrderIssueParams{
			OrderID: orderID, Resolution: &resolution,
			ResolvedBy: uuid.NullUUID{UUID: adminID, Valid: true}, ResolvedAt: &at,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			// Nothing open: either there is no report, or it has its answer.
			if _, err := q.GetOrderIssueByOrder(ctx, orderID); errors.Is(err, pgx.ErrNoRows) {
				return ErrNoIssue
			} else if err != nil {
				return err
			}
			return ErrIssueResolved
		}
		if err != nil {
			return err
		}
		told, err = notify(ctx, q, []dbgen.CreateNotificationsParams{issueResolvedNotice(order, resolution)})
		return err
	})
	if err != nil {
		if isOurs(err) {
			return Detail{}, err
		}
		return Detail{}, fmt.Errorf("orders: resolve the report on %s: %w", orderID, err)
	}
	s.notified(ctx, told)
	return s.Get(ctx, orderID)
}

// withIssuePhotos attaches to each report its photographs, with a link to
// each, in one query however many reports there are.
func (s *Service) withIssuePhotos(ctx context.Context, issues []dbgen.OrderIssue) ([]Reported, error) {
	out := make([]Reported, len(issues))
	at := make(map[uuid.UUID]int, len(issues))
	ids := make([]uuid.UUID, len(issues))
	for i, issue := range issues {
		out[i] = Reported{OrderIssue: issue, Photos: []Photo{}}
		at[issue.ID], ids[i] = i, issue.ID
	}
	if len(issues) == 0 {
		return out, nil
	}
	rows, err := s.q.ListPhotosForOrderIssues(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("orders: list report photographs: %w", err)
	}
	for _, row := range rows {
		url, err := s.photos.Link(ctx, row.Key)
		if err != nil {
			return nil, err
		}
		i := at[row.IssueID]
		out[i].Photos = append(out[i].Photos, Photo{URL: url, Width: row.Width, Height: row.Height})
	}
	return out, nil
}
