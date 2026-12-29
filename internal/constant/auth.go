package constant

const (
	RoleAdmin = "admin"
	RoleUser  = "user"

	AuthorizationHeader = "Authorization"
	BearerPrefix        = "Bearer "
	ContextAdminID      = "admin_id"
	ContextUserID       = "user_id"
	ContextSimulation   = "is_sim"
	ContextRole         = "role"
)

const (
	MaxUsernameBytes = 64
	MaxEmailBytes    = 128
	MinPasswordBytes = 6
	MaxPasswordBytes = 72
	BcryptCost       = 14
)
