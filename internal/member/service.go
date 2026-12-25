package member

import (
	"context"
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

func NewService(cfg *config.Config, db *gorm.DB) *Service {
	return &Service{
		db:  db,
		cfg: cfg,
	}
}

func (s *Service) Start(ctx context.Context) error {
	return nil
}

func (s *Service) Register(req RegisterReq) (member *entity.Member, token string, err error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	username := strings.ToLower(strings.TrimSpace(req.Username))
	if username == "" || len(username) > 64 || strings.Contains(username, "@") || len(email) > 128 || len(req.Password) > 72 {
		return nil, "", ErrInvalidRegistration
	}
	password := req.Password

	// validate
	if len(password) < 6 {
		return nil, "", ErrPasswordTooShort
	}
	local, domain, ok := strings.Cut(email, "@")
	if !ok || local == "" || domain == "" || strings.Contains(domain, "@") || strings.ContainsAny(email, " \r\n\t") {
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
		CreatedAt:    time.Now().UnixMilli(),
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
	account := strings.ToLower(strings.TrimSpace(req.Account))
	password := req.Password

	if err := s.db.Where("username = ? OR email = ?", account, account).First(member).Error; err != nil {
		return nil, "", err
	}

	if err := auth.VerifyPassword(member.PasswordHash, password); err != nil {
		return nil, "", ErrInvalidLogin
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
		Timestamp: time.Now().UnixMilli(),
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
