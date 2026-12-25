package exchange_api

import (
	"context"
	"errors"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"log"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"time"
)

type command struct {
	ID      int64
	OrderID string
	Topic   string
}

func (command) TableName() string { return "exchange.order_outbox" }

func enqueue(tx *gorm.DB, id, topic string) error {
	return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&command{OrderID: id, Topic: topic}).Error
}

func (s *Service) CancelAllSimulation(memberID int64, symbol string) ([]string, error) {
	var ids []string
	err := s.db.Transaction(func(tx *gorm.DB) error {
		err := tx.Model(&entity.Order{}).Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("member_id=? AND is_simulation=? AND instrument_type=? AND symbol=? AND status IN ?", memberID, true, constant.InstrumentTypeSpot, symbol, []string{constant.OrderStatusNew, constant.OrderStatusPartial}).
			Order("id").Pluck("order_id", &ids).Error
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := enqueue(tx, id, constant.TopicCancelOrder); err != nil {
				return err
			}
		}
		return nil
	})
	return ids, err
}

// RunOutbox retries committed orders after broker outages or process restarts.
// A crash after Kafka acknowledges can redeliver the same order ID.
func (s *Service) RunOutbox(ctx context.Context) {
	for ctx.Err() == nil {
		sent, err := s.dispatchOne(ctx)
		if sent && err == nil {
			continue
		}
		delay := 100 * time.Millisecond
		if err != nil {
			log.Printf("order outbox: %v", err)
			delay = time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func (s *Service) dispatchOne(ctx context.Context) (bool, error) {
	var cmd command
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// The oldest pending command for an order must be published first.
		res := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Order("id").Limit(1).Find(&cmd)
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		var o entity.Order
		if err := tx.Where("order_id=? AND is_simulation=? AND instrument_type=?", cmd.OrderID, true, constant.InstrumentTypeSpot).First(&o).Error; err != nil {
			return err
		}
		if cmd.Topic != constant.TopicPlaceOrder && cmd.Topic != constant.TopicCancelOrder {
			return errors.New("unknown order command")
		}
		if o.Status == constant.OrderStatusNew || o.Status == constant.OrderStatusPartial {
			attempt, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			if err := s.bus.Publish(attempt, cmd.Topic, o.Symbol, &o); err != nil {
				return err
			}
		}
		return tx.Delete(&cmd).Error
	})
	return cmd.ID != 0, err
}
