package push

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"
	"go.uber.org/zap"

	"maach/services/api/internal/dbgen"
)

// MessageTTL is how long a notification is worth pushing. "Your order is on
// its way" an hour late is noise; by then the person has the app's inbox.
// Jobs for older notifications are dropped, and a push service is told to
// hold a message for an offline browser no longer than what is left of this.
const MessageTTL = time.Hour

// workerConcurrency is how many jobs one worker process runs at once. Each is
// a short HTTPS request to a push service.
const workerConcurrency = 20

// WorkerOptions are what a Worker needs beyond its connections.
type WorkerOptions struct {
	Keys Keys
	// Subject is who a push service should contact about our traffic: a
	// "mailto:" address or an https URL (RFC 8292, the "sub" claim).
	Subject string
	// Queue is the queue to serve; its jobs are the ones this worker runs.
	Queue *Queue

	// The rest are for tests; zero values are what production uses.

	// HTTPClient sends to the push services.
	HTTPClient *http.Client
	// PollEvery is how often an idle worker looks for new and for due jobs.
	PollEvery time.Duration
	// RetryAfter overrides the wait before the n-th retry.
	RetryAfter func(n int) time.Duration
}

// Worker runs the push queue's jobs.
type Worker struct {
	q       *dbgen.Queries
	queue   *Queue
	keys    Keys
	subject string
	client  *http.Client
	log     *zap.Logger
	srv     *asynq.Server
}

// NewWorker returns a Worker that has not started.
func NewWorker(pool *pgxpool.Pool, rdb goredis.UniversalClient, opts WorkerOptions, log *zap.Logger) *Worker {
	w := &Worker{
		q: dbgen.New(pool), queue: opts.Queue, keys: opts.Keys,
		// The library adds "mailto:" itself to anything that is not an https URL.
		subject: strings.TrimPrefix(opts.Subject, "mailto:"),
		client:  opts.HTTPClient, log: log,
	}
	if w.client == nil {
		w.client = &http.Client{
			Timeout: 10 * time.Second,
			// A push service has no reason to send us elsewhere, and
			// following a redirect would post to a host nobody checked.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	retry := opts.RetryAfter
	if retry == nil {
		retry = func(n int) time.Duration { return retryAfter[min(max(n, 1), len(retryAfter))-1] }
	}
	poll := opts.PollEvery
	if poll == 0 {
		// A store has ten minutes to answer an order; a quarter of a second
		// between looks costs a few Redis commands a second per worker.
		poll = 250 * time.Millisecond
	}
	w.srv = asynq.NewServerFromRedisClient(rdb, asynq.Config{
		Concurrency:              workerConcurrency,
		Queues:                   map[string]int{opts.Queue.name: 1},
		TaskCheckInterval:        poll,
		DelayedTaskCheckInterval: poll,
		RetryDelayFunc:           func(n int, _ error, _ *asynq.Task) time.Duration { return retry(n) },
		ErrorHandler: asynq.ErrorHandlerFunc(func(_ context.Context, task *asynq.Task, err error) {
			log.Warn("push job failed", zap.String("job", task.Type()), zap.Error(err))
		}),
		Logger:   log.Sugar(),
		LogLevel: asynq.WarnLevel,
	})
	return w
}

// Start begins running jobs in the background.
func (w *Worker) Start() error {
	mux := asynq.NewServeMux()
	mux.HandleFunc(taskNotice, w.fanOut)
	mux.HandleFunc(taskSend, w.send)
	if err := w.srv.Start(mux); err != nil {
		return fmt.Errorf("push: start worker: %w", err)
	}
	return nil
}

// Shutdown waits for running jobs to finish and stops. Jobs that do not
// finish in time go back on the queue for another worker.
func (w *Worker) Shutdown() { w.srv.Shutdown() }

// fanOut turns one notification into one send job per browser of the person
// it is for.
func (w *Worker) fanOut(ctx context.Context, task *asynq.Task) error {
	var job noticeJob
	if err := json.Unmarshal(task.Payload(), &job); err != nil {
		return fmt.Errorf("push: unreadable notice job: %w", asynq.SkipRetry)
	}
	notice, _, ok, err := w.fresh(ctx, job.NotificationID)
	if err != nil || !ok {
		return err
	}
	ids, err := w.q.ListPushSubscriptionIDs(ctx, notice.UserID)
	if err != nil {
		return fmt.Errorf("push: list subscriptions: %w", err)
	}
	for _, id := range ids {
		name := "send:" + notice.ID.String() + ":" + id.String()
		if err := w.queue.enqueue(ctx, taskSend, name, sendJob{NotificationID: notice.ID, SubscriptionID: id}); err != nil {
			// Retrying queues them all again; the ones already waiting are
			// recognised by their id and not doubled.
			return fmt.Errorf("push: queue send: %w", err)
		}
	}
	return nil
}

// fresh loads a notification that is still worth pushing, and how much of
// MessageTTL it has left. ok is false, with no error, when it has been deleted
// or has grown too old.
func (w *Worker) fresh(ctx context.Context, id uuid.UUID) (notice dbgen.Notification, left time.Duration, ok bool, err error) {
	row, err := w.q.GetNotificationWithAge(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return notice, 0, false, nil
	}
	if err != nil {
		return notice, 0, false, fmt.Errorf("push: load notification: %w", err)
	}
	left = MessageTTL - time.Duration(row.AgeSeconds*float64(time.Second))
	return row.Notification, left, left > 0, nil
}

// Message is what a browser's service worker receives and turns into a
// notification on screen: the same fields the inbox serves.
type Message struct {
	ID        uuid.UUID       `json:"id"`
	Kind      string          `json:"kind"`
	Title     string          `json:"title"`
	Body      string          `json:"body"`
	Data      json.RawMessage `json:"data"`
	CreatedAt time.Time       `json:"created_at"`
}

// send delivers one notification to one browser.
func (w *Worker) send(ctx context.Context, task *asynq.Task) error {
	var job sendJob
	if err := json.Unmarshal(task.Payload(), &job); err != nil {
		return fmt.Errorf("push: unreadable send job: %w", asynq.SkipRetry)
	}
	notice, left, ok, err := w.fresh(ctx, job.NotificationID)
	if err != nil || !ok {
		return err
	}
	sub, err := w.q.GetPushSubscription(ctx, job.SubscriptionID)
	if errors.Is(err, pgx.ErrNoRows) {
		// Switched off, or the person signed out, since the job was queued.
		return nil
	}
	if err != nil {
		return fmt.Errorf("push: load subscription: %w", err)
	}
	// The browser may have changed hands since the job was queued.
	if sub.UserID != notice.UserID {
		return nil
	}

	message, err := json.Marshal(Message{
		ID: notice.ID, Kind: notice.Kind, Title: notice.Title, Body: notice.Body, Data: notice.Data, CreatedAt: notice.CreatedAt,
	})
	if err != nil {
		return fmt.Errorf("push: encode message: %w", asynq.SkipRetry)
	}
	res, err := webpush.SendNotificationWithContext(ctx, message,
		&webpush.Subscription{Endpoint: sub.Endpoint, Keys: webpush.Keys{P256dh: sub.P256dh, Auth: sub.Auth}},
		&webpush.Options{
			HTTPClient: w.client, Subscriber: w.subject,
			VAPIDPublicKey: w.keys.Public, VAPIDPrivateKey: w.keys.Private,
			TTL: int(left.Seconds()),
			// Order news is wanted now, on a phone that may be asleep.
			Urgency: webpush.UrgencyHigh,
		})
	if err != nil {
		// An endpoint is a secret between the browser and us: whoever holds
		// it can try to send to that browser. net/http puts the URL in its
		// errors, and errors are logged, so keep only the cause.
		var failed *url.Error
		if errors.As(err, &failed) {
			err = failed.Err
		}
		return fmt.Errorf("push: send: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	// Read what little a push service answers so the connection can be reused.
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4<<10))

	switch {
	case res.StatusCode >= 200 && res.StatusCode < 300:
		return nil
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		// The browser unsubscribed or was uninstalled. It will not come back
		// under this endpoint.
		if err := w.q.DeletePushSubscriptionByID(ctx, sub.ID); err != nil {
			return fmt.Errorf("push: forget a dead subscription: %w", err)
		}
		return nil
	case res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500:
		return fmt.Errorf("push: the push service answered %d", res.StatusCode)
	default:
		// 400, 401, 403, 413: the fault is in what we sent or in our keys.
		// The same request would fail the same way, and the subscription may
		// be fine, so it is kept.
		w.log.Error("a push service refused a message",
			zap.Int("status", res.StatusCode), zap.String("subscription_id", sub.ID.String()),
			zap.String("notification_id", notice.ID.String()))
		return fmt.Errorf("push: the push service answered %d: %w", res.StatusCode, asynq.SkipRetry)
	}
}
