package inbox

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/ityuan/go-jeepay/pkg/mq"
)

type ApplyFunc func(context.Context, *sql.Tx, mq.Message) error

// Process commits Inbox deduplication and consumer side effects atomically.
// The caller should ACK the broker message only after Process returns nil.
func Process(ctx context.Context, db *sql.DB, consumer string, message mq.Message, apply ApplyFunc) (bool, error) {
	if db == nil || consumer == "" || apply == nil {
		return false, errors.New("database, consumer and apply function are required")
	}
	if err := message.Validate(); err != nil {
		return false, err
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	hash := sha256.Sum256(message.Payload)
	query := "INSERT IGNORE INTO t_event_inbox " +
		"(consumer_name, event_id, event_type, payload_sha256, processed_at) " +
		"VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP(3))"
	result, err := tx.ExecContext(ctx, query, consumer, message.ID, message.EventType, hex.EncodeToString(hash[:]))
	if err != nil {
		return false, fmt.Errorf("insert inbox deduplication row: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if affected == 0 {
		return false, nil
	}
	if err := apply(ctx, tx, message); err != nil {
		return false, fmt.Errorf("apply consumer event: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit inbox transaction: %w", err)
	}
	return true, nil
}
