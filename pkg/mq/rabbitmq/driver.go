package rabbitmq

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/ityuan/go-jeepay/pkg/mq"
)

type Driver struct {
	conn         *amqp.Connection
	exchange     string
	deadExchange string
	queuePrefix  string
	prefetch     int
}

func New(cfg mq.RabbitMQConfig) (*Driver, error) {
	if cfg.URL == "" {
		return nil, errors.New("RabbitMQ URL is required")
	}
	if cfg.Exchange == "" {
		cfg.Exchange = "jeepay.events"
	}
	if cfg.QueuePrefix == "" {
		cfg.QueuePrefix = "jeepay"
	}
	if cfg.Prefetch < 1 {
		cfg.Prefetch = 50
	}

	conn, err := amqp.Dial(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("connect RabbitMQ: %w", err)
	}
	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("open RabbitMQ channel: %w", err)
	}
	deadExchange := cfg.Exchange + ".dead"
	if err := ch.ExchangeDeclare(cfg.Exchange, "topic", true, false, false, false, nil); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return nil, fmt.Errorf("declare RabbitMQ exchange: %w", err)
	}
	if err := ch.ExchangeDeclare(deadExchange, "topic", true, false, false, false, nil); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return nil, fmt.Errorf("declare RabbitMQ dead-letter exchange: %w", err)
	}
	_ = ch.Close()

	return &Driver{
		conn:         conn,
		exchange:     cfg.Exchange,
		deadExchange: deadExchange,
		queuePrefix:  cfg.QueuePrefix,
		prefetch:     cfg.Prefetch,
	}, nil
}

func (d *Driver) Publish(ctx context.Context, topic string, message mq.Message) error {
	if err := message.Validate(); err != nil {
		return err
	}
	if topic == "" {
		return errors.New("RabbitMQ topic is required")
	}
	ch, err := d.conn.Channel()
	if err != nil {
		return fmt.Errorf("open publisher channel: %w", err)
	}
	defer ch.Close()
	if err := ch.Confirm(false); err != nil {
		return fmt.Errorf("enable publisher confirms: %w", err)
	}

	confirms := ch.NotifyPublish(make(chan amqp.Confirmation, 1))
	returns := ch.NotifyReturn(make(chan amqp.Return, 1))
	createdAt := message.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	headers := amqp.Table{}
	for key, value := range message.Headers {
		headers[key] = value
	}
	err = ch.PublishWithContext(ctx, d.exchange, topic, true, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		MessageId:    message.ID,
		Type:         message.EventType,
		Timestamp:    createdAt,
		Headers:      headers,
		Body:         message.Payload,
	})
	if err != nil {
		return fmt.Errorf("publish RabbitMQ message: %w", err)
	}
	select {
	case returned := <-returns:
		return fmt.Errorf("RabbitMQ message was unroutable: %s", returned.ReplyText)
	case confirmation := <-confirms:
		if !confirmation.Ack {
			return errors.New("RabbitMQ broker negatively acknowledged message")
		}
		select {
		case returned := <-returns:
			return fmt.Errorf("RabbitMQ message was unroutable: %s", returned.ReplyText)
		default:
			return nil
		}
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (d *Driver) Subscribe(ctx context.Context, topic, subscription string, handler mq.Handler) error {
	if topic == "" || subscription == "" || handler == nil {
		return errors.New("topic, subscription and handler are required")
	}
	ch, err := d.conn.Channel()
	if err != nil {
		return fmt.Errorf("open consumer channel: %w", err)
	}
	defer ch.Close()

	queueName := strings.Join([]string{d.queuePrefix, safeName(topic), safeName(subscription)}, ".")
	args := amqp.Table{
		"x-dead-letter-exchange":    d.deadExchange,
		"x-dead-letter-routing-key": topic,
	}
	if _, err := ch.QueueDeclare(queueName, true, false, false, false, args); err != nil {
		return fmt.Errorf("declare RabbitMQ queue: %w", err)
	}
	deadQueue := queueName + ".dead"
	if _, err := ch.QueueDeclare(deadQueue, true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare RabbitMQ dead-letter queue: %w", err)
	}
	if err := ch.QueueBind(queueName, topic, d.exchange, false, nil); err != nil {
		return fmt.Errorf("bind RabbitMQ queue: %w", err)
	}
	if err := ch.QueueBind(deadQueue, topic, d.deadExchange, false, nil); err != nil {
		return fmt.Errorf("bind RabbitMQ dead-letter queue: %w", err)
	}
	if err := ch.Qos(d.prefetch, 0, false); err != nil {
		return fmt.Errorf("set RabbitMQ prefetch: %w", err)
	}
	deliveries, err := ch.Consume(queueName, "", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume RabbitMQ queue: %w", err)
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case delivery, ok := <-deliveries:
			if !ok {
				return errors.New("RabbitMQ delivery channel closed")
			}
			message := mq.Message{
				ID:        delivery.MessageId,
				EventType: delivery.Type,
				Payload:   delivery.Body,
				Headers:   decodeHeaders(delivery.Headers),
				CreatedAt: delivery.Timestamp,
			}
			if err := message.Validate(); err != nil {
				_ = delivery.Nack(false, false)
				continue
			}
			if err := handler(ctx, message); err != nil {
				// Failed messages are dead-lettered for controlled replay, not hot-loop requeued.
				_ = delivery.Nack(false, false)
				continue
			}
			if err := delivery.Ack(false); err != nil {
				return fmt.Errorf("ack RabbitMQ message: %w", err)
			}
		}
	}
}

func (d *Driver) Close() error {
	if d.conn == nil || d.conn.IsClosed() {
		return nil
	}
	return d.conn.Close()
}

func decodeHeaders(input amqp.Table) map[string]string {
	result := make(map[string]string, len(input))
	for key, value := range input {
		result[key] = fmt.Sprint(value)
	}
	return result
}

func safeName(value string) string {
	replacer := strings.NewReplacer(".", "_", "/", "_", ":", "_", " ", "_")
	return replacer.Replace(value)
}
