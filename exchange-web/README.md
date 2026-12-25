# Orbit 模拟现货前端

基于 Vue 3、TypeScript 和 Vite，使用 Lightweight Charts 绘制行情，使用 decimal.js 计算订单数量及手续费。

## 启动

使用 Node.js 22.18+（22.x）或 24.12+，在 exchange-web 目录运行以下命令。

```powershell
pnpm install --frozen-lockfile
pnpm dev
```

打开终端输出的本地地址，通常为 http://localhost:5173/ 。后端启动步骤见[模拟现货 API 联调指南](../docs/simulation-api.md)。社区服务需在同一开发数据库和 JWT 配置下运行 `go run ./cmd/social`。

- 交易页使用 BTC/USDT 模拟现货限价单。买入填写 USDT 预算，额外预留手续费。卖出填写 BTC 数量。下单请求显式包含 `is_sim: true`。受理后通过订单与资产快照确认最终状态。
- 注册后可在交易页或资产页领取一次初始资金。资产页可查看余额、冻结金额和带符号的流水。
- 社区支持公开帖子、评论、回复、点赞、收藏、通知和按会员 ID 查看及发送私信。可在资产页查看自己的会员 ID。
- 登录信息保存在当前标签页的 sessionStorage。受保护请求遇到 401 会共享一次刷新并重发。网络失败不会自动重发订单。同一表单中未确认结果的同参数重试会沿用请求号，刷新页面或离开页面后请先核对历史委托。
- 交易页通过同源 WebSocket 订阅行情和本人订单。首次进入、重连确认后均拉取 HTTP 快照。按 trade_id 去重，按 open_at 替换未收盘的一分钟线。3、5、15 分钟图由最近最多 500 条一分钟线按 UTC 聚合，首尾可能是未完整的周期。
- 页面显示「实时」或「HTTP 轮询」。行情连接中断时每 5 秒轮询。私有订阅未确认时每 4 秒查询委托和资产。连接正常时根据订单事件更新状态并合并刷新账户与成交记录，每 60 秒额外校准一次。标签页隐藏时暂停定时 HTTP 查询。
- 断线后按照约 1、2、4、8、16、30 秒的间隔重试，并加入随机延迟。连接成功后恢复订阅。令牌轮换时创建新连接，退出时销毁私有连接。
- 仅开发模式在首次加载全部行情接口均不可用时展示标为「离线示例」的静态数据，禁止示例下单。生产构建不显示示例。部分行情缺失时对应区域显示空状态。

## 检查与部署

```powershell
pnpm test:unit run
pnpm build
pnpm preview
```

部署 dist 目录，并将前端路由回退至 index.html。所有 API 都使用同源路径。部署时请在反向代理中保留完整请求路径和 Authorization 请求头，服务映射与 [vite.config.ts](vite.config.ts) 一致。

请将 /api/v1/market/ws 代理到 6004，启用 HTTP/1.1 Upgrade 转发，保留浏览器的 Origin 与原始 Host（含端口），代理空闲超时应大于 45 秒。HTTPS 页面自动使用 wss。协议详见[模拟现货 API 指南](../docs/simulation-api.md)。

| /api/v1 下的路径 | 服务端口 |
| --- | --- |
| member | 6001 |
| accounts | 6002 |
| exchange | 6003 |
| market | 6004 |
| posts、comments、favorites、notifications、messages | 6006 |

当前 Go 下单处理器直接读取 JSON 中的 is_sim。部署前应在服务端强制模拟环境，前端标志不能作为权限边界。
