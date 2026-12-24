// Package saved keeps what a person has marked to come back to: the fish on
// their wish list and the shops that are their favourites.
package saved

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"maach/services/api/internal/dbgen"
)

// MaxPerKind is how many fish, and how many shops, one account may save. The
// catalogue has a few dozen fish and a neighbourhood a few dozen shops; the
// limit is there so that the list is always small enough to send whole.
const MaxPerKind = 100

var (
	// ErrNotFound means there is no such fish on sale, or no such approved shop.
	ErrNotFound = errors.New("saved: nothing to save by that id")
	// ErrLimitReached means the account already holds MaxPerKind of that kind.
	ErrLimitReached = errors.New("saved: the list is full")
)

// Service reads and changes one person's saved lists.
type Service struct {
	pool *pgxpool.Pool
	q    *dbgen.Queries
}

// NewService returns the service.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, q: dbgen.New(pool)}
}

// Lists is everything a person has saved, each list newest first.
type Lists struct {
	Fish  []dbgen.Fish
	Shops []dbgen.ListSavedVendorsRow
}

// For returns what userID has saved.
func (s *Service) For(ctx context.Context, userID uuid.UUID) (Lists, error) {
	fish, err := s.q.ListSavedFish(ctx, userID)
	if err != nil {
		return Lists{}, fmt.Errorf("saved: list fish: %w", err)
	}
	shops, err := s.q.ListSavedVendors(ctx, userID)
	if err != nil {
		return Lists{}, fmt.Errorf("saved: list shops: %w", err)
	}
	return Lists{Fish: fish, Shops: shops}, nil
}

// SaveFish puts a fish on userID's wish list. Saving one that is already
// there succeeds and changes nothing.
func (s *Service) SaveFish(ctx context.Context, userID, fishID uuid.UUID) error {
	return s.save(ctx, userID, func(q *dbgen.Queries) (exists bool, held int64, add func() (int64, error), err error) {
		fish, err := q.GetFish(ctx, fishID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return false, 0, nil, nil
		case err != nil:
			return false, 0, nil, fmt.Errorf("saved: load fish: %w", err)
		}
		held, err = q.CountSavedFish(ctx, userID)
		if err != nil {
			return false, 0, nil, fmt.Errorf("saved: count fish: %w", err)
		}
		return fish.IsActive, held, func() (int64, error) {
			return q.SaveFish(ctx, dbgen.SaveFishParams{UserID: userID, FishID: fishID})
		}, nil
	})
}

// UnsaveFish takes a fish off userID's wish list, if it is on it.
func (s *Service) UnsaveFish(ctx context.Context, userID, fishID uuid.UUID) error {
	if err := s.q.UnsaveFish(ctx, dbgen.UnsaveFishParams{UserID: userID, FishID: fishID}); err != nil {
		return fmt.Errorf("saved: unsave fish: %w", err)
	}
	return nil
}

// SaveShop makes an approved shop one of userID's favourites.
func (s *Service) SaveShop(ctx context.Context, userID, vendorID uuid.UUID) error {
	return s.save(ctx, userID, func(q *dbgen.Queries) (exists bool, held int64, add func() (int64, error), err error) {
		exists, err = q.IsApprovedVendor(ctx, vendorID)
		if err != nil {
			return false, 0, nil, fmt.Errorf("saved: load shop: %w", err)
		}
		held, err = q.CountSavedVendors(ctx, userID)
		if err != nil {
			return false, 0, nil, fmt.Errorf("saved: count shops: %w", err)
		}
		return exists, held, func() (int64, error) {
			return q.SaveVendor(ctx, dbgen.SaveVendorParams{UserID: userID, VendorID: vendorID})
		}, nil
	})
}

// UnsaveShop removes a shop from userID's favourites, if it is among them.
func (s *Service) UnsaveShop(ctx context.Context, userID, vendorID uuid.UUID) error {
	if err := s.q.UnsaveVendor(ctx, dbgen.UnsaveVendorParams{UserID: userID, VendorID: vendorID}); err != nil {
		return fmt.Errorf("saved: unsave shop: %w", err)
	}
	return nil
}

// save is what saving a fish and saving a shop have in common. look says
// whether the thing exists and how many of its kind the person holds, and
// hands back the insert.
//
// The person's row is locked first, so that the count and the insert that
// follows it cannot be interleaved with another request's: without the lock,
// requests sent together would each count one below the limit and all insert.
// The limit is checked after the insert has been tried, on whether it added a
// row, so that saving again what is already saved succeeds on a full list.
func (s *Service) save(
	ctx context.Context, userID uuid.UUID,
	look func(q *dbgen.Queries) (exists bool, held int64, add func() (int64, error), err error),
) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.LockUser(ctx, userID); err != nil {
			return fmt.Errorf("saved: lock user: %w", err)
		}
		exists, held, add, err := look(q)
		if err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		added, err := add()
		if err != nil {
			return fmt.Errorf("saved: save: %w", err)
		}
		if added > 0 && held >= MaxPerKind {
			// Returning the error rolls the insert back.
			return ErrLimitReached
		}
		return nil
	})
}
