package social

import (
	"strings"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"

	"gorm.io/gorm"
)

func (s *Service) Post(id int64, req PostReq) (entity.Post, error) {
	if !validText(req.Title, constant.PostTitleLimit) || !validText(req.Symbol, constant.PostSymbolLimit) || !validText(req.Content, constant.PostContentLimit) {
		return entity.Post{}, errInvalid
	}
	p := entity.Post{MemberID: id, Title: strings.TrimSpace(req.Title), Symbol: strings.TrimSpace(req.Symbol), Content: strings.TrimSpace(req.Content), IP: req.IP, Status: constant.SocialStatusPublic, Visibility: req.Visibility}
	if !validText(p.Title, constant.StoredTitleLimit) || !validText(p.Content, constant.StoredContentLimit) || (p.Symbol != "" && !validText(p.Symbol, constant.StoredSymbolLimit)) {
		return entity.Post{}, errInvalid
	}
	err := s.write(id, func(tx *gorm.DB) error { return tx.Create(&p).Error })
	return p, err
}

func publicPosts(db *gorm.DB) *gorm.DB {
	return db.Model(&entity.Post{}).Where("post.status = ?", constant.SocialStatusPublic)
}

func (s *Service) Posts(symbol string, page, size int) ([]entity.Post, error) {
	q := publicPosts(s.db)
	if symbol != "" {
		q = q.Where("symbol = ?", symbol)
	}
	return list[entity.Post](q.Order("is_pinned desc, created_at desc, id desc"), page, size)
}

func (s *Service) Favorites(id int64, page, size int) ([]entity.Post, error) {
	q := publicPosts(s.db).Joins("JOIN social.post_favorite f ON f.post_id = post.id").Where("f.member_id = ?", id)
	return list[entity.Post](q.Order("f.id desc"), page, size)
}

func (s *Service) GetPost(id int64) (entity.Post, error) {
	var p entity.Post
	res := s.db.Raw("UPDATE social.post SET view_count = view_count + 1 WHERE id = ? AND status = ? RETURNING *", id, constant.SocialStatusPublic).Scan(&p)
	if res.Error == nil && res.RowsAffected == 0 {
		return p, gorm.ErrRecordNotFound
	}
	return p, res.Error
}

func (s *Service) UpdatePost(id int64, req UpdatePostReq) (entity.Post, error) {
	if !validText(req.Title, constant.PostTitleLimit) || !validText(req.Content, constant.PostContentLimit) {
		return entity.Post{}, errInvalid
	}
	var p entity.Post
	err := s.write(id, func(tx *gorm.DB) error {
		res := tx.Model(&entity.Post{}).Where("id = ? AND member_id = ?", req.PostID, id).Updates(map[string]any{"title": strings.TrimSpace(req.Title), "content": strings.TrimSpace(req.Content), "visibility": req.Visibility})
		if res.Error == nil && res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		if res.Error != nil {
			return res.Error
		}
		return tx.Where("id = ?", req.PostID).Take(&p).Error
	})
	return p, err
}
