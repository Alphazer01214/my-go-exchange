package entity

type Post struct {
	ID int64 `gorm:"primaryKey" json:"id"`
	MemberID int64
	Symbol string 
	Title string
	Content string
	Status string  // public/private/banned/checking
	CommentCount int64
	LikeCount int64
	ViewCount int64
	FavoriteCount int64
	ShareCount int64
	IsPinned bool
	IP string

	CreatedAt int64
	UpdatedAt int64
}

type Comment struct {
	ID int64
	MemberID int64
	PostID int64
	RootID int64
	ParentID int64
	ReplyTo int64
	Content string
	LikeCount int64
	ReplyCount int64
	Status string
	IsPinned bool
	IP  string 

	CreatedAt int64
	UpdatedAt int64
}
