# 本地交易机器人

在仓库根目录运行。使用已执行 sql/init.sql 的本地 exchange 数据库及 local-stack.ps1 所需的依赖。已有数据库升级时，需应用 sql/init.sql 末尾的测试入金唯一索引、活跃委托索引和 ETHUSDT 合约定义。

- `make start-bots` 构建并启动本地服务和 1000 个用户。Go 可执行文件位于仓库根目录的 `dist/`，前端位于 `dist/web/`。日志位于 `.local/stack/tradebot.err`。
- `make stop` 停止托管进程，先通过 API 撤销机器人挂单并等待归零，再停止交易所。
- 单独测试时，先运行 `make start-test`，再用下面的命令。避免同时启动两个管理同一批账户的交易进程。

```powershell
go run ./cmd/tradebot -mode init
go run ./cmd/tradebot -profile smoke -duration 30s
go run ./cmd/tradebot -profile high -duration 2m
go run ./cmd/tradebot -mode status
go run ./cmd/tradebot -mode cancel
```

配置见 config/tradebot.yaml。运行时长包含逐步上线时间，默认 high 档在 90 秒内上线，持续运行至中断。短测可指定 `-ramp 10s`。订单和请求速率是限流目标。speed 调节非散户策略的动作间隔。每名用户独立管理 JWT、委托、余额和持仓，共用公开行情连接。只连接本机的会员、账户、交易和行情端口 6001 至 6004。

机器人仅在内部市场交易。ETH/USDT 和 SOL/USDT 空盘口使用配置的启动参考价。ETHUSDT 永续标记价来自内部 ETH/USDT 撮合成交。没有新鲜标记价时暂停合约委托，先等待现货成交。停止后保留仓位。`-mode close-positions` 先撤机器人委托，再尝试向仍有流动性的合约盘口提交平仓限价单，需要新鲜标记价和对手盘，成交情况用 status 确认。

本地账户名限定为 tradebot0001 至 tradebot1000。每个资产账户只获一次测试入金。测试接口仅在显式开启内部交易和测试入金、限本地数据库及本机请求并提供授权密钥时可用。保留 .local/tradebot/seed 用于重建各用户独立密码。该目录同时缓存会话，.local/fund.key 为本机测试密钥，禁止分享或提交。

日志中的 participants 为本轮至少有一次下单受理的用户数。accepted/s 表示 API 受理速率。market_prints 统计 WebSocket 观察到的全市场成交，可能受消息延迟影响。open_estimate 来自各用户最近一次委托快照和新下订单。挂单积压或服务错误增加时自动放慢。status 的 cumulative_user_fills 按用户计算，同一笔撮合的买卖双方可各计一次。
