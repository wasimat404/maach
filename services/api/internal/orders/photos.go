package orders

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"maach/services/api/internal/platform/redis"
	"maach/services/api/internal/platform/storage"
)

// Limits on the photographs a customer attaches to an order: to its review,
// or to a report that something was wrong with it. The two are kept the same
// way and held to the same limits.
//
// The app shrinks a photograph before sending it, so what arrives is small:
// the longer side at most 1600 pixels, a few hundred kilobytes. The limits
// here are a little above that and are what the API holds everyone to,
// because the app is not the only thing that can call it.
const (
	// MaxReviewPhotos is how many photographs one review, or one report of a
	// problem, may carry.
	MaxReviewPhotos = 3
	// MaxPhotoBytes is the largest upload accepted.
	MaxPhotoBytes = 1_500_000
	// maxPhotoSide bounds each side of a photograph, in pixels. With
	// MaxPhotoBytes it bounds the memory a decode takes: 2048 x 2048 pixels at
	// three bytes each is 12 MB.
	maxPhotoSide = 2048
	// PhotoContentType is the one kind of file accepted, and what is stored.
	PhotoContentType = "image/jpeg"

	// photoUploadTTL is how long an upload URL works. A review is written in
	// one sitting.
	photoUploadTTL = 5 * time.Minute
	// PhotoURLTTL is how long a link to a stored photograph works. A list of
	// reviews may be reused for half a minute, so this is far longer than that.
	PhotoURLTTL = 15 * time.Minute
	// photoUploadsPerHour is how many upload URLs one person may be given in
	// an hour, for reviews and reports together: enough to change one's mind
	// about every photograph of several, far too few to use the bucket as
	// storage.
	photoUploadsPerHour = 30
	// photoFilingsPerHour is how many reviews or reports with photographs
	// one person may send in an hour, counted whether or not they are
	// accepted. Each one makes the API fetch, decode and write out its
	// photographs before it is known whether the review will stand, so a
	// submission that names two real photographs and a third that does not
	// exist costs all of that work and can be sent again. A person writes
	// one review per order; twenty an hour is far beyond any of them.
	photoFilingsPerHour = 20
	// photoQuality is the JPEG quality photographs are written out at.
	photoQuality = 85
	// decodesAtOnce is how many photographs one process decodes at a time.
	// Decoding is the only memory-hungry thing the API does.
	decodesAtOnce = 2
)

// What can be wrong with a photograph named in a review or a report.
var (
	// ErrPhotoMissing means no upload exists under a key that was named, or
	// the key is not one that was handed out for this order and this purpose.
	ErrPhotoMissing = errors.New("orders: a photograph that was named was not uploaded")
	// ErrPhotoInvalid means an upload is not a JPEG photograph within the limits.
	ErrPhotoInvalid = errors.New("orders: an upload is not a photograph we can accept")
	// ErrTooManyPhotos means more than MaxReviewPhotos were named, or one twice.
	ErrTooManyPhotos = errors.New("orders: at most three photographs, each once")
)

// PhotoUploadLimitError means the person has been given as many upload URLs
// as they may have for now.
type PhotoUploadLimitError struct {
	RetryAfter time.Duration
}

func (e *PhotoUploadLimitError) Error() string { return "orders: photo upload url limit reached" }

// PhotoUpload is where a browser sends one photograph, and the key to name it
// by when the review or the report is sent.
type PhotoUpload struct {
	Key       string    `json:"key"`
	UploadURL string    `json:"upload_url"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Photo is a stored photograph with a link that shows it.
type Photo struct {
	URL    string `json:"url"`
	Width  int32  `json:"width"`
	Height int32  `json:"height"`
}

// Photos keeps the photographs customers attach to reviews and to reports of
// a problem.
//
// A photograph comes in two steps, as a store's documents do. The browser
// uploads it straight to the bucket under uploads/, through a URL that takes
// one file of a stated size. When the review or the report is sent, each
// upload is read, decoded and written out again as a new JPEG under reviews/
// or issues/, where no upload URL has ever pointed, and that copy is the one
// shown.
//
// Writing it out again is the point. A phone's photograph carries where it
// was taken, to within a few metres, and when; a review is public and is
// usually written at home, and a report is read by the store. A re-encoded
// image carries pixels and nothing else. It also means that what is served
// under our name was produced by our own encoder, whatever bytes were
// uploaded.
type Photos struct {
	bucket  *storage.Bucket
	limiter *redis.Limiter
	log     *zap.Logger
	// slots holds decodesAtOnce tokens; a decode takes one.
	slots chan struct{}
}

// NewPhotos returns the keeper of customers' photographs in bucket.
func NewPhotos(bucket *storage.Bucket, limiter *redis.Limiter, log *zap.Logger) *Photos {
	return &Photos{bucket: bucket, limiter: limiter, log: log, slots: make(chan struct{}, decodesAtOnce)}
}

// An album is one set of photographs: where the customer's uploads for it
// arrive, and where the copies made of them are kept.
type album struct {
	// uploads is the prefix the customer's own files arrive under. The order
	// is in it, so that a key handed out for one order cannot be attached to
	// anything of another's; so is what the photographs are for, so that one
	// uploaded for a review cannot be attached to a report or the other way
	// round.
	uploads string
	// kept is where the copy of the photograph in a position lives, counting
	// from 1.
	kept func(position int) string
}

// reviewUploads is where uploads for the review of an order arrive.
func reviewUploads(orderID uuid.UUID) string {
	return "uploads/reviews/" + orderID.String() + "/"
}

// issueUploads is where uploads for the report of a problem with an order arrive.
func issueUploads(orderID uuid.UUID) string {
	return "uploads/issues/" + orderID.String() + "/"
}

// reviewAlbum is the photographs of one review.
func reviewAlbum(orderID, vendorID, reviewID uuid.UUID) album {
	return album{uploads: reviewUploads(orderID), kept: func(position int) string {
		return fmt.Sprintf("reviews/%s/%s/%d.jpg", vendorID, reviewID, position)
	}}
}

// issueAlbum is the photographs of one report of a problem.
func issueAlbum(orderID, vendorID, issueID uuid.UUID) album {
	return album{uploads: issueUploads(orderID), kept: func(position int) string {
		return fmt.Sprintf("issues/%s/%s/%d.jpg", vendorID, issueID, position)
	}}
}

// presign hands out an upload URL for one photograph, under the prefix its
// album takes uploads at.
func (p *Photos) presign(ctx context.Context, userID uuid.UUID, uploads string, size int64, now time.Time) (PhotoUpload, error) {
	decision, err := p.limiter.Allow(ctx, "review-photo:"+userID.String(), photoUploadsPerHour, time.Hour)
	if err != nil {
		return PhotoUpload{}, fmt.Errorf("orders: photo upload limit: %w", err)
	}
	if !decision.Allowed {
		return PhotoUpload{}, &PhotoUploadLimitError{RetryAfter: decision.RetryAfter}
	}
	key := uploads + uuid.NewString() + ".jpg"
	url, err := p.bucket.PresignPut(ctx, key, PhotoContentType, size, photoUploadTTL)
	if err != nil {
		return PhotoUpload{}, err
	}
	return PhotoUpload{Key: key, UploadURL: url, ExpiresAt: now.Add(photoUploadTTL)}, nil
}

// filed is a photograph that has been written out under its final key.
type filed struct {
	key           string
	width, height int32
}

// file turns the uploads named for an album into its photographs: each is
// read, checked, re-encoded and written under the album's own keys. It
// returns them in order. On any failure it removes what it had written and
// returns the error; nothing is left behind for a review or a report that
// will not exist.
//
// by is who is sending them, and is who the hourly limit is counted against
// (photoFilingsPerHour). The limit is checked before anything is read, and a
// limiter that cannot be asked refuses: this is the expensive thing the API
// does, and it is not done on trust.
func (p *Photos) file(ctx context.Context, by uuid.UUID, into album, uploads []string) ([]filed, error) {
	if len(uploads) > MaxReviewPhotos {
		return nil, ErrTooManyPhotos
	}
	if len(uploads) == 0 {
		return nil, nil
	}
	seen := make(map[string]bool, len(uploads))
	for _, key := range uploads {
		// Only a key under the album's own prefix, with nothing after it that
		// could climb out, is one we handed out for it.
		name, ours := strings.CutPrefix(key, into.uploads)
		if !ours || name == "" || strings.ContainsAny(name, "/\\") {
			return nil, ErrPhotoMissing
		}
		if seen[key] {
			return nil, ErrTooManyPhotos
		}
		seen[key] = true
	}
	decision, err := p.limiter.Allow(ctx, "photo-filing:"+by.String(), photoFilingsPerHour, time.Hour)
	if err != nil {
		return nil, fmt.Errorf("orders: photo filing limit: %w", err)
	}
	if !decision.Allowed {
		return nil, &PhotoUploadLimitError{RetryAfter: decision.RetryAfter}
	}

	photos := make([]filed, 0, len(uploads))
	for i, key := range uploads {
		photo, err := p.fileOne(ctx, key, into.kept(i+1))
		if err != nil {
			p.discard(ctx, photos)
			return nil, err
		}
		photos = append(photos, photo)
	}
	return photos, nil
}

// fileOne reads one upload and writes it out again, clean, under kept.
func (p *Photos) fileOne(ctx context.Context, upload, kept string) (filed, error) {
	raw, err := p.bucket.Read(ctx, upload, MaxPhotoBytes)
	switch {
	case errors.Is(err, storage.ErrNotFound):
		return filed{}, ErrPhotoMissing
	case errors.Is(err, storage.ErrTooLarge):
		return filed{}, ErrPhotoInvalid
	case err != nil:
		return filed{}, err
	}

	clean, width, height, err := p.reencode(ctx, raw)
	if err != nil {
		return filed{}, err
	}
	if err := p.bucket.Write(ctx, kept, PhotoContentType, clean); err != nil {
		return filed{}, err
	}
	return filed{key: kept, width: width, height: height}, nil
}

// reencode decodes a JPEG and encodes its pixels as a new one. It returns
// ErrPhotoInvalid for anything that is not a JPEG within the size limits.
func (p *Photos) reencode(ctx context.Context, raw []byte) (clean []byte, width, height int32, err error) {
	// The header says how big the picture is. It is read first, so that a
	// small file that claims to be enormous is refused before any memory is
	// set aside for its pixels.
	header, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || format != "jpeg" || header.Width < 1 || header.Height < 1 ||
		header.Width > maxPhotoSide || header.Height > maxPhotoSide {
		return nil, 0, 0, ErrPhotoInvalid
	}

	select {
	case p.slots <- struct{}{}:
		defer func() { <-p.slots }()
	case <-ctx.Done():
		return nil, 0, 0, ctx.Err()
	}

	picture, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, 0, 0, ErrPhotoInvalid
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, picture, &jpeg.Options{Quality: photoQuality}); err != nil {
		return nil, 0, 0, fmt.Errorf("orders: encode photograph: %w", err)
	}
	bounds := picture.Bounds()
	return out.Bytes(), int32(bounds.Dx()), int32(bounds.Dy()), nil //nolint:gosec // both are at most maxPhotoSide
}

// cleanupTimeout bounds the deletes that follow a review or a report, which
// run after the request that caused them may have gone away.
const cleanupTimeout = 10 * time.Second

// discard removes photographs written for a review or a report that did not
// come to be. A failure is logged and left: the object is under an id that no
// row has, so nothing will ever link to it.
func (p *Photos) discard(ctx context.Context, photos []filed) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	for _, photo := range photos {
		if err := p.bucket.Delete(ctx, photo.key); err != nil {
			p.log.Warn("could not remove a photograph of something that was not made", zap.String("key", photo.key), zap.Error(err))
		}
	}
}

// forget removes the customer's own uploads once the copies have been made.
// They are the files with the metadata in them, so they should not linger; a
// lifecycle rule on uploads/ catches any this misses.
func (p *Photos) forget(ctx context.Context, uploads []string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	for _, key := range uploads {
		if err := p.bucket.Delete(ctx, key); err != nil {
			p.log.Warn("could not remove a photograph's upload", zap.String("key", key), zap.Error(err))
		}
	}
}

// Link returns a URL that shows a stored photograph for PhotoURLTTL. The
// bucket is private; this is the only way a photograph is seen.
func (p *Photos) Link(ctx context.Context, key string) (string, error) {
	return p.bucket.PresignGet(ctx, key, PhotoURLTTL)
}
