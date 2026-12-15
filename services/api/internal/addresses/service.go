// Package addresses is a customer's address book: the places their orders can
// be delivered to.
package addresses

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/geo"
	"maach/services/api/internal/platform/httpx"
)

// MaxPerUser is how many addresses one account may keep. Home, work and a few
// relatives fit comfortably; the cap exists so the list never needs paging and
// an account cannot be used to store unbounded data.
const MaxPerUser = 10

var (
	// ErrNotFound means the caller has no address with the given id. Another
	// user's address is reported the same way.
	ErrNotFound = errors.New("addresses: address not found")
	// ErrOutsideLaunchArea means the location is not somewhere MAACH delivers.
	ErrOutsideLaunchArea = errors.New("addresses: location is outside the launch area")
	// ErrLimitReached means the account already holds MaxPerUser addresses.
	ErrLimitReached = errors.New("addresses: address limit reached")
	// ErrDefaultRequired means the change would leave the account without a
	// default address. The default moves when another address takes it.
	ErrDefaultRequired = errors.New("addresses: one address must stay the default")
)

// Service manages address books. Every method takes the owner's id and touches
// nothing that belongs to anyone else.
//
// The rule it keeps: an account with at least one address has exactly one
// default. The database guarantees "at most one" with a unique index; "at least
// one" is kept here, by every method that could break it.
type Service struct {
	pool    *pgxpool.Pool
	queries *dbgen.Queries
}

// NewService returns the addresses service.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, queries: dbgen.New(pool)}
}

// NewAddress is an address to save.
type NewAddress struct {
	Label    string
	Line1    string
	Line2    *string
	Landmark *string
	City     string
	Pincode  string
	Location geo.Point
	// MakeDefault asks for this address to become the default. The first
	// address of an account becomes the default whether asked or not.
	MakeDefault bool
}

// Create saves an address.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, a NewAddress) (dbgen.Address, error) {
	if !geo.LaunchArea.Contains(a.Location) {
		return dbgen.Address{}, ErrOutsideLaunchArea
	}

	var created dbgen.Address
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if _, err := q.LockUser(ctx, userID); err != nil {
			return err
		}
		count, err := q.CountAddresses(ctx, userID)
		if err != nil {
			return err
		}
		if count >= MaxPerUser {
			return ErrLimitReached
		}

		makeDefault := a.MakeDefault || count == 0
		if makeDefault {
			if err := q.ClearDefaultAddress(ctx, userID); err != nil {
				return err
			}
		}
		created, err = q.CreateAddress(ctx, dbgen.CreateAddressParams{
			UserID:    userID,
			Label:     a.Label,
			Line1:     a.Line1,
			Line2:     a.Line2,
			Landmark:  a.Landmark,
			City:      a.City,
			Pincode:   a.Pincode,
			Location:  a.Location,
			IsDefault: makeDefault,
		})
		return err
	})
	return created, err
}

// List returns the caller's addresses, the default first and then newest first.
func (s *Service) List(ctx context.Context, userID uuid.UUID) ([]dbgen.Address, error) {
	return s.queries.ListAddresses(ctx, userID)
}

// Patch is a partial change to an address. Nil fields are left alone.
type Patch struct {
	Label    *string
	Line1    *string
	Line2    httpx.Nullable[string]
	Landmark httpx.Nullable[string]
	City     *string
	Pincode  *string
	Location *geo.Point
	// Default, when true, moves the default to this address. False is accepted
	// only for an address that is not the default anyway.
	Default *bool
}

// Update changes an address.
func (s *Service) Update(ctx context.Context, userID, id uuid.UUID, p Patch) (dbgen.Address, error) {
	if p.Location != nil && !geo.LaunchArea.Contains(*p.Location) {
		return dbgen.Address{}, ErrOutsideLaunchArea
	}
	makeDefault := p.Default != nil && *p.Default

	var updated dbgen.Address
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if makeDefault {
			if _, err := q.LockUser(ctx, userID); err != nil {
				return err
			}
			// If the address turns out not to exist, the transaction rolls back
			// and the old default is untouched.
			if err := q.ClearDefaultAddress(ctx, userID); err != nil {
				return err
			}
		}

		var err error
		updated, err = q.UpdateAddress(ctx, dbgen.UpdateAddressParams{
			ID:          id,
			UserID:      userID,
			Label:       p.Label,
			Line1:       p.Line1,
			SetLine2:    p.Line2.Set,
			Line2:       p.Line2.Value,
			SetLandmark: p.Landmark.Set,
			Landmark:    p.Landmark.Value,
			City:        p.City,
			Pincode:     p.Pincode,
			Location:    p.Location,
			MakeDefault: makeDefault,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if p.Default != nil && !*p.Default && updated.IsDefault {
			return ErrDefaultRequired
		}
		return nil
	})
	if err != nil {
		return dbgen.Address{}, err
	}
	return updated, nil
}

// Remove deletes an address. If it was the default, the newest of the
// remaining addresses becomes the default.
func (s *Service) Remove(ctx context.Context, userID, id uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if _, err := q.LockUser(ctx, userID); err != nil {
			return err
		}
		wasDefault, err := q.RemoveAddress(ctx, dbgen.RemoveAddressParams{ID: id, UserID: userID})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if wasDefault {
			return q.PromoteNewestAddress(ctx, userID)
		}
		return nil
	})
}
