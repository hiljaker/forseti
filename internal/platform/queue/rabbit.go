// Package queue menyediakan RabbitMQ publisher/consumer untuk job ingestion.
package queue

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

var ErrNotConfigured = errors.New("queue: not configured")

const (
	exchangeName         = "forsetti"
	deadLetterName       = "forsetti.dlx"
	importQueueName      = "forsetti.import"
	importDLQName        = "forsetti.import.dlq"
	importRouteKey       = RouteImportReceived
	webhookRouteKey      = RouteWebhookReceived
	providerSyncRouteKey = RouteProviderSyncRequested
	matchingRunRouteKey  = RouteMatchingRunRequested
)

const (
	RouteImportReceived        = "import.received"
	RouteWebhookReceived       = "webhook.received"
	RouteProviderSyncRequested = "provider.sync.requested"
	RouteMatchingRunRequested  = "matching.run.requested"
)

type Publisher interface {
	Publish(ctx context.Context, routingKey string, body []byte) error
}

type Rabbit struct {
	conn    *amqp.Connection
	channel *amqp.Channel
}

func NewRabbit(url string) (*Rabbit, error) {
	url = strings.TrimSpace(url)
	if url == "" {
		return &Rabbit{}, nil
	}
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("connect rabbitmq: %w", err)
	}
	channel, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("open rabbitmq channel: %w", err)
	}
	rabbit := &Rabbit{conn: conn, channel: channel}
	if err := rabbit.declare(); err != nil {
		_ = rabbit.Close()
		return nil, err
	}
	return rabbit, nil
}

func (r *Rabbit) declare() error {
	if err := r.channel.ExchangeDeclare(exchangeName, "direct", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare exchange: %w", err)
	}
	if err := r.channel.ExchangeDeclare(deadLetterName, "direct", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare dead letter exchange: %w", err)
	}
	if _, err := r.channel.QueueDeclare(importDLQName, true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare import dlq: %w", err)
	}
	for _, routeKey := range []string{importRouteKey, webhookRouteKey, providerSyncRouteKey, matchingRunRouteKey} {
		if err := r.channel.QueueBind(importDLQName, routeKey, deadLetterName, false, nil); err != nil {
			return fmt.Errorf("bind import dlq %s: %w", routeKey, err)
		}
	}
	args := amqp.Table{
		"x-dead-letter-exchange":    deadLetterName,
		"x-dead-letter-routing-key": importRouteKey,
	}
	if _, err := r.channel.QueueDeclare(importQueueName, true, false, false, false, args); err != nil {
		return fmt.Errorf("declare import queue: %w", err)
	}
	for _, routeKey := range []string{importRouteKey, webhookRouteKey, providerSyncRouteKey, matchingRunRouteKey} {
		if err := r.channel.QueueBind(importQueueName, routeKey, exchangeName, false, nil); err != nil {
			return fmt.Errorf("bind worker queue %s: %w", routeKey, err)
		}
	}
	return nil
}

func (r *Rabbit) Publish(ctx context.Context, routingKey string, body []byte) error {
	if r == nil || r.channel == nil {
		return ErrNotConfigured
	}
	return r.channel.PublishWithContext(ctx, exchangeName, routingKey, false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Timestamp:    time.Now().UTC(),
		Body:         body,
	})
}

func (r *Rabbit) Consume(ctx context.Context, handler func(string, []byte) error) error {
	if r == nil || r.channel == nil {
		return ErrNotConfigured
	}
	deliveries, err := r.channel.Consume(importQueueName, "", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume import queue: %w", err)
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case delivery, ok := <-deliveries:
			if !ok {
				return nil
			}
			if err := handler(delivery.RoutingKey, delivery.Body); err != nil {
				_ = delivery.Nack(false, true)
				continue
			}
			_ = delivery.Ack(false)
		}
	}
}

func (r *Rabbit) Close() error {
	if r == nil {
		return nil
	}
	if r.channel != nil {
		_ = r.channel.Close()
	}
	if r.conn != nil {
		return r.conn.Close()
	}
	return nil
}
