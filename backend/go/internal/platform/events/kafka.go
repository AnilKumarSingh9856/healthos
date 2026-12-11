package events

import (
	"context"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

// Local broker only. No product credentials or public listener.
func Producer() (*kgo.Client, error) {
	return kgo.NewClient(kgo.SeedBrokers("kafka:9092"), kgo.RequiredAcks(kgo.AllISRAcks()), kgo.RecordDeliveryTimeout(15*time.Second), kgo.ProducerLinger(0))
}

func Consumer() (*kgo.Client, error) {
	return kgo.NewClient(kgo.SeedBrokers("kafka:9092"), kgo.ConsumerGroup("healthos-dev-delivery-v1"), kgo.ConsumeTopics(Topic), kgo.DisableAutoCommit(), kgo.BlockRebalanceOnPoll(), kgo.FetchMaxBytes(1<<20), kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
}

func Publish(ctx context.Context, client *kgo.Client, eventID string, body []byte) error {
	return client.ProduceSync(ctx, &kgo.Record{Topic: Topic, Key: []byte(eventID), Value: body}).FirstErr()
}
