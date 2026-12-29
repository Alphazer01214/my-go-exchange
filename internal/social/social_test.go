package social

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/platform/auth"
	"my-go-exchange/internal/platform/config"
	"my-go-exchange/internal/platform/httpx"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func router(db *gorm.DB) *gin.Engine {
	cfg := &config.Config{}
	cfg.JWTConfig.Secret = "test"
	r := gin.New()
	NewApi(cfg, NewService(db)).RegisterRoutes(r)
	return r
}

func call(t *testing.T, r *gin.Engine, user int64, method, path, body string, code int) string {
	t.Helper()
	req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
	if user != 0 {
		token, err := auth.GenerateToken("test", user, constant.RoleUser, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var result httpx.Result
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Code != code {
		t.Fatalf("%s %s: %s", method, path, w.Body.String())
	}
	return w.Body.String()
}

func TestValidation(t *testing.T) {
	r := router(nil)
	call(t, r, 0, "POST", "/posts", "{}", 401)
	call(t, r, 1, "POST", "/posts", `{"title":" ","content":"hello"}`, 400)
	call(t, r, 0, "GET", "/posts/0", "", 400)
	call(t, r, 1, "PUT", "/posts/1/like", "{}", 400)
	call(t, r, 0, "GET", "/posts/1/comments?sort=invalid", "", 400)
}

func TestSocialPostgres(t *testing.T) {
	dsn := os.Getenv("SOCIAL_TEST_DSN")
	if dsn == "" {
		t.Skip("set SOCIAL_TEST_DSN to an empty PostgreSQL database")
	}
	db, err := gorm.Open(postgres.Open(dsn))
	if err != nil {
		t.Fatal(err)
	}
	tx := db.Begin()
	defer tx.Rollback()
	migration, err := os.ReadFile("../../sql/social.sql")
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Exec("CREATE SCHEMA members; CREATE TABLE members.member(id bigint primary key); INSERT INTO members.member VALUES (1),(2),(3);" + string(migration)).Error; err != nil {
		t.Fatal(err)
	}
	r := router(tx)
	check := func(body string, parts ...string) {
		t.Helper()
		for _, part := range parts {
			if !strings.Contains(body, part) {
				t.Fatalf("missing %s in %s", part, body)
			}
		}
	}
	post := `{"title":"hello","content":"world","symbol":"BTC","ip":"spoof"}`
	call(t, r, 99, "POST", "/posts", post, 404)
	if strings.Contains(call(t, r, 1, "POST", "/posts", post, 0), `"ip"`) {
		t.Fatal("IP leaked")
	}
	call(t, r, 2, "POST", "/posts", post, 0)
	call(t, r, 2, "POST", "/posts/1/comments", `{"content":"first"}`, 0)
	call(t, r, 1, "POST", "/posts/2/comments", `{"parent_id":1,"content":"invalid"}`, 404)
	call(t, r, 1, "POST", "/posts/1/comments", `{"parent_id":1,"content":"reply"}`, 0)
	check(call(t, r, 3, "POST", "/posts/1/comments", `{"parent_id":2,"reply_to":2,"content":"nested"}`, 0), `"root_id":1`, `"reply_to":1`)
	call(t, r, 1, "POST", "/posts/1/comments", `{"content":"second"}`, 0)
	for _, path := range []string{"/posts/1/like", "/posts/1/favorite", "/comments/1/like"} {
		for range 2 {
			call(t, r, 2, "PUT", path, `{"enabled":true}`, 0)
		}
	}
	check(call(t, r, 0, "GET", "/posts/1", "", 0), `"comment_count":4`, `"like_count":1`, `"favorite_count":1`, `"view_count":1`)
	check(call(t, r, 2, "GET", "/favorites", "", 0), "hello")
	check(call(t, r, 0, "GET", "/posts/1/comments?sort=hot&size=1", "", 0), "first", `"reply_count":2`, `"like_count":1`)
	check(call(t, r, 0, "GET", "/posts/1/comments?size=1", "", 0), "second")
	check(call(t, r, 0, "GET", "/comments/1/replies?page=2&size=1", "", 0), "nested")
	for range 2 {
		call(t, r, 2, "PUT", "/posts/1/like", `{"enabled":false}`, 0)
	}
	check(call(t, r, 0, "GET", "/posts/1", "", 0), `"like_count":0`)
	call(t, r, 2, "PUT", "/notifications/1/read", "", 404)
	call(t, r, 1, "PUT", "/notifications/1/read", "", 0)
	check(call(t, r, 1, "GET", "/notifications", "", 0), `"is_read":true`)
	call(t, r, 1, "POST", "/messages/2", `{"content":"private"}`, 0)
	check(call(t, r, 3, "GET", "/messages/2", "", 0), `"data":[]`)
	call(t, r, 1, "PUT", "/messages/1/read", "", 404)
	call(t, r, 2, "PUT", "/messages/1/read", "", 0)
	check(call(t, r, 2, "GET", "/messages/1", "", 0), `"is_read":true`, "private")
	if err := tx.Exec("UPDATE social.post SET status='private' WHERE id=1").Error; err != nil {
		t.Fatal(err)
	}
	call(t, r, 0, "GET", "/posts/1", "", 404)
	check(call(t, r, 0, "GET", "/comments/1/replies", "", 0), `"data":[]`)
}
