package entity

func (Member) TableName() string         { return "members.member" }
func (MemberLoginLog) TableName() string { return "members.member_login_log" }

type Member struct {
	ID           int64  `gorm:"primaryKey;autoIncrement" json:"id"`
	Email        string `gorm:"size:128" json:"email"`
	Phone        string `gorm:"unique;not null" json:"phone"`
	Username     string `gorm:"unique;not null;varchar(64)" json:"username"`
	PasswordHash string `gorm:"varchar(255);not null" json:"-"`
	Country      string `gorm:"varchar(64)" json:"country"`
	Avatar       string `gorm:"size:255" json:"avatar"`
	//Level        int    `gorm:"not null" json:"level"`
	LastLoginAt int64 `json:"last_login_at"`
	CreatedAt   int64 `json:"created_at"`
	UpdatedAt   int64 `json:"updated_at"`

	// 后续考虑联动 google, alipay 等

	// 实名
	RealName     string `gorm:"varchar(32)" json:"real_name"`
	IdentityCard string `gorm:"varchar(128)" json:"identity_card"`

	// 可见性
	PublicOrders bool `gorm:"not null;default:false" json:"public_orders"`
}

type MemberLoginLog struct {
	ID        int64  `gorm:"primaryKey" json:"id"`
	MemberID  int64  `gorm:"not null" json:"member_id"`
	IP        string `gorm:"size:45" json:"ip"`
	UserAgent string `gorm:"size:255" json:"user_agent"`

	Timestamp int64 `gorm:"not null" json:"timestamp"`
}
