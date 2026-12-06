package redisstream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/ityuan/go-jeepay/pkg/mq"
)

type Driver struct {
	client       *redis.Client
	streamPrefix string
	groupPrefix  string
	consumerName string
	block        time.Duration
	claimIdle    time.Duration
}

func New(cfg mq.RedisConfig) (*Driver, error) {
	if cfg.Addr == "" {
		return nil, errors.New("Redis address is required")
	}
	if cfg.StreamPrefix == "" {
		cfg.StreamPrefix = "jeepay:stream"
	}
	if cfg.ConsumerGroup == "" {
		cfg.ConsumerGroup = "jeepay"
	}
	if cfg.ConsumerName == "" {
		host, err := os.Hostname()
		if err != nil || host == "" {
			host = "worker"
		}
		cfg.ConsumerName = host
	}
	if cfg.Block <= 0 {
		cfg.Block = 5 * time.Second
	}
	if cfg.ClaimIdle <= 0 {
		cfg.ClaimIdle = 30 * time.Second
	}
	client := redis.NewClient(&redis.Options{
		Addr:     cfg.Addr,
		Password: cfg.Password,
		DB:       cfg.DB,
	})
	return &Driver{
		client:       client,
		streamPrefix: strings.TrimRight(cfg.StreamPrefix, ":"),
		groupPrefix:  cfg.ConsumerGroup,
		consumerName: cfg.ConsumerName,
		block:        cfg.Block,
		claimIdle:    cfg.ClaimIdle,
	}, nil
}

func (d *Driver) Publish(ctx context.Context, topic string, message mq.Message) error {
	if err := message.Validate(); err != nil {
		return err
	}
	if topic == "" {
		return errors.New("Redis Streams topic is required")
	}
	createdAt := message.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	headers, err := json.Marshal(message.Headers)
	if err != nil {
		return fmt.Errorf("encode message headers: %w", err)
	}
	_, err = d.client.XAdd(ctx, &redis.XAddArgs{
		Stream: d.streamKey(topic),
		Values: map[string]interface{}{
			"event_id":   message.ID,
			"event_type": message.EventType,
			"payload":    message.Payload,
			"headers":    string(headers),
			"created_at": createdAt.Format(time.RFC3339Nano),
		},
	}).Result()
	if err != nil {
		return fmt.Errorf("append Redis Stream message: %w", err)
	}
	return nil
}

func (d *Driver) Subscribe(ctx context.Context, topic, subscription string, handler mq.Handler) error {
	if topic == "" || subscription == "" || handler == nil {
		return errors.New("topic, subscription and handler are required")
	}
	stream := d.streamKey(topic)
	group := d.groupPrefix + "." + safeName(subscription)
	if err := d.client.XGroupCreateMkStream(ctx, stream, group, "0").Err(); err != nil && !strings.Contains(err.Error(), "BUSYGROUP") {
		return fmt.Errorf("create Redis Stream consumer group: %w", err)
	}

	process := func(messages []redis.XMessage) error {
		for _, raw := range messages {
			message, err := decodeMessage(raw)
			if err != nil {
				if err := d.deadLetter(ctx, stream, raw, err); err != nil {
					return err
				}
				if err := d.client.XAck(ctx, stream, group, raw.ID).Err(); err != nil {
					return err
				}
				continue
			}
			if err := handler(ctx, message); err != nil {
				// Keep failed messages pending; XAUTOCLAIM makes them recoverable.
				continue
			}
			if err := d.client.XAck(ctx, stream, group, raw.ID).Err(); err != nil {
				return fmt.Errorf("ack Redis Stream message: %w", err)
			}
		}
		return nil
	}

	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		pending, _, err := d.client.XAutoClaim(ctx, &redis.XAutoClaimArgs{
			Stream:   stream,
			Group:    group,
			Consumer: d.consumerName,
			MinIdle:  d.claimIdle,
			Start:    "0-0",
			Count:    10,
		}).Result()
		if err != nil && err != redis.Nil {
			return fmt.Errorf("claim pending Redis Stream messages: %w", err)
		}
		if len(pending) > 0 {
			if err := process(pending); err != nil {
				return err
			}
		}

		streams, err := d.client.XReadGroup(ctx, &redis.XReadGroupArgs{
			Group:    group,
			Consumer: d.consumerName,
			Streams:  []string{stream, ">"},
			Count:    10,
			Block:    d.block,
		}).Result()
		if err == redis.Nil {
			continue
		}
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("read Redis Stream: %w", err)
		}
		for _, result := range streams {
			if err := process(result.Messages); err != nil {
				return err
			}
		}
	}
}

func (d *Driver) Close() error {
	return d.client.Close()
}

func (d *Driver) streamKey(topic string) string {
	return d.streamPrefix + ":" + topic
}

func decodeMessage(raw redis.XMessage) (mq.Message, error) {
	headers := make(map[string]string)
	if value := stringValue(raw.Values["headers"]); value != "" {
		if err := json.Unmarshal([]byte(value), &headers); err != nil {
			return mq.Message{}, fmt.Errorf("decode headers: %w", err)
		}
	}
	createdAt := time.Time{}
	if value := stringValue(raw.Values["created_at"]); value != "" {
		parsed, err := time.Parse(time.RFC3339Nano, value)
		if err != nil {
			return mq.Message{}, fmt.Errorf("decode created_at: %w", err)
		}
		createdAt = parsed
	}
	message := mq.Message{
		ID:        stringValue(raw.Values["event_id"]),
		EventType: stringValue(raw.Values["event_type"]),
		Payload:   []byte(stringValue(raw.Values["payload"])),
		Headers:   headers,
		CreatedAt: createdAt,
	}
	if err := message.Validate(); err != nil {
		return mq.Message{}, err
	}
	return message, nil
}

func (d *Driver) deadLetter(ctx context.Context, stream string, raw redis.XMessage, cause error) error {
	_, err := d.client.XAdd(ctx, &redis.XAddArgs{
		Stream: stream + ".dead",
		Values: map[string]interface{}{
			"source_id": raw.ID,
			"error":     cause.Error(),
			"payload":   stringValue(raw.Values["payload"]),
		},
	}).Result()
	return err
}

func stringValue(value interface{}) string {
	switch typed := value.(type) {
	case string:
		return typed
	case []byte:
		return string(typed)
	case nil:
		return ""
	default:
		return fmt.Sprint(typed)
	}
}

func safeName(value string) string {
	replacer := strings.NewReplacer(".", "_", "/", "_", ":", "_", " ", "_")
	return replacer.Replace(value)
}
