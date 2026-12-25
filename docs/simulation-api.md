# 模拟现货 API 联调指南

当前支持 Binance 现货限价单。项目内的交易品种是 `BTC/USDT`，`BTCUSDT` 在初始化数据里是永续合约。模拟服务不会向 Binance 发单。

## 本机启动

在仓库根目录打开 PowerShell。每个服务所在的终端都要先运行 `./scripts/dev-db.ps1`，让进程继承相同的 PostgreSQL 配置和 JWT 密钥。脚本默认使用本机 PostgreSQL 18 的 `D:\Code\PostgreSQL\bin`，其他安装目录可用 `-PgBin` 指定。

```powershell
./scripts/dev-db.ps1
go run ./cmd/member
```

脚本在 `%LOCALAPPDATA%\my-go-exchange\postgres-55432` 初始化独立开发实例和随机凭证，仅监听 127.0.0.1。脚本会重复检查并应用本项目 SQL，保留之前创建的用户和订单。仅用于本机开发。停库可执行 `./scripts/dev-db.ps1 -Stop`。未执行脚本的终端默认沿用原 YAML 配置，可能连接到其他业务库。勿将开发凭证提交到仓库。

| 服务 | 启动命令 | 端口 |
|---|---|---|
| 会员 | go run ./cmd/member | 6001 |
| 账户 | go run ./cmd/account | 6002 |
| 交易 | go run ./cmd/exchange_api | 6003 |
| 行情 | go run ./cmd/market | 6004 |
| 撮合 | go run ./cmd/matching | 6005 |
| 结算 | go run ./cmd/settlement | 6007 |
| 采集 | go run ./cmd/simulation | 无 HTTP |

前三个服务可独立做注册、资产和订单受理测试。完整成交需要启动表中的所有服务，确保 Kafka、MongoDB、Redis 按 config/config.yaml 就绪。脚本只隔离 PostgreSQL 和 JWT 配置。Kafka 主题、消费者组、Redis 和 MongoDB 仍使用原配置，请勿与其他交易环境共用。HTTP 服务提供 GET /health，表示进程可响应。

## 请求约定

所有路径均相对 `http://localhost:<端口>/api/v1`。会员、账户和交易也兼容不带 `/api/v1` 的旧路径。JSON 请求发送 Content-Type: application/json。除注册、登录、令牌刷新、注销和公开市场数据以外，需要 `Authorization: Bearer <token>`。服务通过 JWT 确定会员身份。客户端无需传 member_id 或环境标志。

会员、账户、交易成功返回 HTTP 200 及 `{"code":0,"message":"success","data":...}`，公开行情成功直接返回数据。错误 HTTP 状态与业务 code 一致，例如 400 参数错误或余额不足、401 身份无效、403 禁止访问、404 记录不存在、409 请求号冲突、500/503 服务异常。

### 6001 会员

| 方法和路径 | 请求 | data |
|---|---|---|
| POST /member/register | username、email、password | member、token、refresh_token、expires_in_ms |
| POST /member/login | account（用户名或邮箱）、password | 同上 |
| GET /member/me | 无 | 当前用户 |
| POST /member/refresh | refresh_token | token、refresh_token、expires_in_ms |
| POST /member/logout | refresh_token | null |

访问令牌默认 1 小时，刷新令牌默认 7 天。刷新时旧刷新令牌被原子消费，只保留最新的一对令牌。注销撤销指定刷新令牌，已签发的访问令牌在过期前仍有效，客户端应清除本地状态。

### 6002 模拟现货账户

| 方法和路径 | 说明 |
|---|---|
| POST /accounts/simulation/init | 无需传金额。按 simulation.initial_usdt 发放首次资金，默认 100000 USDT，重复调用返回当前账户，不重置余额。 |
| GET /accounts | 返回 accounts 和 total。加 ?asset=USDT 时返回单个账户。 |
| GET /accounts/transactions | 可选 asset、page、size，返回 transactions 和 total。 |

资产金额为十进制字符串。balance 为总额，available 为可用，frozen 为冻结。成交产生两条资产流水，amount 是含手续费的实际有符号变化，不再减一次 fee。流水 message 关联 trade_id。模拟入口不提供通用充值、提币和正式资产操作。

### 6004 交易规则与公开行情

`GET /market/instruments?type=spot` 返回同时满足已启用、允许交易、已配置行情源的现货品种数组。支持可选 symbol。使用 price_tick、amount_step、min_volume、max_volume、buy_fee_rate、sell_fee_rate。公开 ticker、plate、trades、kline 仍使用原有路径，详见[行情接口](frontend-api-audit.md#3-行情页接口)。公开 trades 与个人成交含义不同。

### 6004 行情与订单 WebSocket

连接 `/api/v1/market/ws`。浏览器使用同源代理，允许匿名连接并订阅公开行情。浏览器 Origin 的主机及端口须匹配 Host。非浏览器客户端仍可在握手时使用 Bearer 鉴权。不要在 URL 中传令牌。

按需分开发送以下 JSON 帧。每次订阅整批成功返回 `subscribed` 与 args，非法或越权主题整批拒绝并返回 `denied`。每个连接最多订阅 32 个主题。

```json
{"op":"subscribe","args":["ticker:BTC/USDT","plate:BTC/USDT","trade:BTC/USDT","kline:BTC/USDT:1m"]}
```

需要个人订单时，在匿名连接中发送以下帧，token 使用登录或刷新得到的访问令牌。

```json
{"op":"auth","token":"<access_token>"}
```

收到 `authenticated` 后发送以下帧，将 42 替换成本人的会员 ID。鉴权失败返回 `unauthorized`。同一连接不能切换身份，令牌过期后服务端断开连接。

```json
{"op":"subscribe","args":["order:42"]}
```

事件帧包含 topic 和 data。order 推送已受理的模拟委托以及结算后的订单快照。撤单请求本身不代表撤销完成。不同 Kafka 主题可能乱序或重复，客户端应以订单号合并，避免用延迟到达的 new 覆盖终态。余额、个人成交及历史分页通过 HTTP 校准。公开逐笔推送用 created_at，HTTP 用 timestamp，时间均为毫秒。

取消订阅使用 `unsubscribe` 和相同的 args。应用层 `{"op":"ping"}` 返回 `{"op":"pong"}`。服务端每 20 秒发送 WebSocket Ping 控制帧，45 秒未收到 Pong 即断开。重连后重新鉴权、订阅并补拉 HTTP 快照。

### 6003 模拟订单及个人成交

| 方法和路径 | 请求及结果 |
|---|---|
| POST /exchange/order/place/spot | 返回受理的订单。client_id 为每名用户唯一的正整数，最大 9007199254740991。 |
| POST /exchange/order/cancel | 传 order_id。返回 status=ok 代表已受理。 |
| POST /exchange/order/cancel-all | 传 symbol，返回 order_ids 和 count，仅处理当前用户此品种的活动模拟现货单。 |
| GET /exchange/order/open | 可选 symbol，返回 new 和 partial 数组。 |
| GET /exchange/order/cancelled | 可选 symbol，返回已撤订单数组。 |
| GET /exchange/order/history | 可选 symbol、page、size，返回 orders 和 total，包括活动订单。 |
| GET /exchange/order/:order_id | 单笔本人模拟订单。 |
| GET /exchange/trades | 本人成交，支持 symbol、page、size，返回 trades 和 total。 |
| GET /exchange/order/:order_id/trades | 指定订单的成交，支持 page、size。 |

分页默认 page=1、size=20，size 上限 100。下单示例：

```json
{"symbol":"BTC/USDT","order_side":"buy","order_type":"limit","price":"100000","amount":"1000","client_id":12345}
```

买单 amount 是 USDT 预算，手续费另行预留，换算的 BTC 数量向下对齐步长。卖单 amount 是 BTC 数量，必须符合数量步长。price 和 amount 使用十进制字符串。请求默认模拟，显式指定 is_sim=false 会被拒绝。市价单和永续单不开放。

相同 client_id 与相同订单参数重试返回已有订单，换参数返回 409。下单冻结、订单和发送任务一起提交。交易服务后台将发送任务交给 Kafka，失败后重试。返回成功只代表受理，需查询单笔状态及资产确认最终结果。撤单与成交可能有先后竞争，最终状态以结算为准。消息为至少一次投递，执行端按订单和序号去重。

## 验证

```powershell
./scripts/dev-db.ps1
$env:EXCHANGE_API_TEST = "1"
go test -count=1 ./...
go test -race -count=1 ./internal/exchange_api ./internal/settlement
go vet ./...
```

PostgreSQL 联调测试在事务中回滚业务行。并发测试仅在本机开发实例内创建并清理专用随机测试库。测试使用内存消息发布器，不会向本机 Kafka 发送测试订单。
