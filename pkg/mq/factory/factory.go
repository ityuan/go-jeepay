package factory

import (
	"fmt"
	"strings"

	"github.com/ityuan/go-jeepay/pkg/mq"
	"github.com/ityuan/go-jeepay/pkg/mq/rabbitmq"
	"github.com/ityuan/go-jeepay/pkg/mq/redisstream"
)

func New(cfg mq.Config) (mq.Broker, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.Driver)) {
	case "", "rabbitmq":
		return rabbitmq.New(cfg.RabbitMQ)
	case "redis_streams", "redis-streams":
		return redisstream.New(cfg.Redis)
	default:
		return nil, fmt.Errorf("unsupported MQ driver %q", cfg.Driver)
	}
}
