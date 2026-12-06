package outbox

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	StatusPending    = 0
	StatusProcessing = 1
	StatusPublished  = 2
	StatusRetry      = 3
	StatusDead       = 4
)

var ErrLeaseLost = errors.New("outbox lease lost")

type Event struct {
	ID               int64
	EventID          string
	Topic            string
	EventType        string
	AggregateType    string
	AggregateID      string
	AggregateVersion int64
	Payload          []byte
	Attempts         int
	CreatedAt        time.Time
}

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store {
	return &Store{db: db}
}

// Insert must be called with the same transaction that changes the business aggregate.
func (s *Store) Insert(ctx context.Context, tx *sql.Tx, event Event) error {
	if tx == nil {
		return errors.New("outbox transaction is required")
	}
	if event.EventID == "" || event.Topic == "" || event.EventType == "" ||
		event.AggregateType == "" || event.AggregateID == "" || len(event.Payload) == 0 {
		return errors.New("outbox event is missing required fields")
	}
	query := "INSERT INTO t_event_outbox " +
		"(event_id, topic, event_type, aggregate_type, aggregate_id, aggregate_version, payload, status, attempts, next_retry_at) " +
		"VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, CURRENT_TIMESTAMP(3))"
	_, err := tx.ExecContext(ctx, query, event.EventID, event.Topic, event.EventType,
		event.AggregateType, event.AggregateID, event.AggregateVersion, event.Payload, StatusPending)
	if err != nil {
		return fmt.Errorf("insert outbox event: %w", err)
	}
	return nil
}

func (s *Store) Claim(ctx context.Context, worker string, limit int, lease time.Duration) ([]Event, error) {
	if s.db == nil {
		return nil, errors.New("outbox database is required")
	}
	if worker == "" || limit < 1 {
		return nil, errors.New("worker and positive claim limit are required")
	}
	if lease <= 0 {
		lease = 30 * time.Second
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	query := "SELECT id, event_id, topic, event_type, aggregate_type, aggregate_id, " +
		"aggregate_version, payload, attempts, created_at FROM t_event_outbox " +
		"WHERE ((status IN (?, ?) AND next_retry_at <= CURRENT_TIMESTAMP(3)) " +
		"OR (status = ? AND (lease_until IS NULL OR lease_until < CURRENT_TIMESTAMP(3)))) " +
		"AND (lease_until IS NULL OR lease_until < CURRENT_TIMESTAMP(3)) " +
		"ORDER BY id LIMIT ? FOR UPDATE SKIP LOCKED"
	rows, err := tx.QueryContext(ctx, query, StatusPending, StatusRetry, StatusProcessing, limit)
	if err != nil {
		return nil, fmt.Errorf("select outbox events: %w", err)
	}
	var events []Event
	for rows.Next() {
		var event Event
		if err := rows.Scan(&event.ID, &event.EventID, &event.Topic, &event.EventType,
			&event.AggregateType, &event.AggregateID, &event.AggregateVersion,
			&event.Payload, &event.Attempts, &event.CreatedAt); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("scan outbox event: %w", err)
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}

	update := "UPDATE t_event_outbox SET status = ?, lease_owner = ?, " +
		"lease_until = DATE_ADD(CURRENT_TIMESTAMP(3), INTERVAL ? MICROSECOND) WHERE id = ?"
	for _, event := range events {
		if _, err := tx.ExecContext(ctx, update, StatusProcessing, worker, lease.Microseconds(), event.ID); err != nil {
			return nil, fmt.Errorf("lease outbox event %s: %w", event.EventID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit outbox claim: %w", err)
	}
	return events, nil
}

func (s *Store) MarkPublished(ctx context.Context, id int64, worker string) error {
	query := "UPDATE t_event_outbox SET status = ?, published_at = CURRENT_TIMESTAMP(3), " +
		"lease_owner = NULL, lease_until = NULL, last_error = NULL WHERE id = ? AND status = ? AND lease_owner = ?"
	return s.finish(ctx, query, StatusPublished, id, StatusProcessing, worker)
}

func (s *Store) MarkRetry(ctx context.Context, id int64, worker string, delay time.Duration, cause error) error {
	if delay < 0 {
		delay = 0
	}
	message := ""
	if cause != nil {
		message = cause.Error()
	}
	query := "UPDATE t_event_outbox SET status = ?, attempts = attempts + 1, " +
		"next_retry_at = DATE_ADD(CURRENT_TIMESTAMP(3), INTERVAL ? MICROSECOND), " +
		"lease_owner = NULL, lease_until = NULL, last_error = ? " +
		"WHERE id = ? AND status = ? AND lease_owner = ?"
	return s.finish(ctx, query, StatusRetry, delay.Microseconds(), truncate(message, 1024),
		id, StatusProcessing, worker)
}

func (s *Store) MarkDead(ctx context.Context, id int64, worker string, cause error) error {
	message := ""
	if cause != nil {
		message = cause.Error()
	}
	query := "UPDATE t_event_outbox SET status = ?, attempts = attempts + 1, " +
		"lease_owner = NULL, lease_until = NULL, last_error = ? " +
		"WHERE id = ? AND status = ? AND lease_owner = ?"
	return s.finish(ctx, query, StatusDead, truncate(message, 1024), id, StatusProcessing, worker)
}

func (s *Store) finish(ctx context.Context, query string, args ...interface{}) error {
	if s.db == nil {
		return errors.New("outbox database is required")
	}
	result, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return ErrLeaseLost
	}
	return nil
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return strings.TrimSpace(value[:max])
}
