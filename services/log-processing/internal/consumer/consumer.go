// Package consumer processes log messages consumed from RabbitMQ.
package consumer

import (
	"encoding/json"
	"fmt"
	"log"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"observability/log-processing/internal/normalizer"
	"observability/log-processing/internal/store"
	sharedmq "observability/shared/rabbitmq"
)

// mqMessage wraps any telemetry payload received from RabbitMQ.
type mqMessage struct {
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
	Timestamp time.Time       `json:"timestamp"`
}

// Consumer processes messages from logs_queue and traces_queue.
type Consumer struct {
	ch            *amqp.Channel
	store         *store.Store
	prefetchCount int
}

// New creates a Consumer after declaring queues.
func New(ch *amqp.Channel, s *store.Store, prefetch int) (*Consumer, error) {
	if err := sharedmq.SetupQueues(ch); err != nil {
		return nil, fmt.Errorf("setup queues: %w", err)
	}
	return &Consumer{ch: ch, store: s, prefetchCount: prefetch}, nil
}

// Start begins consuming from logs_queue and traces_queue in separate goroutines.
// It blocks until the done channel is closed.
func (c *Consumer) Start(done <-chan struct{}) error {
	logsDeliveries, err := sharedmq.ConsumeMessages(c.ch, sharedmq.QueueLogs, "log-processor", c.prefetchCount)
	if err != nil {
		return fmt.Errorf("consume logs_queue: %w", err)
	}
	tracesDeliveries, err := sharedmq.ConsumeMessages(c.ch, sharedmq.QueueTraces, "trace-log-processor", c.prefetchCount)
	if err != nil {
		return fmt.Errorf("consume traces_queue: %w", err)
	}

	go c.processDeliveries(logsDeliveries, done)
	go c.processDeliveries(tracesDeliveries, done)

	<-done
	return nil
}

func (c *Consumer) processDeliveries(deliveries <-chan amqp.Delivery, done <-chan struct{}) {
	for {
		select {
		case <-done:
			return
		case d, ok := <-deliveries:
			if !ok {
				log.Println("[log-consumer] delivery channel closed")
				return
			}
			if err := c.handle(d); err != nil {
				log.Printf("[log-consumer] nack message: %v", err)
				// Nack without requeue — sends to DLQ after x-death
				d.Nack(false, false)
			} else {
				d.Ack(false)
			}
		}
	}
}

func (c *Consumer) handle(d amqp.Delivery) error {
	var msg mqMessage
	if err := json.Unmarshal(d.Body, &msg); err != nil {
		return fmt.Errorf("unmarshal message: %w", err)
	}

	switch msg.Type {
	case "log":
		return c.handleLog(msg.Payload)
	case "trace":
		// Log processing extracts trace metadata as access logs
		return c.handleTrace(msg.Payload)
	default:
		log.Printf("[log-consumer] unknown message type %q — skipping", msg.Type)
		return nil
	}
}

func (c *Consumer) handleLog(raw json.RawMessage) error {
	var payload normalizer.RawLog
	if err := json.Unmarshal(raw, &payload); err != nil {
		return fmt.Errorf("unmarshal log payload: %w", err)
	}

	nl := normalizer.Normalize(&payload)

	svcID, err := c.store.UpsertService(nl.ServiceName)
	if err != nil {
		return fmt.Errorf("upsert service: %w", err)
	}

	id, err := c.store.InsertLog(svcID, nl)
	if err != nil {
		return fmt.Errorf("insert log: %w", err)
	}

	log.Printf("[log-consumer] stored log id=%d service=%s level=%s", id, nl.ServiceName, nl.Level)
	return nil
}

// tracePayload is a minimal view of the trace used to create a log entry.
type tracePayload struct {
	TraceID       string    `json:"trace_id"`
	ServiceName   string    `json:"service_name"`
	OperationName string    `json:"operation_name"`
	Status        string    `json:"status"`
	StartTime     time.Time `json:"start_time"`
	EndTime       time.Time `json:"end_time"`
}

func (c *Consumer) handleTrace(raw json.RawMessage) error {
	var tp tracePayload
	if err := json.Unmarshal(raw, &tp); err != nil {
		return fmt.Errorf("unmarshal trace payload: %w", err)
	}

	level := "info"
	if tp.Status == "error" {
		level = "error"
	}

	durationMs := tp.EndTime.Sub(tp.StartTime).Milliseconds()
	nl := &normalizer.NormalizedLog{
		ServiceName: tp.ServiceName,
		Level:       level,
		Category:    "access",
		Message:     fmt.Sprintf("trace %s op=%s status=%s duration=%dms", tp.TraceID, tp.OperationName, tp.Status, durationMs),
		TraceID:     tp.TraceID,
		Timestamp:   tp.StartTime,
	}

	svcID, err := c.store.UpsertService(nl.ServiceName)
	if err != nil {
		return fmt.Errorf("upsert service for trace: %w", err)
	}

	_, err = c.store.InsertLog(svcID, nl)
	return err
}
