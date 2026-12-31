package admin

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"my-go-exchange/internal/account"
	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/auth"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/database"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

func TestAdminHTTP(t *testing.T) {
	if os.Getenv("EXCHANGE_API_TEST") != "1" || os.Getenv("EXCHANGE_PG_USER") != "exchange_dev" {
		t.Skip("use make test-integration")
	}
	t.Chdir("../..")
	cfg := config.Load("test", "")
	if cfg.PostgresConfig.Host != "127.0.0.1" || cfg.PostgresConfig.Database != "postgres" {
		t.Fatal("development database required")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := database.Open(cfg.PostgresConfig)
	check(err)
	pool, err := db.DB()
	check(err)
	defer pool.Close()
	if !db.Migrator().HasColumn(&entity.Admin{}, "session_hash") || !db.Migrator().HasTable(&entity.AdminOperationLog{}) || !db.Migrator().HasTable(&entity.FundRequest{}) {
		t.Fatal("admin entrypoint schema check failed")
	}
	tx := db.Begin()
	check(tx.Error)
	defer tx.Rollback()
	svc := NewService(tx)
	var existing int64
	check(tx.Model(&entity.Admin{}).Count(&existing).Error)
	if existing == 0 {
		check(svc.Bootstrap(t.Context(), "first-admin", uuid.NewString()))
	}
	if err := svc.Bootstrap(t.Context(), "another-admin", uuid.NewString()); !errors.Is(err, constant.ErrAdminExists) {
		t.Fatal("duplicate bootstrap", err)
	}
	name := uuid.NewString()
	password := uuid.NewString()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	check(err)
	reviewer := entity.Admin{Username: name, PasswordHash: string(hash), Enabled: true}
	check(tx.Create(&reviewer).Error)
	member := entity.Member{Username: name, Email: name + "@example.test", IdentityCard: "private-id", PasswordHash: "private-hash"}
	check(tx.Create(&member).Error)
	other := entity.Member{Username: uuid.NewString()}
	check(tx.Create(&other).Error)
	secret := uuid.NewString()
	router := gin.New()
	NewApi(svc, secret).RegisterRoutes(router)
	account.NewApi(cfg, account.NewService(tx, cfg, nil)).RegisterRoutes(router)
	userToken, err := auth.GenerateToken(cfg.JWTConfig.Secret, member.ID, constant.RoleUser, time.Minute)
	check(err)
	otherToken, err := auth.GenerateToken(cfg.JWTConfig.Secret, other.ID, constant.RoleUser, time.Minute)
	check(err)
	call := func(token, method, path, body string, want int) json.RawMessage {
		t.Helper()
		if strings.HasPrefix(path, "/accounts") {
			sep := "?"
			if strings.Contains(path, "?") {
				sep = "&"
			}
			path += sep + "is_sim=false"
		}
		req := httptest.NewRequest(method, constant.APIPrefix+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d", method, path, w.Code, want)
		}
		raw := w.Body.String()
		for _, bad := range []string{"password_hash", "session_hash", "private-id", "private-hash", string(hash)} {
			if strings.Contains(raw, bad) {
				t.Fatal("private data leaked", path)
			}
		}
		var r struct{ Data json.RawMessage }
		check(json.Unmarshal(w.Body.Bytes(), &r))
		return r.Data
	}
	parseID := func(raw json.RawMessage) int64 {
		var r struct{ ID int64 }
		check(json.Unmarshal(raw, &r))
		if r.ID == 0 {
			t.Fatal("missing id")
		}
		return r.ID
	}
	login := func(p string, want int) string {
		var r Session
		data := call("", "POST", "/admin/login", fmt.Sprintf(`{"username":%q,"password":%q}`, name, p), want)
		if want == 200 {
			check(json.Unmarshal(data, &r))
			if r.Token == "" || r.Admin.ID != reviewer.ID {
				t.Fatal("bad session")
			}
		}
		return r.Token
	}
	call("", "GET", "/admin/dashboard", "", 401)
	call(userToken, "GET", "/admin/dashboard", "", 401)
	wrongRole, err := auth.GenerateToken(secret, reviewer.ID, constant.RoleUser, time.Minute)
	check(err)
	call(wrongRole, "GET", "/admin/me", "", 403)
	login("wrong", 401)
	old := login(password, 200)
	token := login(password, 200)
	call(old, "GET", "/admin/me", "", 401)
	call(token, "GET", "/admin/me", "", 200)
	call(token, "GET", "/accounts/status", "", 401)
	call(userToken, "POST", "/accounts/open", `{"accepted":true,"agreement_version":"account-v1"}`, 200)
	call(userToken, "POST", "/accounts/contract/open", `{"accepted":true,"agreement_version":"contract-v1"}`, 200)
	for _, path := range []string{"/status", "/overview", "/assets", "/deposit/channels", "/withdraw/channels", "?type=funding", "/transactions?type=funding"} {
		call(userToken, "GET", "/accounts"+path, "", 200)
	}
	call(userToken, "POST", "/accounts/deposit", `{"asset":"USDT","amount":"9","channel":"other","client_id":"x"}`, 400)
	id := parseID(call(userToken, "POST", "/accounts/deposit", `{"asset":"USDT","amount":"100","client_id":"d1"}`, 200))
	deposit := fmt.Sprintf("/admin/deposits/%d", id)
	call(otherToken, "GET", fmt.Sprintf("/accounts/deposit/%d", id), "", 404)
	call(userToken, "POST", deposit+"/approve", "", 401)
	call(token, "GET", deposit, "", 200)
	call(token, "GET", "/admin/members?size=0", "", 400)
	call(token, "GET", "/admin/deposits?start=10&end=1", "", 400)
	call(token, "GET", "/admin/withdrawals?status=bogus", "", 400)
	var dashboard Dashboard
	check(json.Unmarshal(call(token, "GET", "/admin/dashboard", "", 200), &dashboard))
	if dashboard.PendingDeposits < 1 {
		t.Fatal("missing pending deposit")
	}
	call(token, "POST", fmt.Sprintf("/admin/withdrawals/%d/approve", id), "", 404)
	call(token, "POST", deposit+"/approve", "", 200)
	call(token, "POST", deposit+"/approve", "", 409)
	call(userToken, "POST", "/accounts/transfer", `{"client_id":"t1","asset":"USDT","amount":"20","from_type":"funding","to_type":"spot"}`, 200)
	avail := call(userToken, "GET", "/accounts/transfer/available?asset=USDT&from_type=funding&to_type=spot", "", 200)
	if !strings.Contains(string(avail), `"available":"80"`) {
		t.Fatal(string(avail))
	}
	withdraw := func(key string) int64 {
		return parseID(call(userToken, "POST", "/accounts/withdraw", fmt.Sprintf(`{"asset":"USDT","amount":"25","client_id":%q,"address":"test"}`, key), 200))
	}
	wid := withdraw("w1")
	cancel := fmt.Sprintf("/accounts/withdraw/%d/cancel", wid)
	call(otherToken, "POST", cancel, "", 404)
	call(userToken, "POST", cancel, "", 200)
	call(userToken, "POST", cancel, "", 200)
	call(token, "POST", fmt.Sprintf("/admin/withdrawals/%d/approve", wid), "", 409)
	wid = withdraw("w2")
	reject := fmt.Sprintf("/admin/withdrawals/%d/reject", wid)
	call(token, "POST", reject, "{}", 400)
	call(token, "POST", reject, `{"reason":"not verified"}`, 200)
	wid = withdraw("w3")
	call(token, "POST", fmt.Sprintf("/admin/withdrawals/%d/approve", wid), "", 200)
	call(userToken, "POST", fmt.Sprintf("/accounts/withdraw/%d/cancel", wid), "", 409)
	call(userToken, "POST", "/accounts/withdraw", `{"asset":"USDT","amount":"56","client_id":"w4","address":"test"}`, 400)
	for _, path := range []string{"/deposits", "/withdrawals", "/transfers", fmt.Sprintf("/withdraw/%d", wid), fmt.Sprintf("/deposit/%d", id)} {
		call(userToken, "GET", "/accounts"+path, "", 200)
	}
	result := call(userToken, "GET", "/accounts/overview", "", 200)
	if !strings.Contains(string(result), `"USDT":"75"`) {
		t.Fatal(string(result))
	}
	mid := fmt.Sprint(member.ID)
	for path, key := range map[string]string{"/members?q=" + name: "members", "/deposits?status=completed&member_id=" + mid: "deposits", "/withdrawals?status=rejected&member_id=" + mid: "withdrawals", "/transfers?asset=USDT&member_id=" + mid: "transfers", "/transactions?member_id=" + mid + "&tx_type=withdraw": "transactions", "/logs?action=fund.reject&admin_id=" + fmt.Sprint(reviewer.ID): "logs"} {
		var data map[string]json.RawMessage
		check(json.Unmarshal(call(token, "GET", "/admin"+path, "", 200), &data))
		if string(data["total"]) != "1" || len(data[key]) < 3 {
			t.Fatal(path, string(data["total"]))
		}
	}
	call(token, "GET", "/admin/members/"+mid, "", 200)
	call(token, "GET", "/admin/members/"+mid+"/accounts", "", 200)
	check(json.Unmarshal(call(token, "GET", "/admin/dashboard", "", 200), &dashboard))
	if len(dashboard.Today) < 2 {
		t.Fatal(dashboard)
	}
	check(tx.Model(&reviewer).Update("enabled", false).Error)
	call(token, "GET", "/admin/members", "", 401)
	login(password, 401)
	check(tx.Model(&reviewer).Update("enabled", true).Error)
	token = login(password, 200)
	call(token, "POST", "/admin/logout", "", 200)
	call(token, "GET", "/admin/me", "", 401)
	token = login(password, 200)
	next := uuid.NewString()
	call(token, "POST", "/admin/password", fmt.Sprintf(`{"current_password":%q,"new_password":%q}`, password, next), 200)
	call(token, "GET", "/admin/dashboard", "", 401)
	login(password, 401)
	login(next, 200)
}
