package vendors

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/geo"
)

var (
	// ErrAlreadyRegistered means the caller's store is under review, approved or
	// suspended and cannot be submitted again.
	ErrAlreadyRegistered = errors.New("vendors: store already registered")
	// ErrNotRegistered means the caller has no store yet.
	ErrNotRegistered = errors.New("vendors: no store registered")
	// ErrOutsideLaunchArea means the store location is not in a city we serve.
	ErrOutsideLaunchArea = errors.New("vendors: location is outside the launch area")
)

// Registration is the store details a vendor submits for review.
type Registration struct {
	Name            string
	Description     *string
	Phone           string
	Email           *string
	Line1           string
	Line2           *string
	City            string
	Pincode         string
	Location        geo.Point
	DeliveryRadiusM int32
}

// Service implements store registration, lookup and settings.
type Service struct {
	pool    *pgxpool.Pool
	queries *dbgen.Queries
}

// NewService returns the vendors service.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, queries: dbgen.New(pool)}
}

// Register submits the caller's store for admin review. A store that is still a
// draft or was rejected is updated and resubmitted.
func (s *Service) Register(ctx context.Context, ownerID uuid.UUID, reg Registration) (dbgen.Vendor, error) {
	if !geo.LaunchArea.Contains(reg.Location) {
		return dbgen.Vendor{}, ErrOutsideLaunchArea
	}

	base := slugify(reg.Name)
	slug := base
	// A slug collision with another store is resolved with a short random suffix.
	for attempt := 0; attempt < 5; attempt++ {
		vendor, err := s.queries.RegisterVendor(ctx, dbgen.RegisterVendorParams{
			OwnerUserID:     ownerID,
			Name:            reg.Name,
			Slug:            slug,
			Description:     reg.Description,
			Phone:           reg.Phone,
			Email:           reg.Email,
			Line1:           reg.Line1,
			Line2:           reg.Line2,
			City:            reg.City,
			Pincode:         reg.Pincode,
			Location:        reg.Location,
			DeliveryRadiusM: reg.DeliveryRadiusM,
		})
		switch {
		case err == nil:
			return vendor, nil
		case errors.Is(err, pgx.ErrNoRows):
			return dbgen.Vendor{}, ErrAlreadyRegistered
		case isUniqueViolation(err, "vendors_slug_key"):
			suffix, suffixErr := randomSuffix()
			if suffixErr != nil {
				return dbgen.Vendor{}, suffixErr
			}
			slug = base + "-" + suffix
		default:
			return dbgen.Vendor{}, fmt.Errorf("vendors: register: %w", err)
		}
	}
	return dbgen.Vendor{}, errors.New("vendors: could not allocate a unique slug")
}

// ByOwner returns the store owned by the given user.
func (s *Service) ByOwner(ctx context.Context, ownerID uuid.UUID) (dbgen.Vendor, error) {
	vendor, err := s.queries.GetVendorByOwner(ctx, ownerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return dbgen.Vendor{}, ErrNotRegistered
	}
	if err != nil {
		return dbgen.Vendor{}, fmt.Errorf("vendors: load by owner: %w", err)
	}
	return vendor, nil
}

func isUniqueViolation(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == constraint
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// slugify turns a store name into a URL slug matching the vendors.slug check.
// Names with no ASCII letters or digits (for example, written in Bengali) fall
// back to "store"; uniqueness then comes from the random suffix.
func slugify(name string) string {
	slug := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if len(slug) > 48 {
		slug = strings.Trim(slug[:48], "-")
	}
	if slug == "" {
		return "store"
	}
	return slug
}

func randomSuffix() (string, error) {
	const alphabet = "abcdefghijklmnopqrstuvwxyz0123456789"
	var b [5]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("vendors: random suffix: %w", err)
	}
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b[:]), nil
}
