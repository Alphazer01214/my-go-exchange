package exchange_api

import (
	"context"
	"errors"
	"log"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func enqueue(tx *gorm.DB, id, topic string) error {
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&entity.OrderCommand{OrderID: id, Topic: topic}).Error
}

// RunOutbox 重试已提交的委托命令。Kafka 确认后进程中断可能导致重复投递。
func (s *Service) RunOutbox(ctx context.Context) {
	for ctx.Err() == nil {
		sent, err := s.dispatchOne(ctx)
		if sent && err == nil {
			continue
		}
		delay := constant.OutboxPollInterval
		if err != nil {
			log.Printf("order outbox: %v", err)
			delay = constant.KafkaRetryDelay
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func (s *Service) dispatchOne(ctx context.Context) (bool, error) {
	var cmd entity.OrderCommand
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 按入队顺序投递，确保同一订单先发下单、后发撤单。
		res := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Order("id").Limit(1).Find(&cmd)
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		var o entity.Order
		if err := tx.Where("order_id = ?", cmd.OrderID).
			Where("instrument_type IN ?", []string{constant.InstrumentTypeSpot, constant.InstrumentTypePerpetual}).
			First(&o).Error; err != nil {
			return err
		}
		if cmd.Topic != constant.TopicPlaceOrder && cmd.Topic != constant.TopicCancelOrder {
			return errors.New("unknown order command")
		}
		if o.CancelRemainAmount == nil && (o.Status == constant.OrderStatusNew || o.Status == constant.OrderStatusPartial) {
			attempt, cancel := context.WithTimeout(ctx, constant.PublishTimeout)
			defer cancel()
			if err := s.bus.Publish(attempt, cmd.Topic, o.Symbol, &o); err != nil {
				return err
			}
		}
		return tx.Delete(&cmd).Error
	})
	return cmd.ID != 0, err
}
