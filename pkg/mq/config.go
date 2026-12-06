package mq

import "time"

type Config struct {
	Driver   string
	RabbitMQ RabbitMQConfig
	Redis    RedisConfig
}

type RabbitMQConfig struct {
	URL         string
	Exchange    string
	QueuePrefix string
	Prefetch    int
}

type RedisConfig struct {
	Addr          string
	Password      string
	DB            int
	StreamPrefix  string
	ConsumerGroup string
	ConsumerName  string
	Block         time.Duration
	ClaimIdle     time.Duration
}
