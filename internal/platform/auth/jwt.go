package auth

import (
	"crypto/rand"
	"errors"
	"time"

	"my-go-exchange/internal/constant"

	"github.com/golang-jwt/jwt/v5"
)

type Claim struct {
	Subject int64  `json:"sub_id"`
	Role    string `json:"role"`
	jwt.RegisteredClaims
}

func GenerateToken(secret string, subject int64, role string, ttl time.Duration) (string, error) {
	now := time.Now()
	claim := &Claim{
		Subject: subject,
		Role:    role,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}
	if role == constant.RoleAdmin {
		claim.ID = rand.Text()
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claim).SignedString([]byte(secret))
}

func ParseToken(token string, secret string) (*Claim, error) {
	claim := &Claim{}
	tkn, err := jwt.ParseWithClaims(token, claim, func(token *jwt.Token) (interface{}, error) {
		return []byte(secret), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithExpirationRequired())
	if err != nil {
		return nil, err
	}
	if !tkn.Valid || secret == "" || claim.Subject <= 0 || (claim.Role != constant.RoleAdmin && claim.Role != constant.RoleUser) {
		return nil, errors.New("invalid token")
	}
	return claim, nil
}
