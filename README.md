# Gin 后端基础框架

Go 1.25+ / Gin / GORM / MySQL 8 / Redis 7 / JWT v5 / zap / Swagger。
聊天功能已加入：支持注册登录、单聊、群聊、文本消息实时推送及历史补拉。完整接口与联调说明见 [聊天文档](docs/chat.md)。

模块名暂定 `example.com/base`；发布到正式仓库时统一替换 `go.mod`、Go import 和 Makefile 中的模块路径。

## 快速运行

```sh
# 本机已配置数据库连接和固定密钥，启动时自动读取 dev.local.yaml。
make run
```

默认监听 `:8080`。本机配置已启用 MySQL，Redis 可选。模板配置 `configs/dev.yaml` 默认关闭外部依赖，首次部署需先完成数据库和密钥配置。运行状态与接口文档入口：

- `GET /healthz`：进程存活。
- `GET /readyz`：检查聊天业务依赖；数据库未初始化或连接失败时返回 503，数据库及已启用的 Redis 正常时返回 200。
- `/swagger/index.html`：开发环境接口文档；生产配置默认关闭。

密钥没有内置默认值；每次启动随机更换密钥会使旧令牌失效。部署时通过环境或密钥管理系统提供固定值。

## 接入 MySQL 与 Redis

创建 MySQL 数据库 `base`，手动执行版本化 SQL：

```sh
mysql -h 127.0.0.1 -u root -p base < sql/mysql/002_chat.sql
export BASE_DATABASE_ENABLED=true
export BASE_DATABASE_DSN='base_user:your_password@tcp(127.0.0.1:3306)/base?charset=utf8mb4&parseTime=True&loc=UTC&timeout=3s&readTimeout=5s&writeTimeout=5s'
# 可选 Redis：JWT 模式也可单独连接 Redis 供后续缓存使用。
export BASE_REDIS_ENABLED=true
export BASE_REDIS_ADDR='127.0.0.1:6379'
export BASE_REDIS_PASSWORD='your_redis_password'
# 可选有状态会话模式；要求启用 Redis。
export BASE_SECURITY_MODE=redis
make run
```

启动会检查已启用依赖，连接失败即退出；退出时先关闭 HTTP 请求，再关闭连接池。应用不会自动迁移生产表结构。
生产启动：`go run . -config configs/prod.yaml`。环境变量优先于 YAML，格式为 `BASE_` 加配置路径，例如 `BASE_SERVER_ADDR`、`BASE_LOG_FILE`。

## 账户与聊天接口

`internal/auth` 提供账户注册与登录，使用 bcrypt 保存密码；`internal/chat` 提供单聊、群聊、消息历史与实时推送。登录后通过成员资格检查会话访问权限。接口列表、请求示例与联调步骤见 [聊天文档](docs/chat.md)。

成功响应为 `{"code":"00000","msg":"成功","data":...}`。分页 data 包含 `list/total/pageNum/pageSize`。ID 以字符串输出；时间使用带时区 RFC3339。异常返回对应 HTTP 状态和业务码，不暴露内部错误。每次响应携带 `X-Request-ID`。

JWT 模式为无状态令牌，过期前无法单独撤销；Redis 模式还会验证 `base:auth:session:<jti>` 会话键，删除该键可使相应令牌失效。令牌严格校验 HS256、issuer、audience、过期时间和用户 ID。当前权限是签发时的快照，权限变更需更新会话/重新签发。

MySQL 关闭时，注册、登录和业务请求返回 503。聊天成员采用 `is_deleted` 软删除，退出后会限制会话访问。

## 新增业务模块

```text
internal/chat/
  handler/chat_handler.go   参数绑定、统一响应、HTTP 路由
  service/chat_service.go   业务规则、消费方 Repository 接口
  repository/chat_repo.go   GORM 查询与显式软删条件
  model/                  entity.go / form.go / query.go / vo.go
```

参照聊天模块新增业务，在模块自己的 `router.go` 构造注入，再由 `internal/router/register.go` 装配。Handler 使用 `validator.BindJSON/BindQuery`；错误走 `c.Error(err)` 后立即 return。Service/Repository 只接收标准 `context.Context`，写操作传递 `appContext.OperatorCtx(c)`，由 GORM 审计回调填写操作人。`pkg` 不依赖 `internal`，基础设施不依赖业务模块。

## 开发检查

```sh
make fmt       # goimports，按模块归组
make swagger   # Swaggo 生成 api/，不手改产物
make vet
make test      # 含 race 检查
make build
make lint      # 需本机安装 golangci-lint v2；CI 已集成
```

测试覆盖 JWT 拒绝非法算法/issuer/audience/过期令牌、HTTP 鉴权及权限、参数边界、panic 脱敏、分页响应和大整数精度。外部数据库与缓存的真实连接需在对应环境中验证。

HTTP 配置与关闭流程参考 [Gin 官方文档](https://gin-gonic.com/en/docs/server-config/graceful-restart-or-stop/)，数据库请求上下文参考 [GORM 官方文档](https://gorm.io/docs/context.html)。默认不信任代理转发的客户端 IP；部署在反向代理后应按实际网络配置可信代理地址。

## 本机开发配置

`make run` 会优先使用被 Git 忽略的 `configs/dev.local.yaml`；没有本机文件时使用 `configs/dev.yaml`。可通过 `make run CONFIG=configs/prod.yaml` 显式选择其他配置。环境变量仍优先于 YAML，旧终端中的 `BASE_DATABASE_ENABLED=false` 等变量会覆盖本机文件。

本机 MySQL 使用 Homebrew 的 `mysql@8.4`。专用应用账号只具有 `base` 数据库的读写权限，连接信息及稳定的 JWT 密钥保存在 `configs/dev.local.yaml`，文件权限为 600。管理员客户端凭据保存在 `~/.config/base-chat/mysql-root.cnf`，权限同为 600；不要把这两个文件加入版本库或复制进前端配置。

```sh
brew services start mysql@8.4
/opt/homebrew/opt/mysql@8.4/bin/mysql --defaults-file="$HOME/.config/base-chat/mysql-root.cnf" base
make run
```

`/healthz` 只代表进程存活，验证注册前应确认 `/readyz` 返回 HTTP 200。未启用数据库时，应用会在启动日志中明确提示，`/readyz` 和注册接口均返回 503。
