package social

import (
	"gorm.io/gorm"
	"my-go-exchange/internal/entity"
	"strings"
)

type PostReq struct {
	Title   string `json:"title"`
	Symbol  string `json:"symbol"`
	Content string `json:"content"`
	IP      string `json:"-"`
}

func (s *Service) Post(id int64, req PostReq) (entity.Post, error) {
	p := entity.Post{MemberID: id, Title: strings.TrimSpace(req.Title), Symbol: strings.TrimSpace(req.Symbol), Content: strings.TrimSpace(req.Content), IP: req.IP, Status: "public"}
	if !validText(p.Title, 200) || !validText(p.Content, 20000) || (p.Symbol != "" && !validText(p.Symbol, 32)) {
		return entity.Post{}, errInvalid
	}
	err := s.write(id, func(tx *gorm.DB) error { return tx.Create(&p).Error })
	return p, err
}

func publicPosts(db *gorm.DB) *gorm.DB {
	return db.Model(&entity.Post{}).Where("post.status = ?", "public")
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
	res := s.db.Raw("UPDATE social.post SET view_count = view_count + 1 WHERE id = ? AND status = 'public' RETURNING *", id).Scan(&p)
	if res.Error == nil && res.RowsAffected == 0 {
		return p, gorm.ErrRecordNotFound
	}
	return p, res.Error
}
