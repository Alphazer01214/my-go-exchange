package entity

type Post struct {
	ID            int64  `gorm:"primaryKey" json:"id"`
	MemberID      int64  `json:"member_id"`
	Symbol        string `json:"symbol"`
	Title         string `json:"title"`
	Content       string `json:"content"`
	Status        string `json:"status"`     // published, pending
	Visibility    string `json:"visibility"` // public, private
	CommentCount  int64  `json:"comment_count"`
	LikeCount     int64  `json:"like_count"`
	ViewCount     int64  `json:"view_count"`
	FavoriteCount int64  `json:"favorite_count"`
	ShareCount    int64  `json:"share_count"`
	IsPinned      bool   `json:"is_pinned"`
	IP            string `json:"-"`
	CreatedAt     int64  `json:"created_at"`
	UpdatedAt     int64  `json:"updated_at"`
}

func (Post) TableName() string { return "social.post" }

// unique member_id, post_id
// index member_id, created_at
type PostLike struct {
	ID        int64 `gorm:"primaryKey" json:"id"`
	MemberID  int64 `json:"member_id"`
	PostID    int64 `json:"post_id"`
	CreatedAt int64 `json:"created_at"`
}

func (PostLike) TableName() string { return "social.post_like" }

type PostFavorite struct {
	ID        int64 `gorm:"primaryKey" json:"id"`
	MemberID  int64 `json:"member_id"`
	PostID    int64 `json:"post_id"`
	CreatedAt int64 `json:"created_at"`
}

func (PostFavorite) TableName() string { return "social.post_favorite" }

type Comment struct {
	ID         int64  `gorm:"primaryKey" json:"id"`
	MemberID   int64  `json:"member_id"`
	PostID     int64  `json:"post_id"`
	RootID     int64  `json:"root_id"`
	ParentID   int64  `json:"parent_id"`
	ReplyTo    int64  `json:"reply_to"`
	Content    string `json:"content"`
	LikeCount  int64  `json:"like_count"`
	ReplyCount int64  `json:"reply_count"`
	Status     string `json:"status"`
	IsPinned   bool   `json:"is_pinned"`
	IP         string `json:"-"`
	CreatedAt  int64  `json:"created_at"`
	UpdatedAt  int64  `json:"updated_at"`
}

func (Comment) TableName() string { return "social.comment" }

type CommentLike struct {
	ID        int64 `gorm:"primaryKey" json:"id"`
	MemberID  int64 `json:"member_id"`
	CommentID int64 `json:"comment_id"`
	CreatedAt int64 `json:"created_at"`
}

func (CommentLike) TableName() string { return "social.comment_like" }

type Notification struct {
	ID           int64  `gorm:"primaryKey" json:"id"`
	ToMemberID   int64  `json:"to_member_id"`
	FromMemberID int64  `json:"from_member_id"`
	Content      string `json:"content"`
	IsRead       bool   `json:"is_read"`
	CreatedAt    int64  `json:"created_at"`
}

func (Notification) TableName() string { return "social.notification" }

type ChatMessage struct {
	ID           int64  `gorm:"primaryKey" json:"id"`
	FromMemberID int64  `json:"from_member_id"`
	ToMemberID   int64  `json:"to_member_id"`
	Content      string `json:"content"`
	IsRead       bool   `json:"is_read"`
	CreatedAt    int64  `json:"created_at"`
}

func (ChatMessage) TableName() string { return "social.chat_message" }
