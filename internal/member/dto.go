package member

type LoginReq struct {
	Account  string `json:"account"` // username or email
	Password string `json:"password"`
}

type RegisterReq struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type RefreshReq struct {
	Token string `json:"refresh_token" binding:"required"`
}
