package social

import (
	"errors"
	"strings"
	"unicode/utf8"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"gorm.io/gorm"
)

type Service struct{ db *gorm.DB }

func NewService(db *gorm.DB) *Service { return &Service{db: db} }

var errInvalid = errors.New("invalid parameters")

func validText(v string, limit int) bool {
	return strings.TrimSpace(v) != "" && !strings.ContainsRune(v, 0) && utf8.RuneCountInString(v) <= limit
}

func member(db *gorm.DB, id int64) error {
	if id <= 0 {
		return errInvalid
	}
	var row struct{ ID int64 }
	return db.Table("members.member").Select("id").Where("id = ?", id).Take(&row).Error
}

func (s *Service) write(id int64, fn func(*gorm.DB) error) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := member(tx, id); err != nil {
			return err
		}
		return fn(tx)
	})
}

func list[T any](db *gorm.DB, page, size int) ([]T, error) {
	if page < 1 || page > constant.MaxPage || size < 1 || size > constant.MaxPageSize {
		return nil, errInvalid
	}
	var rows []T
	err := db.Offset((page - 1) * size).Limit(size).Find(&rows).Error
	return rows, err
}

func notify(tx *gorm.DB, from, to int64, content string) error {
	if from == to {
		return nil
	}
	return tx.Create(&entity.Notification{FromMemberID: from, ToMemberID: to, Content: content}).Error
}
