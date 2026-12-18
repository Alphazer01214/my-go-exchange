package social

type PostReq struct {
	Title   string `json:"title"`
	Symbol  string `json:"symbol"`
	Content string `json:"content"`
	Visibility string `json:"visibility"`

	IP      string `json:"-"`
}

type UpdatePostReq struct {
	PostID int64 `json:"post_id"`
	Title   string `json:"title"`
	Content string `json:"content"`
	Visibility string `json:"visibility"`

	IP 	string `json:"-"`
}