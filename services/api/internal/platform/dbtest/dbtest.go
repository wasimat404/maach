// Package dbtest provisions throwaway Postgres databases, Redis URLs and S3
// buckets for integration tests. Tests run against the real services, never fakes.
package dbtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"

	"maach/services/api/internal/platform/db"
	"maach/services/api/internal/platform/redis"
	"maach/services/api/internal/platform/storage"
)

// NewDatabase creates an empty database on the server named by TEST_DATABASE_URL
// and returns its URL. The database is dropped when the test finishes.
//
// Without TEST_DATABASE_URL the test fails, unless -short was passed, in which
// case it is skipped. A silently skipped database test in CI would be a hole.
func NewDatabase(t *testing.T) string {
	t.Helper()
	adminURL := requireEnv(t, "TEST_DATABASE_URL")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatalf("dbtest: connect to TEST_DATABASE_URL: %v", err)
	}
	defer func() { _ = admin.Close(context.Background()) }()

	name := "maach_test_" + randomHex(t)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatalf("dbtest: create database: %v", err)
	}

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		conn, err := pgx.Connect(ctx, adminURL)
		if err != nil {
			t.Errorf("dbtest: connect for cleanup: %v", err)
			return
		}
		defer func() { _ = conn.Close(context.Background()) }()
		if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
			t.Errorf("dbtest: drop database %s: %v", name, err)
		}
	})

	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatalf("dbtest: TEST_DATABASE_URL must be a postgres:// URL: %v", err)
	}
	u.Path = "/" + name
	return u.String()
}

// NewMigratedPool creates a throwaway database, applies every migration and
// returns the application pool for it.
func NewMigratedPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	m, err := db.NewMigrator(url)
	if err != nil {
		t.Fatalf("dbtest: migrator: %v", err)
	}
	if _, err := m.Up(ctx); err != nil {
		t.Fatalf("dbtest: migrate up: %v", err)
	}
	if err := m.Close(); err != nil {
		t.Fatalf("dbtest: close migrator: %v", err)
	}

	pool, err := db.OpenWith(ctx, applicationPool(t, ctx, url))
	if err != nil {
		t.Fatalf("dbtest: open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// applicationPool describes the pool a test's application code gets for the
// database at direct, which has just been migrated.
//
// Ordinarily that is a direct connection as whoever TEST_DATABASE_URL signs
// in as. With TEST_DATABASE_POOLER_URL set (`make test-pooled`) it is what
// production behind a pooler would have instead: a connection through
// PgBouncer in transaction mode, as the role that may only read and write
// rows. The whole suite then doubles as the test that nothing in the
// application needs a session of its own, or more than that role is given.
func applicationPool(t *testing.T, ctx context.Context, direct string) db.Options {
	t.Helper()
	options := db.Options{URL: direct, Name: "maach-api", MaxConns: db.DefaultMainConns}
	pooler := os.Getenv("TEST_DATABASE_POOLER_URL")
	if pooler == "" {
		return options
	}

	owner, err := pgx.Connect(ctx, direct)
	if err != nil {
		t.Fatalf("dbtest: connect to grant the application role: %v", err)
	}
	defer func() { _ = owner.Close(context.Background()) }()
	if err := db.Grant(ctx, owner); err != nil {
		t.Fatalf("dbtest: %v (were the roles created? `make pooler-up` does it)", err)
	}

	through, err := url.Parse(pooler)
	if err != nil {
		t.Fatalf("dbtest: TEST_DATABASE_POOLER_URL must be a postgres:// URL: %v", err)
	}
	to, err := url.Parse(direct)
	if err != nil {
		t.Fatalf("dbtest: %v", err)
	}
	through.Path = to.Path
	options.URL, options.Pooled = through.String(), true
	return options
}

// Pooling is the DATABASE_POOLING a command under test must be configured
// with to use a pool from NewMigratedPool: "transaction" when the suite is
// being run through a pooler, empty otherwise.
func Pooling() string {
	if os.Getenv("TEST_DATABASE_POOLER_URL") != "" {
		return "transaction"
	}
	return ""
}

// Owner returns a connection to the pool's database as whoever
// TEST_DATABASE_URL signs in as, straight to Postgres. It is for what a test
// arranges that the application itself may not do, such as adding a trigger:
// through a pooler the application's role cannot change the schema.
func Owner(t *testing.T, pool *pgxpool.Pool) *pgx.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, DirectURL(t, pool))
	if err != nil {
		t.Fatalf("dbtest: connect as the owner: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}

// DirectURL is where the pool's database is reached straight at Postgres, as
// whoever TEST_DATABASE_URL signs in as. Migrations run in a test connect here.
func DirectURL(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	direct, err := url.Parse(requireEnv(t, "TEST_DATABASE_URL"))
	if err != nil {
		t.Fatalf("dbtest: TEST_DATABASE_URL must be a postgres:// URL: %v", err)
	}
	direct.Path = "/" + pool.Config().ConnConfig.Database
	return direct.String()
}

// NewRedis connects to TEST_REDIS_URL. The database is shared between test
// packages running in parallel, so tests must use unique keys (random phone
// numbers and addresses) rather than flushing it.
func NewRedis(t *testing.T) *goredis.Client {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client, err := redis.Open(ctx, RedisURL(t))
	if err != nil {
		t.Fatalf("dbtest: open redis: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

// RandomPhone returns a valid, effectively unique Indian mobile number.
func RandomPhone(t *testing.T) string {
	t.Helper()
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000_000))
	if err != nil {
		t.Fatalf("dbtest: random: %v", err)
	}
	return fmt.Sprintf("+919%09d", n.Int64())
}

// RandomIP returns an effectively unique address in 10.0.0.0/8.
func RandomIP(t *testing.T) netip.Addr {
	t.Helper()
	var b [3]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatalf("dbtest: random: %v", err)
	}
	return netip.AddrFrom4([4]byte{10, b[0], b[1], b[2]})
}

// NewBucket creates a throwaway private bucket on the S3 endpoint in
// TEST_S3_ENDPOINT (LocalStack) and returns a handle on it. Credentials come
// from the environment, as they do for the API itself.
func NewBucket(t *testing.T) *storage.Bucket {
	t.Helper()
	endpoint := requireEnv(t, "TEST_S3_ENDPOINT")
	name := "maach-test-" + randomHex(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(TestRegion))
	if err != nil {
		t.Fatalf("dbtest: aws config: %v", err)
	}
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(endpoint)
		o.UsePathStyle = true
	})
	if _, err := client.CreateBucket(ctx, &s3.CreateBucketInput{
		Bucket:                    aws.String(name),
		CreateBucketConfiguration: &types.CreateBucketConfiguration{LocationConstraint: types.BucketLocationConstraint(TestRegion)},
	}); err != nil {
		t.Fatalf("dbtest: create bucket (is LocalStack running, and are AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY set to \"test\"?): %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		listed, err := client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{Bucket: aws.String(name)})
		if err != nil {
			t.Errorf("dbtest: list bucket %s: %v", name, err)
			return
		}
		for _, obj := range listed.Contents {
			if _, err := client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(name), Key: obj.Key}); err != nil {
				t.Errorf("dbtest: delete %s: %v", aws.ToString(obj.Key), err)
			}
		}
		if _, err := client.DeleteBucket(ctx, &s3.DeleteBucketInput{Bucket: aws.String(name)}); err != nil {
			t.Errorf("dbtest: delete bucket %s: %v", name, err)
		}
	})

	bucket, err := storage.Open(ctx, storage.Options{Region: TestRegion, Bucket: name, Endpoint: endpoint})
	if err != nil {
		t.Fatalf("dbtest: open bucket: %v", err)
	}
	return bucket
}

// RedisURL returns TEST_REDIS_URL under the same rules as NewDatabase.
func RedisURL(t *testing.T) string {
	t.Helper()
	return requireEnv(t, "TEST_REDIS_URL")
}

// TestRegion is the AWS region test buckets are created in.
const TestRegion = "ap-south-1"

func requireEnv(t *testing.T, key string) string {
	t.Helper()
	v := os.Getenv(key)
	if v != "" {
		return v
	}
	if testing.Short() {
		t.Skipf("%s is not set; skipping integration test in -short mode", key)
	}
	t.Fatalf("%s is not set; run `make test` (starts Postgres, Redis and LocalStack) or pass -short to run unit tests only", key)
	return ""
}

func randomHex(t *testing.T) string {
	t.Helper()
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatalf("dbtest: random: %v", err)
	}
	return hex.EncodeToString(b[:])
}

// Keys lists what a test bucket holds under a prefix, in key order. Tests use
// it to see that nothing was left behind; the API itself never lists a bucket.
func Keys(t *testing.T, bucket *storage.Bucket, prefix string) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg, err := awsconfig.LoadDefaultConfig(ctx, awsconfig.WithRegion(TestRegion))
	if err != nil {
		t.Fatalf("dbtest: aws config: %v", err)
	}
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(requireEnv(t, "TEST_S3_ENDPOINT"))
		o.UsePathStyle = true
	})
	listed, err := client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{Bucket: aws.String(bucket.Name()), Prefix: aws.String(prefix)})
	if err != nil {
		t.Fatalf("dbtest: list %s under %q: %v", bucket.Name(), prefix, err)
	}
	keys := make([]string, len(listed.Contents))
	for i, obj := range listed.Contents {
		keys[i] = aws.ToString(obj.Key)
	}
	slices.Sort(keys)
	return keys
}
