package catalog

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/i18n"
)

var (
	// ErrFishNotFound means no catalogue entry has the given id.
	ErrFishNotFound = errors.New("catalog: fish not found")
	// ErrSlugTaken means another catalogue entry already uses the slug.
	ErrSlugTaken = errors.New("catalog: slug is already in use")
	// ErrSlugRequired means no slug was given and none could be derived from
	// the English name.
	ErrSlugRequired = errors.New("catalog: a slug is required")
	// ErrQueryTooShort means a search had fewer than MinQueryLength characters.
	ErrQueryTooShort = errors.New("catalog: search text is too short")
	// ErrInvalidAliases means an alias list broke the limits below.
	ErrInvalidAliases = errors.New("catalog: invalid aliases")
)

const (
	// MinQueryLength is the shortest search, in characters. Two is enough for
	// "কই" (koi) and short enough for search-as-you-type.
	MinQueryLength = 2
	// maxQueryLength bounds the work a single search can ask of the database.
	maxQueryLength = 40

	// minSimilarity is how close a typed word must be to a word in a fish's
	// names or aliases to count as a match (pg_trgm word similarity, 0 to 1).
	// 0.5 is where the catalogue separates cleanly: common misspellings score
	// 0.57 and up ("hilsha", "tangda", "chingdi", "pomfrt"), while the nearest
	// false friend, "macher" (Bengali for "of fish") against mackerel, scores
	// 0.43. TestFishSearch holds one case on each side of the line.
	minSimilarity = 0.5

	maxAliases     = 20
	maxAliasLength = 40
)

// Service reads and maintains the catalogue.
type Service struct {
	queries *dbgen.Queries
}

// NewService returns the catalogue service.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{queries: dbgen.New(pool)}
}

// CutTypes returns every cut in display order.
func (s *Service) CutTypes(ctx context.Context) ([]dbgen.CutType, error) {
	cuts, err := s.queries.ListCutTypes(ctx)
	if err != nil {
		return nil, fmt.Errorf("catalog: list cut types: %w", err)
	}
	return cuts, nil
}

// FishFilter selects catalogue entries.
type FishFilter struct {
	// Query, when set, switches from the alphabetical listing to ranked search.
	Query string
	// Category restricts results to one category.
	Category *string
	// IncludeInactive also returns retired entries (the admin's view).
	IncludeInactive bool
	// AfterSlug is the keyset position for the alphabetical listing.
	AfterSlug string
	Limit     int
}

// Fish lists the catalogue alphabetically by slug, or, when the filter carries
// a query, returns the best matches for it, best first. Search results are a
// ranked top-N and are not paged: nobody pages through search suggestions, and
// a rank is not a stable position to resume from.
func (s *Service) Fish(ctx context.Context, f FishFilter) ([]dbgen.Fish, error) {
	if f.Query == "" {
		rows, err := s.queries.ListFish(ctx, dbgen.ListFishParams{
			IncludeInactive: f.IncludeInactive,
			Category:        f.Category,
			AfterSlug:       f.AfterSlug,
			PageLimit:       int32(f.Limit), //nolint:gosec // bounded by httpx.MaxPageLimit
		})
		if err != nil {
			return nil, fmt.Errorf("catalog: list fish: %w", err)
		}
		return rows, nil
	}

	query, err := NormaliseQuery(f.Query)
	if err != nil {
		return nil, err
	}
	literal := likeEscaper.Replace(query)
	rows, err := s.queries.SearchFish(ctx, dbgen.SearchFishParams{
		IncludeInactive: f.IncludeInactive,
		Category:        f.Category,
		LikePattern:     "%" + literal + "%",
		PrefixPattern:   literal + "%",
		Query:           query,
		MinSimilarity:   minSimilarity,
		PageLimit:       int32(f.Limit), //nolint:gosec // bounded by httpx.MaxPageLimit
	})
	if err != nil {
		return nil, fmt.Errorf("catalog: search fish: %w", err)
	}
	return rows, nil
}

// likeEscaper makes user text literal inside a LIKE pattern, so that a search
// for "100%" does not match everything.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// fishWords are the words that mean only "fish", in the three languages and
// the ways mach is spelt. People put one after the name ("rui mach", "koi
// fish", "ইলিশ মাছ") and it names nothing: left in, it drags the search
// towards every alias with "fish" in it and away from the fish that was
// meant.
var fishWords = map[string]bool{
	"fish": true, "fishes": true,
	"mach": true, "maach": true, "machh": true, "maachh": true, "macher": true, "machher": true,
	"machli": true, "machhli": true, "machchli": true,
	"মাছ": true, "মাছের": true,
	"मछली": true, "माछ": true,
}

// NormaliseQuery prepares what a user typed for matching against
// fish.search_text: lower case, single spaces, bounded length, and without
// the words that only say it is a fish, as long as something else is left to
// search for. "macher" on its own is searched as it is, and finds nothing.
func NormaliseQuery(raw string) (string, error) {
	words := strings.Fields(strings.ToLower(raw))
	named := make([]string, 0, len(words))
	for _, word := range words {
		if !fishWords[word] {
			named = append(named, word)
		}
	}
	if rest := strings.Join(named, " "); utf8.RuneCountInString(rest) >= MinQueryLength {
		words = named
	}
	query := strings.Join(words, " ")
	if utf8.RuneCountInString(query) < MinQueryLength {
		return "", ErrQueryTooShort
	}
	if utf8.RuneCountInString(query) > maxQueryLength {
		query = string([]rune(query)[:maxQueryLength])
	}
	return query, nil
}

// ActiveFish returns a catalogue entry that stores may list.
func (s *Service) ActiveFish(ctx context.Context, id uuid.UUID) (dbgen.Fish, error) {
	fish, err := s.queries.GetFish(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !fish.IsActive) {
		return dbgen.Fish{}, ErrFishNotFound
	}
	if err != nil {
		return dbgen.Fish{}, fmt.Errorf("catalog: load fish: %w", err)
	}
	return fish, nil
}

// NewFish is a catalogue entry to add.
type NewFish struct {
	// Slug is optional; it is derived from the English name when empty.
	Slug     string
	Names    i18n.Names
	Aliases  []string
	Category string
	// Habitat is optional; a fish created without one gets the usual habitat
	// for its category.
	Habitat string
}

// Create adds a catalogue entry.
func (s *Service) Create(ctx context.Context, in NewFish) (dbgen.Fish, error) {
	names, err := in.Names.Normalise()
	if err != nil {
		return dbgen.Fish{}, err
	}
	aliases, err := normaliseAliases(in.Aliases)
	if err != nil {
		return dbgen.Fish{}, err
	}
	slug := in.Slug
	if slug == "" {
		slug = slugify(names[i18n.English])
	}
	if slug == "" {
		return dbgen.Fish{}, ErrSlugRequired
	}

	habitat := in.Habitat
	if habitat == "" {
		habitat = usualHabitat(in.Category)
	}

	fish, err := s.queries.CreateFish(ctx, dbgen.CreateFishParams{
		Slug: slug, Names: names, Aliases: aliases, Category: in.Category, Habitat: habitat,
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "fish_slug_key" {
		return dbgen.Fish{}, ErrSlugTaken
	}
	if err != nil {
		return dbgen.Fish{}, fmt.Errorf("catalog: create fish: %w", err)
	}
	return fish, nil
}

// FishPatch changes a catalogue entry; nil fields are left as they are.
type FishPatch struct {
	Names    i18n.Names
	Aliases  *[]string
	Category *string
	Habitat  *string
	IsActive *bool
}

// Update applies a patch to a catalogue entry.
func (s *Service) Update(ctx context.Context, id uuid.UUID, patch FishPatch) (dbgen.Fish, error) {
	params := dbgen.UpdateFishParams{ID: id, Category: patch.Category, Habitat: patch.Habitat, IsActive: patch.IsActive}
	if patch.Names != nil {
		names, err := patch.Names.Normalise()
		if err != nil {
			return dbgen.Fish{}, err
		}
		params.Names = names
	}
	if patch.Aliases != nil {
		aliases, err := normaliseAliases(*patch.Aliases)
		if err != nil {
			return dbgen.Fish{}, err
		}
		params.Aliases = aliases
	}

	fish, err := s.queries.UpdateFish(ctx, params)
	if errors.Is(err, pgx.ErrNoRows) {
		return dbgen.Fish{}, ErrFishNotFound
	}
	if err != nil {
		return dbgen.Fish{}, fmt.Errorf("catalog: update fish: %w", err)
	}
	return fish, nil
}

// normaliseAliases lower-cases, tidies and de-duplicates search aliases. The
// result is never nil: an empty list is stored as an empty array.
func normaliseAliases(in []string) ([]string, error) {
	out := make([]string, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, alias := range in {
		alias = strings.ToLower(strings.Join(strings.Fields(alias), " "))
		if alias == "" || seen[alias] {
			continue
		}
		if utf8.RuneCountInString(alias) > maxAliasLength {
			return nil, fmt.Errorf("%w: an alias is longer than %d characters", ErrInvalidAliases, maxAliasLength)
		}
		seen[alias] = true
		out = append(out, alias)
	}
	if len(out) > maxAliases {
		return nil, fmt.Errorf("%w: at most %d aliases", ErrInvalidAliases, maxAliases)
	}
	return out, nil
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// slugify turns an English name into a slug matching the fish.slug check. A
// name with no ASCII letters or digits yields "".
func slugify(name string) string {
	return strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
}
