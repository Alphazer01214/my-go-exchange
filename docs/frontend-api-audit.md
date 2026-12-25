# 前端接入前的后端检查

> 本文保留实施前的检查结果。Phase 1、Phase 2 的当前服务入口、请求约定和验证步骤见 [模拟现货 API 联调指南](simulation-api.md)。

首版范围为 Binance 现货模拟交易，默认品种 `BTC/USDT`。本文基于当前工作区，包括未提交文件。[模拟交易设计](simulation.md) 是设计稿。当前行情采集在 simulation，买一卖一执行在 matching，单边记账在 settlement。

**结论**　可以启动行情页、订单表单和资产页的界面开发。行情 HTTP 具备接入条件，但本地没有快照。登录、模拟资金、下单和撤单尚不能从浏览器完成。下文标为「未挂载」的地址仅用于准备类型和模拟数据。

## 1. 服务与运行验证

| 入口 | 默认端口 | 真实路由和用途 |
|---|---:|---|
| [market](../cmd/market/main.go) | 6004 | 行情 HTTP、WebSocket、健康检查 |
| [matching](../cmd/matching/main.go) | 6005 | 仅健康检查，Kafka 撮合消费者 |
| [social](../cmd/social/main.go) | 6006 | 社区 HTTP、健康检查 |
| [settlement](../cmd/settlement/main.go) | 6007 | 仅健康检查，Kafka 结算消费者 |
| [simulation](../cmd/simulation/main.go) | 无 | Binance 公共行情采集，无 HTTP |
| [member](../cmd/member/main.go) | 无 | main 为空，直接退出 |
| account、exchange_api | 无 | 只有内部包，没有命令入口挂载路由 |

检查时本机 6004–6007 没有监听。现有四个 HTTP 服务的 `GET /health` 只返回静态状态，不能证明数据库、消费者和行情就绪。前端项目 [Vite 配置](../exchange-web/vite.config.ts) 没有代理规则，开发时应区分行情和社区两个地址，暂不为未挂载接口假设端口。

按 [项目配置](../config/config.yaml) 实测 PostgreSQL 5432 连接、Redis 9876 PING、MongoDB 27017 Ping、Kafka 9092 元数据读取均成功。在当前数据库连接可见范围内，没有找到成员、账户、品种、订单、成交明细及社区核心表。Kafka 元数据未见 `quote`、`external_market`、`place_order`、`cancel_order`、`execute_simulation`、`simulation_order_update`。先确认连接目标和权限，再核对 [初始化脚本](../sql/init.sql)、[已有订单表迁移](../sql/simulation_settlement.sql) 和 [社区脚本](../sql/social.sql)。社区表依赖成员表。

用 Go httptest 挂载实际 Gin 路由，连接上述本地依赖，未启动消费者。以下为进程内请求结果，不代表已有常驻服务。

| 请求 | 观察结果 |
|---|---|
| GET /health | HTTP 200，code 0 |
| GET /api/v1/market/ticker、plate，symbol=BTC%2FUSDT | 均 HTTP 404，空响应体 |
| GET /api/v1/market/trades、kline，同品种，limit=1 | 均 HTTP 200，返回空数组 |
| GET /api/v1/market/ws，未带凭证 | HTTP 200，code 0，message 为 auth failed in market websocket，没有升级连接 |
| GET /api/v1/posts?size=1 | HTTP 200，code 500 |
| GET /api/v1/favorites，未带凭证 | HTTP 200，code 401 |

`go test -count=1 ./...` 和 `go vet ./...` 通过。测试通过不代表各服务已联调。会员、账户、交易 API 和行情 HTTP 包缺少常规测试。此次没有运行需要专用空库的社区集成测试，没有向 Kafka 发送消息，也没有执行数据库初始化或业务写入。

## 2. 优先解决的问题

| 优先级 | 证据及影响 | 建议验收条件 |
|---|---|---|
| P0 | [会员入口](../cmd/member/main.go) 为空，账户和交易均未挂载。[注册](../internal/member/api.go) 使用 ShouldBindJSON(req)，缺少指针。[成员模型](../internal/entity/members.go) 未映射 members.member 和 members.member_login_log，SQL 也缺 public_orders。 | 新库完成注册、再登录、取得可用令牌，并能访问本人账户。 |
| P0 | [登录签发](../internal/member/service.go) 把 access_ms 乘毫秒，配置 3600 对应 3.6 秒；没有刷新路由。[账户处理器](../internal/account/api.go) 在中间件验签后又把带 Bearer 前缀的整段请求头交给解析器，且多个失败分支返回 code 0。 | 统一有效期单位，复用中间件身份。有效凭证能查账户，过期明确返回未登录。 |
| P0 | [账户服务](../internal/account/service.go) 新建余额为零，未提供幂等模拟初始资金。通用 deposit 接受调用方选择账户环境和金额，链上提现函数仍为空实现。[账户流水模型](../internal/entity/accounts.go) 的 balance、message、status 不在初始化表中，withdrawal 表也未见。 | 仅挂载模拟所需操作，服务端固定模拟环境，首领资金只入账一次。不要直接开放通用充值、提现。 |
| P0 | [订单查询](../internal/exchange_api/service.go) 未按 is_simulation 隔离。history 读取外部 member_id，查询未使用 visitorID 校验查看权限。下单缺省 is_sim 为 false，撤单只按会员和订单号定位。 | 模拟入口强制模拟现货，查询及撤单限制为本人、本环境；公开订单单独定义授权和字段。 |
| P0 | [下单服务](../internal/exchange_api/service.go) 可以创建模拟永续单并冻结资金，[撮合服务](../internal/matching/service.go) 只给现货创建 QuoteEngine。 | 在冻结前拒绝不支持的交易模式及未接入的品种，首版只开放 BTC/USDT 现货限价。 |
| P0 | [WebSocket](../internal/market/websocket.go) 在升级前只读 Authorization，浏览器[原生 WebSocket 构造器](https://developer.mozilla.org/en-US/docs/Web/API/WebSocket/WebSocket) 仅接受 URL 和子协议。公开行情订阅也被此限制。 | 浏览器可订阅公开行情，私有订单使用单独认证或短时一次性票据。未授权连接不能订阅他人的 order 主题。 |
| P1 | 下单数据库事务提交后才发布 Kafka，client_id 仅落库，未见幂等约束。发送失败可能已冻结，重复请求可能重复建单。 | 同会员、环境、客户端请求号重复提交只产生一笔订单，发布中断可补发。前端暂不自动重试写请求。 |
| P1 | 下单检查价格刻度和最小最大量，未对齐 AmountStep。[撮合按步长向下取整](../internal/matching/simulation_match.go)，不足一步的尾量可能一直挂着。 | 明确买入预算换算、数量步长及余款返还规则，提供可交易品种和精度接口。 |
| P1 | [结算](../internal/settlement/simulation.go) 写入 TradeDetail 并发布订单快照，但无本人成交明细、单笔订单查询或余额推送。公开 trades 不能用作个人成交记录。 | 可重查订单、成交和资产，断线后能恢复一致状态。 |
| P1 | [社区帖子](../internal/entity/social.go) 含 visibility，[建表脚本](../sql/social.sql) 缺该列，[公开查询](../internal/social/post.go) 只按 status 过滤。 | 统一表结构和可见性约束，首版不展示私密发布选项。 |

## 3. 行情页接口

基址 `http://localhost:6004/api/v1/market`。以下 HTTP 都是 GET，无需鉴权。使用 URLSearchParams 传入原始 `BTC/USDT`，编码后为 `BTC%2FUSDT`。初始化脚本中的 `BTCUSDT` 是永续合约。

| 相对路径 | 参数 | 成功响应 |
|---|---|---|
| /ticker | symbol | 对象，open、close、high、low、volume、turnover、change、update_at。change 为绝对价差。 |
| /plate | symbol | 对象，bid 和 ask 各含 symbol、side、timestamp、items。每档 price 和 amount 为十进制字符串。 |
| /trades | symbol、limit | 公开成交数组，trade_id、symbol、timestamp、price、amount、turnover。 |
| /kline | symbol、period、limit | K 线数组，仅 1m，时间字段 open_at。 |

历史查询默认 100 条，范围 1–500，按时间倒序返回。图表按时间升序绘制，按 open_at 替换未收盘的同一根 K 线。HTTP 行情直接返回对象或数组；400、404、503 可为空响应体。空盘口或行情缺失时不要用零价替代。缓存没有新鲜度保证，应检查时间戳。

WS 地址 `ws://localhost:6004/api/v1/market/ws`。当前握手限制见 P0。成功后发送如下订阅，将 op 换成 unsubscribe 取消。

```json
{"op":"subscribe","args":["ticker:BTC/USDT","plate:BTC/USDT","trade:BTC/USDT","kline:BTC/USDT:1m"]}
```

推送结构为 `{topic,data}`。私有订单主题为 `order:<会员ID>`。公开逐笔 WS 时间字段是 created_at，HTTP 是 timestamp。WS 成交和 K 线价格数量使用 decimal 字符串，HTTP 历史数据及 Ticker 多为 JSON 数字。建议转换到统一的展示模型，交易输入始终保留十进制字符串。重连后补拉 HTTP，成交按 trade_id 去重，委托按 order_id 合并。

## 4. 用户、资产和交易接口草案

**下列路由均未挂载。** 处理器通常使用 `{code,message,data}`，业务失败也可能 HTTP 200。鉴权约定为 `Authorization: Bearer <token>`，不要只判断 HTTP 状态。已有的 code 0 错误分支需后端先修正。

| 方法和路径 | 参数与注意事项 |
|---|---|
| POST /member/register | username、email、password。预期返回 data.member 和 data.token。 |
| POST /member/login | account 可填用户名或邮箱，另传 password。 |
| GET /accounts | is_sim=true，可选 asset。无 asset 时 data 为 accounts 和 total，有 asset 时为单个账户。 |
| GET /accounts/transactions、/accounts/withdrawals | is_sim、symbol、page、size。显式传分页参数；流水非逐笔成交。 |
| POST /accounts/create | asset、is_sim。仅创建零余额账户。 |
| POST /accounts/deposit、/accounts/withdraw、/accounts/withdraw_chain | 已声明，排除出模拟交易首版。 |
| POST /exchange/order/place/spot | 请求示例见下。成功表示已受理，不能当作已成交。 |
| POST /exchange/order/cancel | order_id、client_id。status=ok 表示已提交撤单，等结算确认。 |
| GET /exchange/order/open、/exchange/order/cancelled | 可选 symbol，当前未区分模拟与正式。 |
| GET /exchange/order/history | member_id 必填，symbol 可选，page 默认 1，size 默认 20、上限 100。处理器仍要求 token，结果为 orders 和 total，未限定终态。 |
| POST /exchange/order/place/perpetual | 已声明，不支持模拟永续结算。 |

下单请求样例（当前 DTO）

```json
{"symbol":"BTC/USDT","order_side":"buy","order_type":"limit","price":"100000","amount":"100","is_sim":true,"client_id":12345}
```

买入 amount 为 USDT 金额，上例对应 0.001 BTC，手续费另预留。卖出 amount 为 BTC 数量。请求用 is_sim，订单和账户返回 is_simulation。当前前端只应展示限价模式。订单状态为 new、partial、filled、cancelled，已成交量可由 base_amount 减 remain_amount 得到。订单时间为毫秒，当前会员注册时间为秒。

## 5. 社区接口

基址 `http://localhost:6006/api/v1`。使用业务响应封装。列表 page 默认 1、size 默认 20。以下为[已注册路由](../internal/social/api.go)，实际数据依赖社区表和会员身份。

| 权限 | 方法与路径 | 说明 |
|---|---|---|
| 公开 | GET /posts、/posts/:id | 列表可按 symbol 过滤，详情会增加浏览数。 |
| 公开 | GET /posts/:id/comments、/comments/:id/replies | 评论 sort=time 或 hot。 |
| user | POST /posts、/posts/:id/comments | 帖子含 title、symbol、content、visibility，评论含 content 及回复关系。 |
| user | PUT /posts/:id/like、/posts/:id/favorite、/comments/:id/like | 请求体含 enabled 布尔值。 |
| user | GET /favorites、/notifications；PUT /notifications/:id/read | 收藏、通知与已读。 |
| user | GET 或 POST /messages/:id；PUT /messages/:id/read | 列表与发送按对方会员 ID，发送体含 content。 |

## 6. 联调验收顺序

1. 确认数据库及表结构，启动行情链路。验证盘口、逐笔、Ticker、K 线均有新数据，同一根 K 线不会重复累加。
2. 挂载身份和模拟交易路由，测试两名用户的账户隔离、初始资金只发放一次及有效期。
3. 用浏览器验证公开行情订阅和本人订单订阅。重连后获取最新订单与余额快照。
4. 完成限价买入、部分成交、撤余单、卖出，核对手续费、可用余额和冻结余额。再验证重复提交与发布失败恢复。
5. 单独验证社区建表、公开阅读和登录互动，再扩展消息页。
