package member

import (
	"errors"
	"fmt"

	"my-go-exchange/internal/constant"
)

var (
	ErrInvalidLogin        = errors.New("invalid account or password")
	ErrInvalidRegistration = errors.New("invalid username, email or password")
	ErrPasswordTooShort    = fmt.Errorf("password must be at least %d characters", constant.MinPasswordBytes)
	ErrInvalidEmail        = errors.New("invalid email address")
	ErrUsernameExists      = errors.New("username already exists")
	ErrEmailExists         = errors.New("email already exists")
)
