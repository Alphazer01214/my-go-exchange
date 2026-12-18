package social

import (
	"fmt"
	"gorm.io/gorm"
	"my-go-exchange/internal/entity"
	"strings"
)

type CommentReq struct {
	PostID   int64  `json:"post_id"`
	RootID   int64  `json:"root_id"`
	ParentID int64  `json:"parent_id"`
	ReplyTo  int64  `json:"reply_to"`
	Content  string `json:"content"`
	IP       string `json:"-"`
	IsRoot   bool   `json:"is_root"`
}

func (s *Service) Comment(id int64, req CommentReq) (entity.Comment, error) {
	c := entity.Comment{MemberID: id, PostID: req.PostID, RootID: -1, ParentID: -1, Content: strings.TrimSpace(req.Content), IP: req.IP, Status: "public"}
	if !validText(c.Content, 2000) || req.PostID <= 0 || req.ParentID < -1 || req.RootID < -1 {
		return entity.Comment{}, errInvalid
	}
	parentID := req.ParentID
	if parentID <= 0 {
		parentID = req.RootID
	}
	if req.IsRoot && parentID > 0 {
		return entity.Comment{}, errInvalid
	}
	err := s.write(id, func(tx *gorm.DB) error {
		var post entity.Post
		if err := publicPosts(tx).First(&post, c.PostID).Error; err != nil {
			return err
		}
		to := post.MemberID
		if parentID > 0 {
			var parent entity.Comment
			if err := tx.Where("post_id = ? AND status = 'public'", c.PostID).First(&parent, parentID).Error; err != nil {
				return err
			}
			c.RootID = parent.RootID
			if c.RootID == -1 {
				c.RootID = parent.ID
			}
			if req.RootID != 0 && req.RootID != c.RootID {
				return errInvalid
			}
			c.ParentID = parent.ID
			c.ReplyTo = parent.MemberID
			to = parent.MemberID
			res := tx.Model(&entity.Comment{}).Where("id = ? AND post_id = ? AND root_id = -1 AND status = 'public'", c.RootID, c.PostID).UpdateColumn("reply_count", gorm.Expr("reply_count + 1"))
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 0 {
				return gorm.ErrRecordNotFound
			}
		}
		if err := tx.Create(&c).Error; err != nil {
			return err
		}
		if err := tx.Model(&post).UpdateColumn("comment_count", gorm.Expr("comment_count + 1")).Error; err != nil {
			return err
		}
		return notify(tx, id, to, fmt.Sprintf("帖子 #%d 收到新评论 #%d", post.ID, c.ID))
	})
	return c, err
}

func publicComments(db *gorm.DB) *gorm.DB {
	return db.Model(&entity.Comment{}).Where("status = 'public' AND post_id IN (?)", publicPosts(db).Select("id"))
}

func (s *Service) GetPostCommentsByTime(postID int64, page, size int) ([]entity.Comment, error) {
	return list[entity.Comment](publicComments(s.db).Where("post_id = ? AND root_id = -1", postID).Order("is_pinned desc, created_at desc, id desc"), page, size)
}
func (s *Service) GetPostCommentsByHot(postID int64, page, size int) ([]entity.Comment, error) {
	return list[entity.Comment](publicComments(s.db).Where("post_id = ? AND root_id = -1", postID).Order("is_pinned desc, (like_count + reply_count) desc, created_at desc, id desc"), page, size)
}
func (s *Service) GetCommentReplies(rootID int64, page, size int) ([]entity.Comment, error) {
	roots := publicComments(s.db).Select("id").Where("id = ? AND root_id = -1", rootID)
	return list[entity.Comment](publicComments(s.db).Where("root_id IN (?)", roots).Order("created_at, id"), page, size)
}
