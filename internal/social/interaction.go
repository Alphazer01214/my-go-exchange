package social

import (
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// A unique member/target pair makes retries safe. Only a changed row changes the counter.
func (s *Service) SetInteraction(memberID, targetID int64, kind string, enabled bool) error {
	if targetID <= 0 {
		return errInvalid
	}
	return s.write(memberID, func(tx *gorm.DB) error {
		target := publicPosts(tx)
		column := "like_count"
		var link any
		switch kind {
		case constant.InteractionPostLike:
			link = &entity.PostLike{MemberID: memberID, PostID: targetID}
		case constant.InteractionFavorite:
			link = &entity.PostFavorite{MemberID: memberID, PostID: targetID}
			column = "favorite_count"
		case constant.InteractionCommentLike:
			link = &entity.CommentLike{MemberID: memberID, CommentID: targetID}
			target = publicComments(tx)
		default:
			return errInvalid
		}
		var row struct{ ID int64 }
		target = target.Where("id = ?", targetID)
		if err := target.Session(&gorm.Session{}).Select("id").Take(&row).Error; err != nil {
			return err
		}
		delta := 1
		var res *gorm.DB
		if enabled {
			res = tx.Clauses(clause.OnConflict{DoNothing: true}).Create(link)
		} else {
			delta = -1
			res = tx.Where(link).Delete(link)
		}
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		return target.UpdateColumn(column, gorm.Expr(column+" + ?", delta)).Error
	})
}

func (s *Service) SendMessage(from, to int64, content string) (entity.ChatMessage, error) {
	m := entity.ChatMessage{FromMemberID: from, ToMemberID: to, Content: content}
	if from == to || !validText(content, constant.MessageLimit) {
		return entity.ChatMessage{}, errInvalid
	}
	err := s.write(from, func(tx *gorm.DB) error {
		if err := member(tx, to); err != nil {
			return err
		}
		return tx.Create(&m).Error
	})
	return m, err
}

func (s *Service) Messages(id, peer int64, page, size int) ([]entity.ChatMessage, error) {
	q := s.db.Where("(from_member_id = ? AND to_member_id = ?) OR (from_member_id = ? AND to_member_id = ?)", id, peer, peer, id)
	return list[entity.ChatMessage](q.Order("id desc"), page, size)
}
func (s *Service) Notifications(id int64, page, size int) ([]entity.Notification, error) {
	return list[entity.Notification](s.db.Where("to_member_id = ?", id).Order("id desc"), page, size)
}

func (s *Service) MarkRead(id, recordID int64, chat bool) error {
	q := s.db.Model(&entity.Notification{})
	if chat {
		q = s.db.Model(&entity.ChatMessage{})
	}
	res := q.Where("id = ? AND to_member_id = ?", recordID, id).Update("is_read", true)
	if res.Error == nil && res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return res.Error
}
