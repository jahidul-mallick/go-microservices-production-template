package kafka

import (
	"context"
	"errors"
	"fmt"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/jahidul-mallick/go-microservices-production-template/pkg/log"
)

// Message is a transport-agnostic view of a consumed record.
type Message struct {
	Topic   string
	Key     []byte
	Value   []byte
	Headers map[string]string
}

// Handler processes a single message. Returning an error means "not processed":
// the offset is NOT committed, so the message is redelivered (at-least-once).
// Handlers MUST therefore be idempotent. Poison messages should be routed to a
// dead-letter topic by the handler itself (see docs/system-design).
type Handler func(ctx context.Context, msg Message) error

// Consumer is a consumer-group member with manual offset commits.
type Consumer struct {
	client *kgo.Client
	group  string
}

// NewConsumer builds a group consumer. Auto-commit is disabled so we only
// advance offsets after the handler succeeds (at-least-once semantics).
func NewConsumer(brokers []string, group string, topics ...string) (*Consumer, error) {
	cl, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...),
		kgo.ConsumerGroup(group),
		kgo.ConsumeTopics(topics...),
		kgo.DisableAutoCommit(),
		kgo.FetchMaxWait(1_000_000_000), // 1s
	)
	if err != nil {
		return nil, fmt.Errorf("create kafka consumer: %w", err)
	}
	return &Consumer{client: cl, group: group}, nil
}

// Run polls and dispatches records until ctx is cancelled. It commits offsets
// after each successfully processed batch.
func (c *Consumer) Run(ctx context.Context, handler Handler) error {
	logger := log.FromContext(ctx)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		fetches := c.client.PollFetches(ctx)
		if errs := fetches.Errors(); len(errs) > 0 {
			for _, e := range errs {
				if errors.Is(e.Err, context.Canceled) {
					return context.Canceled
				}
				logger.Error("kafka fetch error", "topic", e.Topic, "partition", e.Partition, "error", e.Err)
			}
			continue
		}

		var failed bool
		fetches.EachRecord(func(r *kgo.Record) {
			if failed {
				return // stop committing past the first failure in this batch
			}
			msg := Message{Topic: r.Topic, Key: r.Key, Value: r.Value, Headers: headersToMap(r.Headers)}
			if err := handler(ctx, msg); err != nil {
				logger.Error("message handler failed; will retry", "topic", r.Topic, "offset", r.Offset, "error", err)
				failed = true
			}
		})

		if !failed {
			if err := c.client.CommitUncommittedOffsets(ctx); err != nil {
				logger.Error("commit offsets failed", "error", err)
			}
		}
	}
}

// Close leaves the group and closes the client.
func (c *Consumer) Close() { c.client.Close() }

func headersToMap(hs []kgo.RecordHeader) map[string]string {
	if len(hs) == 0 {
		return nil
	}
	m := make(map[string]string, len(hs))
	for _, h := range hs {
		m[h.Key] = string(h.Value)
	}
	return m
}
