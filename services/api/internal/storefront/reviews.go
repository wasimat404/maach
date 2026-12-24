package storefront

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"maach/services/api/internal/dbgen"
	"maach/services/api/internal/platform/httpx"
	"maach/services/api/internal/platform/redis"
)

// ReviewsPage is how many reviews a store's page is given at a time.
const ReviewsPage = 10

// PhotoLinker turns the key of a stored review photograph into a URL that
// shows it for a while. The photographs are in a private bucket.
type PhotoLinker interface {
	Link(ctx context.Context, key string) (string, error)
}

// ReviewPhoto is one photograph of a review. Key is what is cached and never
// sent; URL is made from it for each response, so that a cached review never
// carries a link that has run out.
type ReviewPhoto struct {
	Key    string `json:"key,omitempty"`
	URL    string `json:"url,omitempty"`
	Width  int32  `json:"width"`
	Height int32  `json:"height"`
}

// Review is a review as anyone may read it on a store's page. It says nothing
// of who wrote it or which order it was for.
type Review struct {
	ID             uuid.UUID     `json:"id"`
	Rating         int16         `json:"rating"`
	FishRating     *int16        `json:"fish_rating"`
	DeliveryRating *int16        `json:"delivery_rating"`
	Text           *string       `json:"text"`
	Photos         []ReviewPhoto `json:"photos"`
	CreatedAt      time.Time     `json:"created_at"`
}

// reviewsPage is a page of a store's reviews and whether more follow it.
type reviewsPage struct {
	Reviews []Review `json:"reviews"`
	More    bool     `json:"more"`
}

func reviewsKey(slug string) string { return keyPrefix + "reviews:" + slug }

// Reviews returns a page of an approved store's reviews, newest first, with a
// cursor for the page after it when there is one. A review an admin has taken
// down is not among them.
//
// The first page is what every visitor to the store's page is shown, so it is
// cached, one entry per store, and dropped with the store's page when a
// review is written or taken down. A later page is asked for by the few who
// press "more", with a cursor of their own making for all we know, so it is
// read each time and never stored.
func (s *Service) Reviews(ctx context.Context, slug string, after *httpx.Cursor, now time.Time) ([]Review, *string, error) {
	shop, _, err := s.Shop(ctx, slug, now)
	if err != nil {
		return nil, nil, err
	}

	var page reviewsPage
	if after == nil {
		page, err = redis.Fetch(ctx, s.cache, reviewsKey(slug), cacheTTL, func(ctx context.Context) (reviewsPage, error) {
			return s.loadReviews(ctx, shop.ID, nil)
		})
	} else {
		page, err = s.loadReviews(ctx, shop.ID, after)
	}
	if err != nil {
		return nil, nil, err
	}

	// The entry is shared between requests, so the links are put on a copy.
	reviews := make([]Review, len(page.Reviews))
	for i, review := range page.Reviews {
		reviews[i] = review
		reviews[i].Photos = make([]ReviewPhoto, len(review.Photos))
		for j, photo := range review.Photos {
			url, err := s.photos.Link(ctx, photo.Key)
			if err != nil {
				return nil, nil, err
			}
			reviews[i].Photos[j] = ReviewPhoto{URL: url, Width: photo.Width, Height: photo.Height}
		}
	}
	var next *string
	if page.More && len(reviews) > 0 {
		last := reviews[len(reviews)-1]
		cursor := httpx.Cursor{CreatedAt: last.CreatedAt, ID: last.ID}.Encode()
		next = &cursor
	}
	return reviews, next, nil
}

// loadReviews reads one page of a store's public reviews with the keys of
// their photographs.
func (s *Service) loadReviews(ctx context.Context, vendorID uuid.UUID, after *httpx.Cursor) (reviewsPage, error) {
	params := dbgen.ListPublicReviewsParams{VendorID: vendorID, PageLimit: ReviewsPage + 1}
	if after != nil {
		params.BeforeCreatedAt = &after.CreatedAt
		params.BeforeID = uuid.NullUUID{UUID: after.ID, Valid: true}
	}
	rows, err := s.queries.ListPublicReviews(ctx, params)
	if err != nil {
		return reviewsPage{}, fmt.Errorf("storefront: list reviews: %w", err)
	}
	page := reviewsPage{More: len(rows) > ReviewsPage}
	if page.More {
		rows = rows[:ReviewsPage]
	}

	page.Reviews = make([]Review, len(rows))
	at := make(map[uuid.UUID]int, len(rows))
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		page.Reviews[i] = Review{
			ID: r.ID, Rating: r.Rating, FishRating: r.FishRating, DeliveryRating: r.DeliveryRating,
			Text: r.Text, Photos: []ReviewPhoto{}, CreatedAt: r.CreatedAt,
		}
		at[r.ID], ids[i] = i, r.ID
	}
	if len(rows) == 0 {
		return page, nil
	}
	photos, err := s.queries.ListPhotosForReviews(ctx, ids)
	if err != nil {
		return reviewsPage{}, fmt.Errorf("storefront: list review photographs: %w", err)
	}
	for _, p := range photos {
		i := at[p.ReviewID]
		page.Reviews[i].Photos = append(page.Reviews[i].Photos, ReviewPhoto{Key: p.Key, Width: p.Width, Height: p.Height})
	}
	return page, nil
}
