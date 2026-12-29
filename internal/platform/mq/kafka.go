package mq

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"my-go-exchange/internal/constant"

	"github.com/segmentio/kafka-go"
)

type Bus struct {
	brokers []string
	writers sync.Map
}

func NewBus(brokers []string) *Bus {
	return &Bus{
		brokers: brokers,
	}
}

func (b *Bus) writer(topic string) *kafka.Writer {
	if w, ok := b.writers.Load(topic); ok {
		return w.(*kafka.Writer)
	}
	w := &kafka.Writer{
		Addr:                   kafka.TCP(b.brokers...),
		Topic:                  topic,
		Balancer:               &kafka.Hash{},
		RequiredAcks:           kafka.RequireAll,
		AllowAutoTopicCreation: true,
		BatchTimeout:           constant.KafkaBatchTimeout,
	}
	// Local synchronous publishers wait for the ack before submitting the next message.
	if os.Getenv("EXCHANGE_LOCAL_LOW_LATENCY") == "1" {
		w.BatchSize = 1
	}
	a, _ := b.writers.LoadOrStore(topic, w)
	return a.(*kafka.Writer)
}

func (b *Bus) Publish(ctx context.Context, topic string, key string, value interface{}) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return b.writer(topic).WriteMessages(ctx, kafka.Message{
		Key:   []byte(key),
		Value: data,
		Time:  time.Now(),
	})
}

func (b *Bus) Consume(ctx context.Context, group string, topic string, handler func(context.Context, interface{}, interface{}) error) {
	// 新集群可能在首次查询元数据时才创建主题。若此时直接加入消费组，
	// 组长可能为整组分配零个分区，直到下一次重平衡才会继续消费。
	if len(b.brokers) == 0 {
		log.Printf("no Kafka broker for %s", topic)
		return
	}
	for i := 0; ; i++ {
		attempt, cancel := context.WithTimeout(ctx, constant.KafkaLookupTimeout)
		partitions, err := kafka.DefaultDialer.LookupPartitions(attempt, "tcp", b.brokers[i%len(b.brokers)], topic)
		cancel()
		if err == nil && len(partitions) > 0 {
			break
		}
		if i%constant.KafkaLookupLogEvery == 0 {
			log.Printf("waiting for Kafka topic %s: %v", topic, err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(constant.KafkaRetryDelay):
		}
	}
	offset := int64(kafka.FirstOffset)
	// A new mark subscriber needs live prints only. Durable consumers still replay.
	if group == constant.GroupInternalMark {
		offset = kafka.LastOffset
	}
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:                b.brokers,
		GroupID:                group,
		WatchPartitionChanges:  true,
		PartitionWatchInterval: constant.KafkaPartitionWatchInterval,
		Topic:                  topic,
		MinBytes:               1,
		MaxBytes:               constant.KafkaMaxBytes,
		CommitInterval:         0,
		StartOffset:            offset,
	})
	go func() {
		<-ctx.Done()
		_ = reader.Close()
	}()
	for {
		// ReadMessage commits group offsets before the handler runs.
		msg, err := reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			fmt.Println("kafka read message error:", err)
			time.Sleep(constant.KafkaRetryDelay)
			continue
		}
		if err := handler(ctx, msg.Key, msg.Value); err != nil {
			// retry until success or context canceled
			for {
				fmt.Println("retry kafka message error:", err)
				select {
				case <-ctx.Done():
					return
				case <-time.After(constant.KafkaRetryDelay):

				}
				err = handler(ctx, msg.Key, msg.Value)
				if err == nil {
					break
				}
			}
		}
		if err := reader.CommitMessages(ctx, msg); err != nil {
			fmt.Println("kafka commit message error:", err)
		}
	}
}

func (b *Bus) Close() error {
	b.writers.Range(func(key, value interface{}) bool {
		if err := value.(*kafka.Writer).Close(); err != nil {
			fmt.Println("kafka writer close error:", err)
		}
		return true
	})
	return nil
}
