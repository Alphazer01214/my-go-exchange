package member

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/platform/auth"

	"gorm.io/gorm"
)

func digest(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *Service) insertRefreshToken(tx *gorm.DB, id int64) (string, error) {
	raw := rand.Text()
	expiresAt := time.Now().UnixMilli() + s.cfg.JWTConfig.Expiration.RefreshMs
	err := tx.Exec("INSERT INTO members.refresh_session (digest,member_id,expires_at) VALUES (?,?,?)", digest(raw), id, expiresAt).Error
	return raw, err
}

func (s *Service) CreateRefreshToken(memberID int64) (string, error) {
	return s.insertRefreshToken(s.db, memberID)
}

func (s *Service) Refresh(raw string) (string, string, error) {
	var token, next string
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var id int64
		res := tx.Raw("DELETE FROM members.refresh_session WHERE digest = ? AND expires_at > ? RETURNING member_id",
			digest(raw), time.Now().UnixMilli()).Scan(&id)
		if res.Error != nil {
			return res.Error
		}
		if id == 0 {
			return ErrInvalidLogin
		}
		var err error
		next, err = s.insertRefreshToken(tx, id)
		if err != nil {
			return err
		}
		token, err = auth.GenerateToken(s.cfg.JWTConfig.Secret, id, constant.RoleUser, time.Duration(s.cfg.JWTConfig.Expiration.AccessMs)*time.Millisecond)
		return err
	})

	if err != nil {
		return "", "", err
	}
	return token, next, nil
}

func (s *Service) Logout(raw string) error {
	return s.db.Exec("DELETE FROM members.refresh_session WHERE digest = ?", digest(raw)).Error
}
