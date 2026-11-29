// Package rabbitmq provides reusable RabbitMQ connection and channel management.
package rabbitmq

import (
	"fmt"
	"log"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	QueueLogs    = "logs_queue"
	QueueMetrics = "metrics_queue"
	QueueTraces  = "traces_queue"

	DLQLogs    = "dlq.logs"
	DLQMetrics = "dlq.metrics"
	DLQTraces  = "dlq.traces"

	ExchangeDLQ = "dlq.exchange"

	maxRetries    = 5
	retryInterval = 3 * time.Second
)

// Client wraps an AMQP connection and provides channel management.
type Client struct {
	conn    *amqp.Connection
	dsn     string
}

// NewClient creates a new RabbitMQ client and establishes a connection with retries.
func NewClient(dsn string) (*Client, error) {
	c := &Client{dsn: dsn}
	if err := c.connect(); err != nil {
		return nil, err
	}
	return c, nil
}

// connect attempts to establish a connection with exponential backoff.
func (c *Client) connect() error {
	var err error
	for i := 1; i <= maxRetries; i++ {
		c.conn, err = amqp.Dial(c.dsn)
		if err == nil {
			log.Printf("[rabbitmq] connected on attempt %d", i)
			return nil
		}
		log.Printf("[rabbitmq] connection attempt %d/%d failed: %v", i, maxRetries, err)
		if i < maxRetries {
			time.Sleep(retryInterval * time.Duration(i))
		}
	}
	return fmt.Errorf("failed to connect to RabbitMQ after %d attempts: %w", maxRetries, err)
}

// Channel returns a new AMQP channel from the current connection.
func (c *Client) Channel() (*amqp.Channel, error) {
	if c.conn == nil || c.conn.IsClosed() {
		if err := c.connect(); err != nil {
			return nil, err
		}
	}
	return c.conn.Channel()
}

// Close closes the underlying connection.
func (c *Client) Close() {
	if c.conn != nil && !c.conn.IsClosed() {
		c.conn.Close()
	}
}

// SetupQueues declares all durable queues with dead-letter exchange routing.
// This is idempotent — safe to call on every service startup.
func SetupQueues(ch *amqp.Channel) error {
	// Declare the DLQ exchange
	if err := ch.ExchangeDeclare(
		ExchangeDLQ, "direct", true, false, false, false, nil,
	); err != nil {
		return fmt.Errorf("declare dlq exchange: %w", err)
	}

	queues := []struct {
		name string
		dlq  string
	}{
		{QueueLogs, DLQLogs},
		{QueueMetrics, DLQMetrics},
		{QueueTraces, DLQTraces},
	}

	for _, q := range queues {
		// Declare the DLQ itself
		if _, err := ch.QueueDeclare(q.dlq, true, false, false, false, nil); err != nil {
			return fmt.Errorf("declare dlq %s: %w", q.dlq, err)
		}
		if err := ch.QueueBind(q.dlq, q.dlq, ExchangeDLQ, false, nil); err != nil {
			return fmt.Errorf("bind dlq %s: %w", q.dlq, err)
		}

		// Declare the main queue with DLQ routing arguments
		args := amqp.Table{
			"x-dead-letter-exchange":    ExchangeDLQ,
			"x-dead-letter-routing-key": q.dlq,
			"x-message-ttl":             int32(86400000), // 24-hour message TTL
		}
		if _, err := ch.QueueDeclare(q.name, true, false, false, false, args); err != nil {
			return fmt.Errorf("declare queue %s: %w", q.name, err)
		}
	}
	return nil
}

// PublishMessage publishes a JSON payload to the given queue with persistence.
func PublishMessage(ch *amqp.Channel, queue string, body []byte) error {
	return ch.Publish(
		"",    // default exchange (direct to queue)
		queue, // routing key == queue name
		false, // mandatory
		false, // immediate
		amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent, // survive broker restart
			Timestamp:    time.Now(),
			Body:         body,
		},
	)
}

// ConsumeMessages returns a channel of deliveries from the given queue.
// prefetch controls how many unacknowledged messages a consumer holds at once.
func ConsumeMessages(ch *amqp.Channel, queue, consumerTag string, prefetch int) (<-chan amqp.Delivery, error) {
	if err := ch.Qos(prefetch, 0, false); err != nil {
		return nil, fmt.Errorf("set qos: %w", err)
	}
	return ch.Consume(queue, consumerTag, false, false, false, false, nil)
}
