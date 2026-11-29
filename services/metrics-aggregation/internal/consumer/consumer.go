// Package consumer processes metric messages consumed from RabbitMQ.
package consumer

import (
	"encoding/json"
	"fmt"
	"log"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"observability/metrics-aggregation/internal/aggregator"
	"observability/metrics-aggregation/internal/store"
	sharedmq "observability/shared/rabbitmq"
)

// mqMessage wraps any telemetry payload received from RabbitMQ.
type mqMessage struct {
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
	Timestamp time.Time       `json:"timestamp"`
}

// metricPayload is the incoming metric from the ingestion service.
type metricPayload struct {
	ServiceName string            `json:"service_name"`
	MetricName  string            `json:"metric_name"`
	Value       float64           `json:"value"`
	Unit        string            `json:"unit,omitempty"`
	Timestamp   time.Time         `json:"timestamp"`
	Labels      map[string]string `json:"labels,omitempty"`
}

// Consumer processes metrics from RabbitMQ and triggers aggregations.
type Consumer struct {
	ch             *amqp.Channel
	store          *store.Store
	prefetchCount  int
	windowDuration time.Duration
}

// New creates a Consumer.
func New(ch *amqp.Channel, s *store.Store, prefetch int, window time.Duration) (*Consumer, error) {
	if err := sharedmq.SetupQueues(ch); err != nil {
		return nil, fmt.Errorf("setup queues: %w", err)
	}
	return &Consumer{ch: ch, store: s, prefetchCount: prefetch, windowDuration: window}, nil
}

// Start begins consuming from metrics_queue. Blocks until done is closed.
func (c *Consumer) Start(done <-chan struct{}) error {
	deliveries, err := sharedmq.ConsumeMessages(c.ch, sharedmq.QueueMetrics, "metrics-processor", c.prefetchCount)
	if err != nil {
		return fmt.Errorf("consume metrics_queue: %w", err)
	}

	log.Println("[metrics-consumer] consuming from metrics_queue")
	for {
		select {
		case <-done:
			return nil
		case d, ok := <-deliveries:
			if !ok {
				log.Println("[metrics-consumer] delivery channel closed")
				return nil
			}
			if err := c.handle(d); err != nil {
				log.Printf("[metrics-consumer] nack message: %v", err)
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
	if msg.Type != "metric" {
		return nil // ignore non-metric messages on this queue
	}

	var p metricPayload
	if err := json.Unmarshal(msg.Payload, &p); err != nil {
		return fmt.Errorf("unmarshal metric payload: %w", err)
	}
	if p.Timestamp.IsZero() {
		p.Timestamp = time.Now().UTC()
	}

	svcID, err := c.store.UpsertService(p.ServiceName)
	if err != nil {
		return fmt.Errorf("upsert service: %w", err)
	}

	raw := &store.RawMetric{
		ServiceName: p.ServiceName,
		MetricName:  p.MetricName,
		Value:       p.Value,
		Unit:        p.Unit,
		Labels:      p.Labels,
		Timestamp:   p.Timestamp,
	}
	if _, err := c.store.InsertMetric(svcID, raw); err != nil {
		return fmt.Errorf("insert metric: %w", err)
	}

	// Trigger aggregation for the time window containing this data point
	windowStart := p.Timestamp.Truncate(c.windowDuration)
	windowEnd := windowStart.Add(c.windowDuration)

	return c.aggregate(p.ServiceName, p.MetricName, windowStart, windowEnd)
}

func (c *Consumer) aggregate(serviceName, metricName string, windowStart, windowEnd time.Time) error {
	values, err := c.store.GetRawValuesInWindow(serviceName, metricName, windowStart, windowEnd)
	if err != nil {
		return fmt.Errorf("get raw values: %w", err)
	}
	if len(values) == 0 {
		return nil
	}

	stats := aggregator.Compute(values)
	agg := &store.AggregatedMetric{
		ServiceName: serviceName,
		MetricName:  metricName,
		WindowStart: windowStart,
		WindowEnd:   windowEnd,
		Count:       stats.Count,
		Sum:         stats.Sum,
		Min:         stats.Min,
		Max:         stats.Max,
		Avg:         stats.Avg,
		P95:         stats.P95,
		P99:         stats.P99,
	}
	if err := c.store.UpsertAggregation(agg); err != nil {
		return fmt.Errorf("upsert aggregation: %w", err)
	}
	log.Printf("[metrics-consumer] aggregated %s/%s window=%s n=%d avg=%.2f",
		serviceName, metricName, windowStart.Format(time.RFC3339), stats.Count, stats.Avg)
	return nil
}
