package mq

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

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
		BatchTimeout:           10 * time.Millisecond,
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
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers: b.brokers,
		GroupID: group,
		Topic: topic,
		MinBytes: 1,
		MaxBytes: 10 << 20,
		CommitInterval: 0,
		StartOffset: kafka.FirstOffset,
	})
	go func() {
		<-ctx.Done()
		_ = reader.Close()
	} ()
	for {
		// ReadMessage commits group offsets before the handler runs.
		msg, err := reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			fmt.Println("kafka read message error:", err)
			time.Sleep(time.Second)
			continue
		}
		if err := handler(ctx, msg.Key, msg.Value); err != nil {
			// retry until success or context canceled
			for {
				fmt.Println("retry kafka message error:", err)
				select {
				case <-ctx.Done():
					return
					case <-time.After(time.Second):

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

func (b *Bus) Close()error {
	b.writers.Range(func(key, value interface{}) bool {
		if err := value.(*kafka.Writer).Close(); err != nil {
			fmt.Println("kafka writer close error:", err)
		}
		return true
	})
	return nil
}
