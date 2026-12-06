package outbox

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/ityuan/go-jeepay/pkg/mq"
)

type Dispatcher struct {
	Store       *Store
	Broker      mq.Broker
	WorkerID    string
	BatchSize   int
	Lease       time.Duration
	Interval    time.Duration
	MaxAttempts int
}

func (d *Dispatcher) Run(ctx context.Context) error {
	if d.Store == nil || d.Broker == nil {
		return errors.New("outbox store and broker are required")
	}
	interval := d.Interval
	if interval <= 0 {
		interval = time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		if err := d.RunOnce(ctx); err != nil && ctx.Err() == nil {
			slog.Error("outbox dispatch cycle failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (d *Dispatcher) RunOnce(ctx context.Context) error {
	if d.Store == nil || d.Broker == nil {
		return errors.New("outbox store and broker are required")
	}
	worker := d.WorkerID
	if worker == "" {
		worker = "outbox-worker"
	}
	batch := d.BatchSize
	if batch < 1 {
		batch = 100
	}
	events, err := d.Store.Claim(ctx, worker, batch, d.Lease)
	if err != nil {
		return err
	}
	maxAttempts := d.MaxAttempts
	if maxAttempts < 1 {
		maxAttempts = 12
	}

	for _, event := range events {
		message := mq.Message{
			ID: event.EventID, EventType: event.EventType,
			Payload: event.Payload, CreatedAt: event.CreatedAt,
		}
		if err := d.Broker.Publish(ctx, event.Topic, message); err != nil {
			if event.Attempts+1 >= maxAttempts {
				if markErr := d.Store.MarkDead(ctx, event.ID, worker, err); markErr != nil {
					return markErr
				}
			} else if markErr := d.Store.MarkRetry(ctx, event.ID, worker, retryDelay(event.Attempts+1), err); markErr != nil {
				return markErr
			}
			continue
		}
		if err := d.Store.MarkPublished(ctx, event.ID, worker); err != nil {
			return err
		}
	}
	return nil
}

func retryDelay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	if attempt > 8 {
		attempt = 8
	}
	return time.Duration(1<<uint(attempt-1)) * time.Second
}
