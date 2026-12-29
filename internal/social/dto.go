package social

type PostReq struct {
	Title      string `json:"title"`
	Symbol     string `json:"symbol"`
	Content    string `json:"content"`
	Visibility string `json:"visibility"`

	IP string `json:"-"`
}

type UpdatePostReq struct {
	PostID     int64  `json:"post_id"`
	Title      string `json:"title"`
	Content    string `json:"content"`
	Visibility string `json:"visibility"`

	IP string `json:"-"`
}
type CommentReq struct {
	PostID   int64  `json:"post_id"`
	RootID   int64  `json:"root_id"`
	ParentID int64  `json:"parent_id"`
	ReplyTo  int64  `json:"reply_to"`
	Content  string `json:"content"`
	IP       string `json:"-"`
	IsRoot   bool   `json:"is_root"`
}

type InteractionReq struct {
	Enabled *bool `json:"enabled"`
}

type MessageReq struct {
	Content string `json:"content"`
}
