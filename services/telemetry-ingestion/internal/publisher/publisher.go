// Package publisher publishes validated telemetry to RabbitMQ queues.
package publisher

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	sharedmq "observability/shared/rabbitmq"
)

// Message wraps a telemetry payload for transport over RabbitMQ.
type Message struct {
	Type      string      `json:"type"` // "log", "metric", "trace"
	Payload   interface{} `json:"payload"`
	Timestamp time.Time   `json:"timestamp"`
}

// Publisher wraps an AMQP channel for publishing telemetry.
type Publisher struct {
	ch *amqp.Channel
}

// New creates a publisher after declaring queues.
func New(ch *amqp.Channel) (*Publisher, error) {
	if err := sharedmq.SetupQueues(ch); err != nil {
		return nil, fmt.Errorf("setup queues: %w", err)
	}
	return &Publisher{ch: ch}, nil
}

// PublishLog publishes a validated log payload to logs_queue.
func (p *Publisher) PublishLog(ctx context.Context, payload interface{}) error {
	return p.publish(ctx, "log", sharedmq.QueueLogs, payload)
}

// PublishMetric publishes a validated metric payload to metrics_queue.
func (p *Publisher) PublishMetric(ctx context.Context, payload interface{}) error {
	return p.publish(ctx, "metric", sharedmq.QueueMetrics, payload)
}

// PublishTrace publishes a validated trace payload to traces_queue.
func (p *Publisher) PublishTrace(ctx context.Context, payload interface{}) error {
	return p.publish(ctx, "trace", sharedmq.QueueTraces, payload)
}

func (p *Publisher) publish(ctx context.Context, msgType, queue string, payload interface{}) error {
	msg := Message{
		Type:      msgType,
		Payload:   payload,
		Timestamp: time.Now().UTC(),
	}
	body, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal message: %w", err)
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	if err := sharedmq.PublishMessage(p.ch, queue, body); err != nil {
		return fmt.Errorf("publish to %s: %w", queue, err)
	}
	log.Printf("[ingestion] published %s event to %s", msgType, queue)
	return nil
}

// Close closes the underlying channel.
func (p *Publisher) Close() {
	if p.ch != nil {
		p.ch.Close()
	}
}
