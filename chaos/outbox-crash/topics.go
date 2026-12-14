package main

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"
)

type topicRecord struct {
	topic            string
	partition        int32
	offset           int64
	key              string
	eventID          string
	tenantID         string
	aggregateVersion int64
}

type partitionID struct {
	topic     string
	partition int32
}

func readTopics(ctx context.Context, s settings, topics []string) ([]topicRecord, error) {
	seeds := kgo.SeedBrokers("localhost:" + strconv.Itoa(s.kafkaPort))
	adminClient, err := kgo.NewClient(seeds)
	if err != nil {
		return nil, err
	}
	ends, err := kadm.NewClient(adminClient).ListEndOffsets(ctx, topics...)
	adminClient.Close()
	if err != nil {
		return nil, fmt.Errorf("list end offsets: %w", err)
	}
	remaining := map[partitionID]int64{}
	ends.Each(func(o kadm.ListedOffset) {
		if o.Offset > 0 {
			remaining[partitionID{o.Topic, o.Partition}] = o.Offset
		}
	})

	client, err := kgo.NewClient(seeds, kgo.ConsumeTopics(topics...), kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()))
	if err != nil {
		return nil, err
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	var records []topicRecord
	for len(remaining) > 0 {
		fetches := client.PollFetches(ctx)
		if ctx.Err() != nil {
			return nil, fmt.Errorf("read topics: %d partitions not read to the end: %w", len(remaining), ctx.Err())
		}
		if err := fetches.Err(); err != nil {
			return nil, fmt.Errorf("read topics: %w", err)
		}
		fetches.EachRecord(func(r *kgo.Record) {
			records = append(records, parseRecord(r))
			p := partitionID{r.Topic, r.Partition}
			if end, ok := remaining[p]; ok && r.Offset+1 >= end {
				delete(remaining, p)
			}
		})
	}
	return records, nil
}

func parseRecord(r *kgo.Record) topicRecord {
	out := topicRecord{topic: r.Topic, partition: r.Partition, offset: r.Offset, key: string(r.Key), aggregateVersion: -1}
	for _, h := range r.Headers {
		switch h.Key {
		case "ce_id":
			out.eventID = string(h.Value)
		case "ce_tenantid":
			out.tenantID = string(h.Value)
		case "ce_aggregateversion":
			if v, err := strconv.ParseInt(string(h.Value), 10, 64); err == nil {
				out.aggregateVersion = v
			}
		}
	}
	return out
}
