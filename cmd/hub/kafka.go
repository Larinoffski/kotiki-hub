package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

const kafkaConsumerGroup = "kotiki-hub"

var errInvalidKafkaPlacement = errors.New("invalid Kafka placement")

func (h *hub) publishKafkaPlacement(value []byte) error {
	var data struct {
		X     *int   `json:"x"`
		Y     *int   `json:"y"`
		Color string `json:"color"`
		Team  string `json:"team"`
	}
	if json.Unmarshal(value, &data) != nil || data.X == nil || data.Y == nil ||
		*data.X < 0 || *data.Y < 0 || data.Color == "" ||
		(data.Team != "red" && data.Team != "blue") {
		return errInvalidKafkaPlacement
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("encode public placement: %w", err)
	}
	return h.publish("field", payload)
}

func (h *hub) runKafkaConsumer(ctx context.Context, brokers string) {
	for ctx.Err() == nil {
		err := h.consumeKafka(ctx, strings.Split(brokers, ","))
		if ctx.Err() != nil || errors.Is(err, errClosed) {
			return
		}
		log.Printf("Kafka consumer will retry: %v", err)
		timer := time.NewTimer(time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func (h *hub) consumeKafka(ctx context.Context, brokers []string) error {
	defer h.waitingForKafka.Store(true)
	markWaiting := func(context.Context, *kgo.Client, map[string][]int32) {
		h.waitingForKafka.Store(true)
	}
	client, err := kgo.NewClient(
		kgo.WithContext(ctx),
		kgo.SeedBrokers(brokers...),
		kgo.AllowAutoTopicCreation(),
		kgo.ConsumeTopics("cat.placed"),
		kgo.ConsumerGroup(kafkaConsumerGroup),
		kgo.SessionTimeout(10*time.Second),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
		kgo.DisableAutoCommit(),
		kgo.BlockRebalanceOnPoll(),
		kgo.OnPartitionsAssigned(func(_ context.Context, _ *kgo.Client, partitions map[string][]int32) {
			h.waitingForKafka.Store(len(partitions["cat.placed"]) == 0)
		}),
		kgo.OnPartitionsRevoked(markWaiting),
		kgo.OnPartitionsLost(markWaiting),
	)
	if err != nil {
		return fmt.Errorf("create Kafka client: %w", err)
	}
	defer client.CloseAllowingRebalance()

	for ctx.Err() == nil {
		fetches := client.PollRecords(ctx, 128)
		if err := fetches.Err(); err != nil {
			return fmt.Errorf("fetch Kafka placements: %w", err)
		}
		records := fetches.Records()
		for _, record := range records {
			err := h.publishKafkaPlacement(record.Value)
			if errors.Is(err, errInvalidKafkaPlacement) {
				log.Printf("skipped invalid Kafka placement at partition %d offset %d", record.Partition, record.Offset)
				continue
			}
			if err != nil {
				return err
			}
		}
		if len(records) > 0 {
			commitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := client.CommitRecords(commitCtx, records...)
			cancel()
			if err != nil {
				return fmt.Errorf("commit Kafka offsets: %w", err)
			}
		}
		client.AllowRebalance()
	}
	return ctx.Err()
}
