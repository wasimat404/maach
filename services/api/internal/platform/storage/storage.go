// Package storage is the S3 access the API needs: presigned browser uploads and
// downloads for one private bucket, plus the metadata lookup that confirms an
// upload really happened.
package storage

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws/smithy-go"
)

// ErrNotFound means the bucket has no object under the requested key.
var ErrNotFound = errors.New("storage: object not found")

// Options selects the bucket. Credentials come from the standard AWS chain
// (environment locally, the pod's IAM role in production).
type Options struct {
	Region string
	Bucket string
	// Endpoint overrides the S3 endpoint, for LocalStack. Empty means AWS.
	Endpoint string
}

// Bucket is a handle on one private S3 bucket.
type Bucket struct {
	client  *s3.Client
	presign *s3.PresignClient
	name    string
}

// Object is the metadata S3 holds for an uploaded object.
type Object struct {
	Size        int64
	ContentType string
}

// Open returns a handle on the bucket. It does not contact S3.
func Open(ctx context.Context, opts Options) (*Bucket, error) {
	cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(opts.Region))
	if err != nil {
		return nil, fmt.Errorf("storage: load aws config: %w", err)
	}
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		if opts.Endpoint != "" {
			o.BaseEndpoint = aws.String(opts.Endpoint)
			// LocalStack serves buckets under the path, not as subdomains.
			o.UsePathStyle = true
		}
		// A presigned PUT is sent by a browser, which cannot add the SDK's optional
		// checksum headers; only send checksums where S3 requires them.
		o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
	})
	return &Bucket{client: client, presign: s3.NewPresignClient(client), name: opts.Bucket}, nil
}

// PresignPut returns a URL that accepts one PUT of exactly size bytes with the
// given content type under key, until ttl has passed. Both values are part of
// the signature, so the uploader cannot substitute a larger or different file.
func (b *Bucket) PresignPut(ctx context.Context, key, contentType string, size int64, ttl time.Duration) (string, error) {
	req, err := b.presign.PresignPutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(b.name),
		Key:           aws.String(key),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(size),
	}, s3.WithPresignExpires(ttl))
	if err != nil {
		return "", fmt.Errorf("storage: presign put: %w", err)
	}
	return req.URL, nil
}

// PresignGet returns a URL that serves the object under key until ttl has passed.
func (b *Bucket) PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error) {
	req, err := b.presign.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(b.name),
		Key:    aws.String(key),
	}, s3.WithPresignExpires(ttl))
	if err != nil {
		return "", fmt.Errorf("storage: presign get: %w", err)
	}
	return req.URL, nil
}

// Head returns the metadata of the object under key, or ErrNotFound.
func (b *Bucket) Head(ctx context.Context, key string) (Object, error) {
	out, err := b.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: aws.String(b.name), Key: aws.String(key)})
	if err != nil {
		var notFound *types.NotFound
		var apiErr smithy.APIError
		if errors.As(err, &notFound) || (errors.As(err, &apiErr) && (apiErr.ErrorCode() == "NotFound" || apiErr.ErrorCode() == "NoSuchKey")) {
			return Object{}, ErrNotFound
		}
		return Object{}, fmt.Errorf("storage: head object: %w", err)
	}
	return Object{Size: aws.ToInt64(out.ContentLength), ContentType: aws.ToString(out.ContentType)}, nil
}

// Copy makes a copy of the object under from at to, inside the bucket. S3
// does the copying; the bytes do not pass through us.
func (b *Bucket) Copy(ctx context.Context, from, to string) error {
	_, err := b.client.CopyObject(ctx, &s3.CopyObjectInput{
		Bucket: aws.String(b.name),
		Key:    aws.String(to),
		// The source is named as bucket/key, with the key escaped as a path.
		CopySource: aws.String(b.name + "/" + (&url.URL{Path: from}).EscapedPath()),
	})
	if err != nil {
		var apiErr smithy.APIError
		if errors.As(err, &apiErr) && apiErr.ErrorCode() == "NoSuchKey" {
			return ErrNotFound
		}
		return fmt.Errorf("storage: copy object: %w", err)
	}
	return nil
}

// Delete removes the object under key. Deleting a missing object is not an error.
func (b *Bucket) Delete(ctx context.Context, key string) error {
	if _, err := b.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(b.name), Key: aws.String(key)}); err != nil {
		return fmt.Errorf("storage: delete object: %w", err)
	}
	return nil
}
