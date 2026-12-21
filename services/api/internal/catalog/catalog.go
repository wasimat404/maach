// Package catalog is the global fish catalogue and the fixed list of cuts.
//
// Stores do not define their own fish. They list catalogue entries with their
// own price and stock (package inventory), which is what makes "ilish near me"
// a meaningful search across every store.
package catalog

import (
	"time"

	"github.com/google/uuid"

	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/i18n"
)

// Fish categories (fish.category).
const (
	CategoryFreshwater = "freshwater"
	CategorySea        = "sea"
	CategoryPrawn      = "prawn"
	CategoryCrab       = "crab"
	CategoryDried      = "dried"
)

// Habitats (fish.habitat): the water a fish comes from, which is how a market
// sorts its counter. Independent of the category: a prawn has one too.
const (
	HabitatPond    = "pond"
	HabitatRiver   = "river"
	HabitatEstuary = "estuary"
	HabitatSea     = "sea"
	HabitatsOneOf  = HabitatPond + " " + HabitatRiver + " " + HabitatEstuary + " " + HabitatSea
)

// ValidHabitat reports whether h is one of the catalogue's habitats.
func ValidHabitat(h string) bool {
	switch h {
	case HabitatPond, HabitatRiver, HabitatEstuary, HabitatSea:
		return true
	}
	return false
}

// usualHabitat is where a fish of a category mostly comes from, for an entry
// created without saying. It is a starting point for the editor to correct,
// and the same rule the migration that added habitats applied to old entries.
func usualHabitat(category string) string {
	switch category {
	case CategoryFreshwater:
		return HabitatPond
	case CategoryPrawn, CategoryCrab:
		return HabitatEstuary
	default:
		return HabitatSea
	}
}

// Cut codes (cut_types.code). The rows are seeded by migration; these exist so
// that request validation and tests do not repeat string literals.
const (
	CutWhole      = "whole"
	CutCleaned    = "cleaned"
	CutBengali    = "bengali_cut"
	CutCurry      = "curry_cut"
	CutSteaks     = "steaks"
	CutFillet     = "fillet"
	CutCodesOneOf = CutWhole + " " + CutCleaned + " " + CutBengali + " " + CutCurry + " " + CutSteaks + " " + CutFillet
)

// ValidCut reports whether code is one of the catalogue's cuts.
func ValidCut(code string) bool {
	switch code {
	case CutWhole, CutCleaned, CutBengali, CutCurry, CutSteaks, CutFillet:
		return true
	}
	return false
}

// ValidCategory reports whether c is one of the catalogue's categories.
func ValidCategory(c string) bool {
	switch c {
	case CategoryFreshwater, CategorySea, CategoryPrawn, CategoryCrab, CategoryDried:
		return true
	}
	return false
}

// FishResponse is the public JSON view of a catalogue entry.
type FishResponse struct {
	ID       uuid.UUID  `json:"id"`
	Slug     string     `json:"slug"`
	Names    i18n.Names `json:"names"`
	Category string     `json:"category"`
	Habitat  string     `json:"habitat"`
}

// NewFishResponse converts a fish row to its public JSON view.
func NewFishResponse(f dbgen.Fish) FishResponse {
	return FishResponse{ID: f.ID, Slug: f.Slug, Names: f.Names, Category: f.Category, Habitat: f.Habitat}
}

// AdminFishResponse adds what only the catalogue's editors need.
type AdminFishResponse struct {
	FishResponse
	Aliases   []string  `json:"aliases"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func newAdminFishResponse(f dbgen.Fish) AdminFishResponse {
	return AdminFishResponse{
		FishResponse: NewFishResponse(f),
		Aliases:      f.Aliases,
		IsActive:     f.IsActive,
		CreatedAt:    f.CreatedAt,
		UpdatedAt:    f.UpdatedAt,
	}
}

// CutTypeResponse is the JSON view of a cut.
type CutTypeResponse struct {
	Code  string     `json:"code"`
	Names i18n.Names `json:"names"`
}
