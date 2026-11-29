package publisher

import (
	"context"
)

// NoopPublisher satisfies the same interface as Publisher but discards all
// events. Used in unit/integration tests to avoid needing RabbitMQ.
type NoopPublisher struct{}

// NewNoop returns a NoopPublisher and nil error (matches Publisher constructor signature).
func NewNoop() (*NoopPublisher, error) {
	return &NoopPublisher{}, nil
}

// PublishLog is a no-op.
func (p *NoopPublisher) PublishLog(_ context.Context, _ interface{}) error { return nil }

// PublishMetric is a no-op.
func (p *NoopPublisher) PublishMetric(_ context.Context, _ interface{}) error { return nil }

// PublishTrace is a no-op.
func (p *NoopPublisher) PublishTrace(_ context.Context, _ interface{}) error { return nil }

// Close is a no-op.
func (p *NoopPublisher) Close() {}
