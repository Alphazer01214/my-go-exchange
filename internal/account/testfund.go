package account

import (
	"crypto/subtle"
	"errors"
	"net"
	"os"
	"regexp"
	"time"

	"my-go-exchange/internal/constant"
	"my-go-exchange/internal/entity"
	"my-go-exchange/internal/platform/httpx"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var botName = regexp.MustCompile(`^tradebot([0-9]{4})$`)
var errNotBot = errors.New("not a local test account")

func (a *Api) registerTestFund(g *gin.RouterGroup) {
	key := os.Getenv("EXCHANGE_TEST_FUND_KEY")
	host := a.cfg.PostgresConfig.Host
	if len(key) < 32 || os.Getenv("EXCHANGE_INTERNAL_TRADING") != "1" || os.Getenv("EXCHANGE_TEST_FUND") != "1" || (host != "localhost" && !net.ParseIP(host).IsLoopback()) {
		return
	}
	g.POST("/test/fund", func(c *gin.Context) {
		ip, _, _ := net.SplitHostPort(c.Request.RemoteAddr)
		if !net.ParseIP(ip).IsLoopback() || c.GetBool(constant.ContextSimulation) || subtle.ConstantTimeCompare([]byte(key), []byte(c.GetHeader("X-Test-Fund-Key"))) != 1 {
			httpx.Fail(c, 403, "local test authorization required")
			return
		}
		id := c.GetInt64(constant.ContextUserID)
		err := a.service.db.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error { return fundBot(tx, id) })
		if errors.Is(err, errNotBot) {
			httpx.Fail(c, 403, err.Error())
			return
		}
		if err != nil {
			httpx.Fail(c, 500, "test funding failed")
			return
		}
		httpx.Success(c, gin.H{"member_id": id})
	})
}

// Serialize repeat requests on the member row. A grant never resets an existing balance.
func fundBot(tx *gorm.DB, id int64) error {
	var m entity.Member
	lock := clause.Locking{Strength: "UPDATE"}
	if err := tx.Clauses(lock).First(&m, id).Error; err != nil {
		return err
	}
	if !botName.MatchString(m.Username) || m.Username < "tradebot0001" || m.Username > "tradebot1000" || m.Email != m.Username+"@example.test" {
		return errNotBot
	}
	now := time.Now().UnixMilli()
	for _, g := range []struct {
		kind, asset string
		value       int64
	}{
		{"spot", "USDT", 100000000}, {"spot", "ETH", 30000}, {"spot", "SOL", 500000}, {"spot", "BTC", 1000}, {"contract", "USDT", 100000000},
	} {
		a := entity.Account{MemberID: id, Type: g.kind, Asset: g.asset, Enable: true, CreatedAt: now, UpdatedAt: now}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&a).Error; err != nil {
			return err
		}
		if err := tx.Clauses(lock).Where("member_id=? AND type=? AND asset=? AND NOT is_simulation", id, g.kind, g.asset).First(&a).Error; err != nil {
			return err
		}
		amount := decimal.NewFromInt(g.value)
		entry := entity.Transaction{AccountID: a.ID, MemberID: id, Asset: g.asset, Amount: amount, Balance: a.Balance.Add(amount), TxType: "test_grant", Status: constant.TxStatusCompleted, CreatedAt: now}
		res := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "account_id"}}, TargetWhere: clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "tx_type='test_grant'"}}}, DoNothing: true}).Create(&entry)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			continue
		}
		if err := tx.Model(&a).Updates(map[string]any{"balance": entry.Balance, "available": a.Available.Add(amount), "updated_at": now}).Error; err != nil {
			return err
		}
	}
	return nil
}
