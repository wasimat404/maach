package push

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	goredis "github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

// QueueName is the Redis queue push jobs wait in.
const QueueName = "push"

// Two kinds of job. A notification becomes one "notice" job, which looks up
// the person's browsers and queues one "send" job for each. Sending is a job
// per browser so that one browser's push service being slow or down is
// retried alone, without sending to the others again.
const (
	taskNotice = "push:notice"
	taskSend   = "push:send"
)

type noticeJob struct {
	NotificationID uuid.UUID `json:"notification_id"`
}

type sendJob struct {
	NotificationID uuid.UUID `json:"notification_id"`
	SubscriptionID uuid.UUID `json:"subscription_id"`
}

// retryAfter is how long a failed job waits before each further attempt. A
// notice about an order is worth little after a while, so the attempts end
// inside MessageTTL.
var retryAfter = []time.Duration{10 * time.Second, 30 * time.Second, 2 * time.Minute, 5 * time.Minute, 15 * time.Minute}

// jobTimeout bounds one attempt at one job.
const jobTimeout = 20 * time.Second

// enqueueTimeout bounds handing a job to Redis. It runs after a request's
// work is committed and must not hold the response up for long.
const enqueueTimeout = 2 * time.Second

// Queue hands notifications to the worker that sends them.
type Queue struct {
	client *asynq.Client
	name   string
	log    *zap.Logger
}

// NewQueue returns a Queue on rdb. name is QueueName outside tests.
func NewQueue(rdb goredis.UniversalClient, name string, log *zap.Logger) *Queue {
	return &Queue{client: asynq.NewClientFromRedisClient(rdb), name: name, log: log}
}

// Notified queues the sending of notifications that have just been committed.
//
// It reports nothing to its caller. The notifications are already in each
// person's inbox, which is the record; a push is a nudge on top. If Redis
// cannot take the job the nudge is lost, the failure is logged, and the
// request that caused it still succeeds.
func (q *Queue) Notified(ctx context.Context, notificationIDs []uuid.UUID) {
	if len(notificationIDs) == 0 {
		return
	}
	// The request may end the moment its response is written.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), enqueueTimeout)
	defer cancel()
	for _, id := range notificationIDs {
		if err := q.enqueue(ctx, taskNotice, "notice:"+id.String(), noticeJob{NotificationID: id}); err != nil {
			q.log.Warn("could not queue a notification for push; it is in the inbox only",
				zap.String("notification_id", id.String()), zap.Error(err))
		}
	}
}

// enqueue adds a job under an id of its own, so that queueing the same work
// twice while the first is still waiting adds nothing.
func (q *Queue) enqueue(ctx context.Context, kind, id string, job any) error {
	payload, err := json.Marshal(job)
	if err != nil {
		return fmt.Errorf("push: encode %s job: %w", kind, err)
	}
	_, err = q.client.EnqueueContext(ctx, asynq.NewTask(kind, payload),
		asynq.Queue(q.name), asynq.TaskID(id), asynq.MaxRetry(len(retryAfter)), asynq.Timeout(jobTimeout))
	if errors.Is(err, asynq.ErrTaskIDConflict) {
		return nil
	}
	return err
}
