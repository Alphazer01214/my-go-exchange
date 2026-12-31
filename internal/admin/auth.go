package admin

import (
	"context"
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/auth"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var adminName = regexp.MustCompile(constant.AdminUsernamePattern)

func sessionHash(token string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(token))) }

func validPassword(password string) bool {
	return len(password) >= constant.AdminMinPasswordBytes && len(password) <= constant.MaxPasswordBytes && strings.TrimSpace(password) != ""
}

// Bootstrap is CLI-only. Concurrent first starts cannot create two administrators.
func (s *Service) Bootstrap(ctx context.Context, username, password string) error {
	if !adminName.MatchString(username) || !validPassword(password) {
		return constant.ErrAdminInput
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("LOCK TABLE " + (entity.Admin{}).TableName() + " IN SHARE ROW EXCLUSIVE MODE").Error; err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&entity.Admin{}).Count(&count).Error; err != nil {
			return err
		}
		if count != 0 {
			return constant.ErrAdminExists
		}
		row := entity.Admin{Username: username, PasswordHash: hash, Enabled: true}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
		return tx.Create(&entity.AdminOperationLog{AdminID: row.ID, Action: constant.AdminActionCreate}).Error
	})
}

func (s *Service) Login(ctx context.Context, secret string, req LoginReq) (*Session, error) {
	if !adminName.MatchString(req.Username) || len(req.Password) > constant.MaxPasswordBytes || req.Password == "" {
		return nil, constant.ErrAdminCredentials
	}
	var a entity.Admin
	res := s.db.WithContext(ctx).Where("username=? AND enabled", req.Username).Limit(1).Find(&a)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected != 1 || auth.VerifyPassword(a.PasswordHash, req.Password) != nil {
		return nil, constant.ErrAdminCredentials
	}
	token, err := auth.GenerateToken(secret, a.ID, constant.RoleAdmin, constant.AdminTokenTTL)
	if err != nil {
		return nil, err
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// A password change or deactivation during bcrypt verification invalidates the attempt.
		res := tx.Model(&entity.Admin{}).Where("id=? AND enabled AND password_hash=?", a.ID, a.PasswordHash).Update("session_hash", sessionHash(token))
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return constant.ErrAdminCredentials
		}
		return tx.Create(&entity.AdminOperationLog{AdminID: a.ID, Action: constant.AdminActionLogin}).Error
	})
	if err != nil {
		return nil, err
	}
	a.PasswordHash = ""
	a.SessionHash = ""
	return &Session{Admin: a, Token: token, ExpiresInMS: constant.AdminTokenTTL.Milliseconds()}, nil
}

func (s *Service) current(ctx context.Context, id int64, token string) (entity.Admin, error) {
	var a entity.Admin
	res := s.db.WithContext(ctx).Select("id", "username", "enabled").Where("id=? AND enabled AND session_hash=?", id, sessionHash(token)).Limit(1).Find(&a)
	if res.Error != nil {
		return a, res.Error
	}
	if res.RowsAffected != 1 {
		return a, constant.ErrAdminCredentials
	}
	return a, nil
}

func (s *Service) endSession(ctx context.Context, id int64, token string, change *PasswordReq) error {
	action := constant.AdminActionLogout
	values := map[string]any{"session_hash": ""}
	if change != nil {
		if !validPassword(change.New) || change.New == change.Current || len(change.Current) > constant.MaxPasswordBytes {
			return constant.ErrAdminInput
		}
		var a entity.Admin
		if err := s.db.WithContext(ctx).First(&a, id).Error; err != nil {
			return err
		}
		if auth.VerifyPassword(a.PasswordHash, change.Current) != nil {
			return constant.ErrAdminCredentials
		}
		hash, err := auth.HashPassword(change.New)
		if err != nil {
			return err
		}
		action = constant.AdminActionPassword
		values["password_hash"] = hash
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&entity.Admin{}).Where("id=? AND enabled AND session_hash=?", id, sessionHash(token)).Updates(values)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected != 1 {
			return constant.ErrAdminCredentials
		}
		return tx.Create(&entity.AdminOperationLog{AdminID: id, Action: action}).Error
	})
}

func activeReviewer(tx *gorm.DB, id int64, hash string) error {
	q := tx.Select("id").Clauses(clause.Locking{Strength: "SHARE"}).Where("id=? AND enabled", id)
	if hash != "" {
		q = q.Where("session_hash=?", hash)
	}
	res := q.Limit(1).Find(&entity.Admin{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 || id <= 0 {
		return constant.ErrAdminUnavailable
	}
	return nil
}
