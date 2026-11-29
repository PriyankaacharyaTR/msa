package publisher

import "context"

// Sender is the interface the handler depends on.
// Both *Publisher and *NoopPublisher satisfy it.
type Sender interface {
	PublishLog(ctx context.Context, payload interface{}) error
	PublishMetric(ctx context.Context, payload interface{}) error
	PublishTrace(ctx context.Context, payload interface{}) error
	Close()
}
