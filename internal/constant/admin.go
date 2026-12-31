package constant

import "time"

const (
	ServiceAdmin          = "admin"
	PortAdmin             = "6009"
	AdminTokenTTL         = 30 * time.Minute
	AdminMinPasswordBytes = 12
	AdminLoginConcurrency = 4
	AdminActionLogin      = "admin.login"
	AdminActionLogout     = "admin.logout"
	AdminActionCreate     = "admin.create"
	AdminActionPassword   = "admin.password"
	AdminUsernamePattern  = "^[a-zA-Z0-9_.-]{1,64}$"
	AdminTokenSecretEnv   = "EXCHANGE_ADMIN_JWT_SECRET"
	AdminMinSecretBytes   = 32
	FundStatusCancelled   = "cancelled"
	ManualChannel         = "manual"
	ContextAdmin          = "current_admin"
)
