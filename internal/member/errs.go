package member

import "errors"

var (
	ErrInvalidLogin        = errors.New("invalid account or password")
	ErrInvalidRegistration = errors.New("invalid username, email or password")
	ErrPasswordTooShort    = errors.New("password must be at least 6 characters")
	ErrInvalidEmail        = errors.New("invalid email address")
	ErrUsernameExists      = errors.New("username already exists")
	ErrEmailExists         = errors.New("email already exists")
)
