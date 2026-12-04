package member_center

import (
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/auth"
	"my-go-exchange/internal/platform/config"
	"strings"
	"time"

	"gorm.io/gorm"
)

type Service struct {
	db  *gorm.DB
	cfg *config.Config
}

func (s *Service) Register(req RegisterReq) (member *entity.Member, token string, err error) {
	email := strings.ToLower(req.Email)
	username := strings.ToLower(req.Username)
	password := req.Password

	// validate
	if len(password) < 6 {
		return nil, "", ErrPasswordTooShort
	}
	if !strings.Contains(email, "@") {
		return nil, "", ErrInvalidEmail
	}

	// is exist
	var usrcnt int64
	var emailcnt int64
	if err := s.db.Model(&entity.Member{}).Where("username = ?", username).Count(&usrcnt).Error; err != nil {
		return nil, "", err
	}
	if usrcnt > 0 {
		return nil, "", ErrUsernameExists
	}
	if err := s.db.Model(&entity.Member{}).Where("email = ?", email).Count(&emailcnt).Error; err != nil {
		return nil, "", err
	}
	if emailcnt > 0 {
		return nil, "", ErrEmailExists
	}

	passwdHash, err := auth.HashPassword(password)
	if err != nil {
		return nil, "", err
	}

	member = &entity.Member{
		Username:     username,
		Email:        email,
		PasswordHash: passwdHash,
		CreatedAt:    time.Now().Unix(),
	}

	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(member).Error; err != nil {
			return err
		}
		return nil
	}); err != nil {
		return nil, "", err
	}
	token, err = auth.GenerateToken(s.cfg.JWTConfig.Secret, member.ID, auth.RoleUser, time.Millisecond*time.Duration(s.cfg.JWTConfig.Expiration.AccessMs))
	if err != nil {
		return nil, "", err
	}
	return member, token, nil
}

func (s *Service) Login(req LoginReq, ip string, userAgent string) (member *entity.Member, token string, err error) {
	// var member entity.Member
	member = &entity.Member{}
	account := strings.ToLower(req.Account)
	password := req.Password

	if err := s.db.Where("username = ? OR email = ?", account, account).First(member).Error; err != nil {
		return nil, "", err
	}

	if err := auth.VerifyPassword(member.PasswordHash, password); err != nil {
		return nil, "", err
	}

	token, err = auth.GenerateToken(s.cfg.JWTConfig.Secret, member.ID, auth.RoleUser, time.Millisecond*time.Duration(s.cfg.JWTConfig.Expiration.AccessMs))
	if err != nil {
		return nil, "", err
	}
	_ = s.loginLog(member.ID, ip, userAgent)
	return member, token, nil
}

func (s *Service) loginLog(memberID int64, ip string, userAgent string) error {
	l := &entity.MemberLoginLog{
		MemberID:  memberID,
		IP:        ip,
		UserAgent: userAgent,
		Timestamp: time.Now().Unix(),
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(l).Error; err != nil {
			return err
		}
		if err := tx.Model(&entity.Member{}).Where("id = ?", memberID).Update("last_login_at", l.Timestamp).Error; err != nil {
			return err
		}
		return nil
	})
}
