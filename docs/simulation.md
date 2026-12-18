# 模拟交易设计

建议保留一套账户、订单、持仓和下单接口。在 `exchange_api` 锁定资金账户后按 `Account.IsSimulation` 分流。正式单继续进 `matching`，模拟单由 `simulation` 按外部买一、卖一成交。两条链路都经过 `settlement` 记账，由 `market` 推送结果。

**模拟成交只有一张本地订单。** 外部市场提供价格和可成交量。模拟单之间不互撮，不进入正式订单簿，不向 Binance 或 Nasdaq 发单。用户的模拟成交只更新自己的订单、资产和持仓，不改变任何公开市场的价格或成交量。

首版建议先打通 Binance 现货限价单，再分别接入美股和永续。以下把“同品种的模拟用户共享一档数量”和“美股按美元现金、整股交易”作为可调整的产品选择。共享数量让多笔订单有统一的分配顺序，代价是其他模拟用户会影响个人成交结果。若目标是独立练习，可在额度键和排队范围中加入 `member_id`，同一会员拆单仍共用额度。

## 1. 数据流

```mermaid
flowchart LR
    API["exchange_api<br/>鉴权、校验、冻结、建单"] -->|正式账户| Live["matching<br/>站内订单簿"]
    Live -->|trade 双边成交| Settle["settlement<br/>锁单、记账、更新持仓"]
    API -->|sim.command 下单与撤单| Sim["simulation<br/>挂单队列与一档撮合"]
    Feed["Binance / Nasdaq<br/>行情适配与校验"] -->|完整一档快照与交易状态| Sim
    Sim -->|sim.execution 单边成交与撤单确认| Settle
    Settle -->|sim.order.updated 已结算结果| Market["market<br/>Redis 与 WebSocket"]
    Feed -->|md.bbo / md.trade| Market
    Live -->|plate / trade| Market
```

| 输入 | 谁处理 | 结果 |
| --- | --- | --- |
| 正式 `place_order`、`cancel_order` | 现有 `matching` | 只接受正式账户的订单，启动恢复也要过滤 |
| `sim.command`，键为内部品种 | `simulation` | `place` 和 `cancel` 进入同一分区，按订单 ID 读取已提交状态 |
| 行情适配器的本地输出 | `simulation` | 按品种与订单命令串行处理，独立转发外部行情给 `market` |
| `sim.execution`，键为内部品种 | `settlement` 的独立消费组 | 同品种按撮合顺序投递和处理，保证同一仓位多张订单的先后关系。订单内用序号校验 `fill` 和 `cancel` |
| `sim.order.updated`，键为订单 ID | `market` | 只推送结算已提交的私有状态，客户端按版本去重 |
| `md.bbo`、`md.trade`，键含行情源和品种 | `market` | 外部盘口来自报价，外部成交、成交量和 K 线来自行情商的成交数据 |

首版让行情适配器和模拟撮合运行在同一个 `cmd/simulation` 进程。每个内部品种只有一个写入者。撮合直接接收完整报价，避免把前端限频、Redis 缓存延迟或 Kafka 历史行情带入成交决策。行情展示可合并更新，撮合输入不能静默丢弃。队列积压超出新鲜度限制时暂停该品种并重新同步。

## 2. 账户是交易环境的唯一依据

沿用 [Account](../internal/entity/accounts.go) 和 [Order、Position](../internal/entity/exchange.go)。`account_id` 表示具体的资金账户，每个账户只对应一种资产。账户的会员、资产、类型和模拟标志建好后不可改。禁止把正式账户切换成模拟账户。

| 交易 | `Order.AccountID` 指向 | 成交时使用的另一账户 |
| --- | --- | --- |
| 现货买 BTC/USDT | 下单冻结的 USDT 现货账户 | 同会员、同环境的 BTC 现货账户 |
| 现货卖 BTC/USDT | 下单冻结的 BTC 现货账户 | 同会员、同环境的 USDT 现货账户 |
| 现金买卖 AAPL/USD | 买入用 USD，卖出用 AAPL | 同样按现货规则处理，美元和 USDT 分账 |
| USDT 本位永续 | 结算资产 USDT 的合约账户 | `Position` 仍按 `(account_id, symbol, position_side)` 定位 |

- 给[两个下单请求](../internal/exchange_api/dto.go) 增加必填的 `account_id`，会员取自登录态。按 ID 锁账户并校验归属、启用状态、预期资产、`spot/contract` 类型及品种交易权限。账户、资产或行情源不匹配时拒绝，不能回退到另一套账户。若需兼容旧客户端，保留明确只支持正式账户的旧版本入口。
- 将 [LockAccount、Freeze 等](../internal/account/account.go) 改为按 ID 锁定并复用同一套金额操作。收款账户按 `(member_id, type, is_simulation, asset)` 查找，下单时确保已开通。多账户按 ID 升序加锁。避免先按 ID 确认、随后又按会员和资产重新 `First`。
- 所有充提、链上回调和划转都要校验环境。模拟初始资金单独发放并按发放批次幂等，禁止模拟资金提现或跨环境划转。
- 撤单从 `order_id + 登录会员` 取原单，再由原账户分流。资产、流水、挂单、历史和持仓按授权账户范围查询。查整个模拟账户组合时要覆盖该会员的所有模拟资产账户，单查 USDT 会漏掉卖 BTC 的单。[ListHistory](../internal/exchange_api/service.go) 目前未使用 `visitorID`，建议默认只允许本人，公开分享另行授权。
- `Order` 和 `Position` 已声明 `IsSimulation`，保持结构体不动。按现有数据库映射补列，从关联账户回填，建单和建仓时由服务端复制。它们只用于兼容展示，路由、恢复、结算、鉴权都查账户。标志矛盾时隔离并告警。

### 数据库前置改动

[初始化 SQL](../sql/init.sql) 的账户唯一索引只有 `(member_id, asset)`，也缺少实体中的 `type`、`enable`、`is_simulation`。先对齐 [GORM 映射](../internal/platform/database/postgres.go) 与 SQL 使用的带 schema 的单数表名，例如 `accounts.account`、`exchange."order"`。对齐流水字段，给 `accounts.transaction` 增加 `account_id`。订单、持仓和流水补齐账户外键和按账户查询的索引。

先核对存量资金和挂单，确认旧账户归属，再建非空唯一键 `(member_id, type, is_simulation, asset)` 并替换旧索引。旧资产若混用了现货和合约，需核对冻结、保证金和持仓后拆分，不能复制两份余额。所有正式读写、重启恢复和充提路径升级完成后，才开放同会员同资产的模拟账户。

尤其要改 [matching.Start](../internal/matching/service.go) 的全量恢复。两个引擎都按下面的关联条件选择订单，正式用 `false`，模拟用 `true`。消费新订单时也复核，避免错误投递绕过隔离。

```sql
SELECT o.*
FROM exchange."order" AS o
JOIN accounts.account AS a ON a.id = o.account_id AND a.member_id = o.member_id
WHERE a.is_simulation = $1 AND o.status IN ('new', 'partial')
ORDER BY o.created_at, o.id;
```

模拟恢复还要按第 5 节核对已撮合、待结算的数量。正式结算入口也要校验两腿均属于正式账户。

## 3. 行情接入

每个内部品种只绑定一个可执行行情源。用配置显式映射，不能靠去掉斜杠猜测品种。[种子数据](../sql/init.sql) 中的 `BTC/USDT` 和 `BTCUSDT` 正好对应两种市场。建议在 [Config](../internal/platform/config/config.go) 中增加以下映射。正式下单和正式引擎启动只认正式交易许可，模拟下单必须命中已启用的映射，两个环境都遵守品种总开关。

```yaml
simulation:
  instruments:
    "BTC/USDT": {enabled: true, source: binance_spot, external_symbol: BTCUSDT, tif: GTC}
    "BTCUSDT":  {enabled: false, source: binance_usdm, external_symbol: BTCUSDT, tif: GTC}
    "AAPL/USD": {enabled: false, source: nasdaq_qbbo, external_symbol: AAPL, tif: DAY}
```

| 内部品种 | 外部市场和订阅 | 首版规则 |
| --- | --- | --- |
| `BTC/USDT`，spot | [Binance Spot](https://github.com/binance/binance-spot-api-docs/blob/master/web-socket-streams.md#individual-symbol-book-ticker-streams) 的 `btcusdt@bookTicker` | `b/B` 是买一价量，`a/A` 是卖一价量，`u` 是更新 ID。该消息没有交易所时间，用本地接收时刻检查新鲜度 |
| `BTCUSDT`，perpetual | [Binance USDⓈ-M](https://github.com/binance/binance-futures-connector-python/blob/main/binance/websocket/um_futures/websocket_client.py) 的 `btcusdt@bookTicker` 和 `btcusdt@markPrice` | 独立连接和缓存。盘口用于成交，标记价格用于盈亏和风险检查 |
| `AAPL/USD`，spot | [Nasdaq Basic 的 QBBO](https://www.nasdaq.com/products/data/equities/nasdaq-basic)，外部代码 `AAPL` | 假设目标是美股现金交易。新增 USD、AAPL 资产及仅模拟可交易的品种，整股、只卖持有量，数量按供应商规格换算为股 |

Nasdaq Basic 的 QBBO 表示 Nasdaq 市场的最优报价。若产品需要全美最优买卖价（NBBO），改选支持该口径的综合行情，例如核对 [Nasdaq Data Link 的 CQT](https://www.nasdaq.com/products/data/data-link/api) 订阅范围。接入前分别确认实时性、模拟撮合用途、展示与转发权限。延迟或仅有最新成交价的数据不能进入实时撮合。

美股首版限[常规交易时段](https://www.nasdaq.com/market-activity/stock-market-holiday-schedule)，按 `America/New_York` 和交易日历处理 09:30 至 16:00、节假日、提前收市和夏令时。停牌、集合竞价及状态未知时暂停，复牌后等新报价。收市按 DAY 撤余单，恢复时补做过期撤单。拆股等公司行动未处理时暂停相关品种。现金即时记账是模拟简化，不模拟证券交收周期。

### 适配器输出

现有 [Provider](../internal/simulation/provider.go) 只有启动和订阅，没有把行情交给下游的接口。建议首版用固定订阅集，把连接、心跳、重连、重订阅与协议解析放在各自的适配器内。

```go
type Provider interface {
    Run(ctx context.Context, subs []Subscription, emit func(FeedEvent) error) error
}
```

- `FeedEvent` 分为完整双边报价、交易状态、外部成交、标记价格。报价携带 `source, market, external_symbol, symbol, epoch, seq, source_at?, received_at, bid_px, bid_qty, ask_px, ask_qty`。价量用 `decimal.Decimal`，时间统一 UTC 毫秒。成交决策不读取浮点 ticker。
- 每次连接切换先作废旧连接，拒收旧连接数据。同一行情流按源协议去重、拒绝倒序。Binance 一档更新 ID 不要求逐一连续。断流、序列异常或无法确认状态时清空可用报价，重新同步后等完整新报价。重连本身不能刷新可用数量。
- 仅在交易状态正常、双边价量均为正、`bid < ask`、单位和价格精度有效、未超时的情况下撮合。锁盘、交叉盘或无效新报价立即使缓存失效。按品种配置最大报价年龄，使用接收时间并在有源时间时额外检查源延迟。心跳不续期。过期时挂单保留，可撤单，新单拒绝，等新报价后恢复。

## 4. 买一、卖一如何撮合

首版与 [exchange_api](../internal/exchange_api/service.go) 一致，只接限价单。加密资产默认持续有效至撤销，美股默认当日有效。API 可读带过期时间的行情状态做下单预检，模拟撮合在执行时必须用自己的实时快照复核。若预检后断流，已受理订单按挂单处理。

| 用户订单 | 可成交条件 | 成交价 | 可用数量 |
| --- | --- | --- | --- |
| 买入，包括开多、平空 | `limit >= ask` | 卖一价 | 卖一剩余量 |
| 卖出，包括开空、平多 | `limit <= bid` | 买一价 | 买一剩余量 |

1. 每个品种维护两条挂单队列，买单按价格从高到低，卖单从低到高，同价按撮合模块首次接单顺序排队。**新单到达和有效报价更新**都检查队首。挂在买一的买单，只有卖一降到限价以内才成交。最新成交价触及限价不会触发模拟成交。
2. 同一品种的模拟用户共享这一档可用量，买一和卖一分开计数。每次成交量为 `floorToStep(min(订单剩余量, 对手档可用量), amount_step)`。余量继续排队，不推算第二档。没有一整步数量时停止本侧撮合。
3. 对每一侧独立记录当前价格和已消耗量。首次报价或该侧换价，已消耗量归零。同价时 `可用量 = max(0, 最新展示量 - 该价格连续存在期间已消耗量)`。重复推送、只变另一侧、同价重连均不补量。该规则偏保守，同价撤挂换手可能漏成交，一档数据无法还原真实队列。
4. 撮合只扣模拟额度，前端始终展示外部原始盘口。若以后支持市价单，建议使用带保护价和资金上限的 IOC，只吃当前一档，撤销未成交部分。首版收到市价请求直接拒绝。

例如卖一为 `100 × 5`，先后到达两张限价 101、数量均为 3 的买单。第一张按 100 成交 3，第二张成交 2 后挂 1。买一变化或相同卖一重发都不能再成交。卖一变为 `100 × 6` 时才有新增的 1 可用。若卖一先变为 102，余单继续等待。

## 5. 跨进程一致性和重启

撮合完成到结算提交之间有时间差。此时 `Order.RemainAmount` 是已结算余量。重启直接用它挂单会重复成交。建议给模拟模块增加以下记录，保持订单、持仓结构不变。

| 记录 | 主要字段和约束 | 用途 |
| --- | --- | --- |
| `sim_order_state` | 主键 `order_id`，`phase, priority, match_remaining, match_seq, settled_seq, cancel_requested, fee_rate, frozen_left` | 保存撮合进度、下单时确定的费率和本单还占用的冻结额。撮合只改撮合进度，结算只改结算进度和冻结额 |
| `sim_liquidity` | 主键为行情源、市场、内部品种、盘口侧，记录价格、已消耗量和上次成交使用的报价版本 | 在成交事务内保存额度，进程重启不能把已吃掉的数量再分配 |
| `sim_execution` | 主键 `(order_id, seq)`，`execution_id` 唯一，`(symbol, symbol_seq)` 唯一 | 保存不可变的执行结果和报价依据，支持缺序补读、成交解释和对账 |
| `outbox` | `event_id` 唯一，含主题、键、消息体、发送状态 | 与业务数据同事务插入，后台按键保序投递，失败重试，允许重复 |

### 从受理到撤单

1. **受理时**，在一个 PostgreSQL 事务中校验并冻结、创建 `new` 订单、写入 `pending` 的模拟状态和 `sim.command(place)` 待发记录。模拟请求要求非零 `client_id`，用数据库唯一键 `(account_id, client_id)` 对模拟下单去重。相同请求返回原单，相同键不同参数拒绝。提交成功即返回已受理，发布失败由 outbox 补发。
2. **首次接单时**，检查账户和状态，将 `pending` 改为 `active` 并保存品种内的优先序号。按最新有效报价立即尝试。已激活或终态订单不重复入队。启动时先恢复已激活订单及优先序号，检查待激活和待撤请求，再启用新报价。
3. **每笔成交前**，在事务内锁定模拟状态，复查环境、剩余量、撤单标志、有效期和报价。扣减本侧额度与 `match_remaining`，递增 `match_seq`，写 `sim_execution` 和 `sim.execution` 待发记录。余量为零就置 `phase=filled`。提交成功才更新内存，失败则重新读取状态。
4. **撤单时**，API 锁相同的模拟状态行。已撮合完则返回已成交，否则写 `cancel_requested` 并入队 `sim.command(cancel)`，返回“撤单已受理”。此后不能再分配成交。模拟模块从队列移除，置 `phase=cancelled`，按下一个序号生成一次 `cancel` 确认。若撤单先于激活到达，待激活单也走同一确认流程。重复撤单返回已有结果。过期撤单不依赖行情在线。
5. **结算提交后**，才推送 `sim.order.updated`。撤单只释放此前所有成交入账后剩下的冻结额。原 [CancelOrder](../internal/exchange_api/service.go) 发布后立即解冻的逻辑不能用于模拟单。

### 执行消息与重放

一条消息对应一次执行，`execution_id` 在落库时生成，重试时沿用。以下为示意，价量都用十进制字符串。

```json
{
  "v": 1, "kind": "fill", "execution_id": "e-51", "seq": 1, "symbol_seq": 51,
  "order_id": "o-7", "symbol": "BTC/USDT", "side": "buy",
  "price": "60000", "amount": "0.003", "remaining_after": "0.007",
  "source": "binance_spot", "quote_id": "23/400900217",
  "matched_at": 1780000000012
}
```

`cancel` 消息包含订单 ID、执行 ID、序号、剩余数量、原因和时间，无成交金额。成交留存对应报价的双边价量、源时间、接收时间、连接代次和源序号，便于说明为何在该价位成交。

- 同一品种的每笔执行在写入事务内获得连续的 `symbol_seq`，包括撤单确认。用事务内更新的品种计数行分配序号，结算进度与记账同事务提交。发现跳号就按品种补读执行记录，先应用缺失结果，避免跨订单的开仓、平仓颠倒。
- 每张订单另有从 1 开始的 `seq`。`seq <= settled_seq` 且对应结果一致则忽略。相同序号不同内容、超量或账户环境冲突时暂停该品种并告警，禁止跳过缺失成交先行解冻。
- [当前 Kafka 封装](../internal/platform/mq/kafka.go) 在消费组中调用 `ReadMessage`，这会在处理前提交偏移。交易消费者改用 [FetchMessage 和 CommitMessages](https://pkg.go.dev/github.com/segmentio/kafka-go@v0.4.51#Reader.ReadMessage)，数据库事务成功后才提交，失败时不跨过未处理的同分区消息。
- 恢复时只加载 `active` 且 `match_remaining > 0` 的模拟单。即使订单表仍是 `new`，已撮合完的单也只能补结算。恢复上次成交时的价格与额度，等待新快照，同价沿用已消耗量。多实例部署前需按品种独占写入并用持久化任期拒绝旧实例写入。

## 6. 结算如何复用

[processTrade](../internal/settlement/service.go) 目前会锁两张订单，`settleSpot` 同时记买卖两方。把“记一张订单的一笔成交”提取为 `applyFill(tx, order, fill)`。正式成交在同一事务锁定两张正式订单、调用两次，任一失败整笔回滚。模拟成交仅调用一次，不创建虚构对手账户或空的 `SellOrderID`。保留正式 `TradeEvent` 协议，模拟结果先转换为内部的单笔成交输入。

1. 锁订单、模拟状态、相关账户和必要的仓位。核对订单归属、环境、品种、方向、限价、步长、可成交状态和 `0 < amount <= remain_amount`。金额由结算重算，校验 `remaining_after`。
2. 以 `execution_id` 作为模拟 `trade_id`，复用 `trade_detail(trade_id, order_id)` 唯一键。更新 `RemainAmount`、累计 `Turnover`、`Fee` 和 `partial/filled` 状态，填完成时间。现有代码只更新成交额、费用和更新时间，需要补上余量和状态。
3. 同一事务更新资产、冻结、持仓、流水、`settled_seq` 和私有通知 outbox。确认撤单时保留未成交量，改为 `cancelled`，写撤单时间，释放 `frozen_left` 并置零。已入账成交量不再扣第二次。
4. 校验每个账户 `balance = available + frozen + margin`，各项非负。单笔订单只能释放本单冻结额，不能拿账户总冻结额兜底。成交、撤单和重放都验证这个约束。

### 现货资金示例

沿用现有接口的数量语义。买单的 `amount` 是不含手续费的计价预算，目标数量按 `amount / 限价` 向下对齐 `amount_step`，计算时避免先四舍五入。买入冻结目标数量按限价计算的成本和预留手续费，多出的预算留在可用余额。卖单的 `amount` 是标的数量，按步长校验并冻结，成交后计价账户收到成交额减卖出手续费。以下预留方式先用于新模拟单，不能用来释放旧正式单的冻结额。

为避免拆单造成舍入差异，按累计额计算本次增量。设 `T` 为已成交的精确价量积之和，`Q` 为计价精度向下取整，`C(x) = Q(x) + Q(Q(x) × 买费率)`。费率在下单时固定。每笔实扣为 `C(T新) - C(T旧)`，剩余冻结目标为 `C(T新 + 限价 × 剩余量) - C(T新)`。旧冻结减实扣与新冻结的差额立即退回可用。精确累计额可由执行记录重算。卖出同样对累计成交额、费用分别取差。

示例沿用第 5 节的消息，起始 1,000 USDT，买入预算 610 USDT，限价 61,000，目标 0.010 BTC。示例买费率 0.1%，计价步长 0.01 USDT。

| 时点 | USDT 余额 | 可用 | 冻结 | BTC 增量 | 订单余量 |
| --- | ---: | ---: | ---: | ---: | ---: |
| 提交限价单 | 1,000.00 | 389.39 | 610.61 | 0 | 0.010 |
| 卖一 60,000，成交 0.003 | 819.82 | 392.40 | 427.42 | 0.003 | 0.007 |
| 撤销余单并结算 | 819.82 | 819.82 | 0.00 | 0.003 | 0.007 |

本次支付 180，手续费 0.18。剩余冻结为 `C(180 + 427) - C(180) = 427.42`，立即退回 3.01。若仍按 `QuoteAmount - Turnover` 解冻 430，就会多解冻 2.58。

### 永续合约

先支持线性、逐仓、结算币等于计价币的合约。把 [settlePerpetual](../internal/settlement/service.go) 中每个订单的处理提成单边方法，按 `order.AccountID` 锁合约账户，用 [position.Fill](../internal/position/position.go) 更新仓位。按张下单时只在入口乘一次合约乘数，后续统一使用标的数量。

- 买多、卖空为开仓。冻结初始保证金和费用，成交按实际成交额除以杠杆转入 `margin`，退回多余预留。**限价卖开可能以更高买一成交**，实际保证金会超过按限价的预留。建议开仓设置可执行价格上界，按上界预留，超界时不产生该笔成交，按风险原因撤余单。价格上界与杠杆一起保存在订单的模拟状态中。
- 卖多、买空为平仓。下单在仓位锁内预占可平数量，计入所有已受理但未结算完毕的平仓单，防止重复平仓。按比例释放仓位保证金、实现盈亏并扣手续费，撤单释放未用预占。不要给平仓再冻结一份开仓保证金。
- 标记价格用于浮盈亏和风险控制。强平、跳空穿仓处理、资金费、同仓杠杆约束和风险事件与普通委托的先后顺序需单独验收。未具备这些能力时只开放现货，避免把当前仓位计算当成完整永续风控。

## 7. 行情和用户通知

复用 [market.Service](../internal/market/service.go) 的 Redis、Mongo 和 [WebSocket Hub](../internal/market/websocket.go)，按数据用途分开处理。

| 数据 | 存储与推送 |
| --- | --- |
| 正式市场 | 沿用现有 `plate`、`trade`、ticker 和 K 线。正式订单簿、成交量、最近成交价都不能受模拟单影响 |
| 外部市场 | Redis 以 `md:{source}:{market}:{symbol}:bbo` 原子保存整份快照，附来源、时间和有效状态。行情授权按订阅校验。外部成交按源成交 ID 去重，分开存取外部 K 线与成交量。只有报价时只提供盘口 |
| 模拟订单 | 复用 `order:{member_id}` 私有推送，会员 ID 取自登录态且严格校验。消息含环境、账户、订单、版本、成交明细与最新订单状态。断线或跳号后查询数据库补齐 |

需要补齐 `market` 的 WebSocket 路由和升级前鉴权，修复 `publish` 把任意对象断言为 `[]byte` 的问题，统一 JSON 编码。不要将模拟结果送入 `market.processTrade`，也不要把 `cancel_order` 请求当作撤单成功。现有 [matching.Engine](../internal/matching/engine.go) 还会把撤单写到 `trade`，应将正式撤单确认也独立分流，防止干扰正式成交消费。

## 8. 落地顺序和验收

| 阶段 | 主要改动 | 通过条件 |
| --- | --- | --- |
| 1. 隔离账户 | `sql`、`account`、`exchange_api`、`matching` 和账户读写方。补齐下单、结算的进程入口与依赖装配 | 同会员同时有正式和模拟 USDT 时，模拟交易不会改变正式余额。正式引擎重启后不存在模拟挂单，模拟资金不能走提现 |
| 2. 用固定行情回放 | `simulation`、`settlement`、`platform/mq`。先打通 BTC/USDT 限价买卖、分笔成交和撤单 | 价格相等、未穿价、价差改善、重复报价、共享额度和部分成交都符合第 4 节。第 6 节账目逐笔一致 |
| 3. 接 Binance Spot | `simulation/binance`、`market` 和 `cmd/simulation`。用一个品种灰度 | 断流、过期、旧连接消息不能成交，仍可撤单。同一时刻正式与外部盘口独立，其他会员收不到私有成交 |
| 4. 扩展品种 | `simulation/nasdaq` 与交易日历、USD 资产。永续在风险模块就绪后独立启用 | 美股在停牌、提前收市和夏令时切换时行为正确。现货和永续同外部代码不串价，平仓不超量，保证金和手续费可对账 |

发布前做一次故障演练。在冻结提交后、撮合提交后、结算提交但 Kafka 未确认时分别杀进程并重启。对同一订单重复投递下单和成交，先投撤单确认再补前序成交，验证最终只有一份流水、一次解冻，且 `sum(成交数量) + remain_amount = base_amount`。单独压测卖一数量小于多笔订单总量的场景。

运行时跟踪各源最后有效报价年龄、待发消息积压、已撮合未结算数量与最长等待时间、终态仍冻结的订单数和跨环境拦截次数。可按品种关停新单与新成交，保留撤单、已有执行结果结算及对账能力。
