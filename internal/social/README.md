# Social

PostgreSQL 先执行 `sql/init.sql` 建立会员表，再执行 `sql/social.sql`。在项目根目录运行 `go run ./cmd/social`，默认监听 localhost:6006。配置优先读取当前目录的 config.yaml，其次读取 config/config.yaml。JWT 密钥需与会员服务一致。

所有接口以 `/api/v1` 为前缀。列表支持 page（默认 1）和 size（默认 20，上限 100）。客户端应检查响应 JSON 的 code 字段，0 表示成功。

| 公开接口 | 说明 |
| --- | --- |
| GET /posts | 可按 symbol 筛选 |
| GET /posts/:id | 详情，每次读取增加一次浏览数 |
| GET /posts/:id/comments | sort=time 或 hot，置顶优先，热度为点赞数加回复数 |
| GET /comments/:id/replies | 根评论下全部回复，按时间升序 |

以下接口要求 `Authorization: Bearer <token>`，角色为 user。

| 接口 | 请求或说明 |
| --- | --- |
| POST /posts | `{"title":"行情","symbol":"BTC","content":"正文"}`，symbol 可选，直接公开 |
| POST /posts/:id/comments | `{"content":"评论"}`，回复时增加 parent_id，指向直接父评论 |
| PUT /posts/:id/like、/posts/:id/favorite、/comments/:id/like | `{"enabled":true}`，false 取消 |
| GET /favorites | 自己收藏的公开帖子 |
| GET /notifications | 评论及回复通知 |
| PUT /notifications/:id/read | 将收到的通知标为已读 |
| GET /messages/:id | 与指定会员的私信，最新在前 |
| POST /messages/:id | 向指定会员发送 `{"content":"你好"}` |
| PUT /messages/:id/read | 按消息 ID 标记收到的私信 |

集成测试使用空 PostgreSQL 测试库。将 SOCIAL_TEST_DSN 指向该库后执行 `go test -count=1 ./internal/social`，建表和测试数据会在结束时回滚。
