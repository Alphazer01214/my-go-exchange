package social

import "my-go-exchange/internal/entity"

type CommentReq struct {
	PostID int64
	RootID int64
	ReplyTo int64
	Content string `json:"content"`
	IP string `json:"ip"`
}

func (s *Service) Comment(id int64, req CommentReq) (entity.Comment, error) {
	var member entity.Member
	var comment entity.Comment
	if err := s.db.Model(&member).Where("id = ?", id).Error; err != nil {
		return comment, err
	}

	comment = entity.Comment{
		MemberID: id,
		PostID: req.PostID,
		RootID: req.RootID,
		ReplyTo: req.ReplyTo,
		Content: req.Content,
		IP: req.IP,
		
	}

	return comment, nil
}
