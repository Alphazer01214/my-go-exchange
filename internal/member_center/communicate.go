package member_center

type LoginReq struct {
	Account  string `json:"account"` // username or email
	Password string `json:"password"`
}

type RegisterReq struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}
