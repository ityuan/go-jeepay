package mq

import (
	"context"
	"errors"
	"time"
)

var ErrInvalidMessage = errors.New("invalid message")

type Message struct {
	ID        string
	EventType string
	Payload   []byte
	Headers   map[string]string
	CreatedAt time.Time
}

func (m Message) Validate() error {
	if m.ID == "" || m.EventType == "" || len(m.Payload) == 0 {
		return ErrInvalidMessage
	}
	return nil
}

type Handler func(context.Context, Message) error

type Broker interface {
	Publish(ctx context.Context, topic string, message Message) error
	// subscription is a stable logical consumer-group name, not a process ID.
	Subscribe(ctx context.Context, topic, subscription string, handler Handler) error
	Close() error
}
