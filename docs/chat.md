# 登录、单聊与群聊

当前实现为单实例文本聊天室，目标使用规模约 20 人同时在线。MySQL 保存账户、会话、成员与消息；内存管理在线 WebSocket 连接；Redis 可选，仅在启用 Redis 令牌模式时必须连接。

## 初始化与启动

在项目根目录执行聊天建表脚本：

```sh
mysql -u root -p base < sql/mysql/002_chat.sql
export BASE_SECURITY_SECRET='replace-with-your-own-secret-at-least-32-bytes'
export BASE_DATABASE_ENABLED=true
export BASE_DATABASE_DSN='root:your_password@tcp(127.0.0.1:3306)/base?charset=utf8mb4&parseTime=True&loc=UTC&timeout=3s&readTimeout=5s&writeTimeout=5s'
make run
```

没有默认账户，先注册再登录。生产环境使用 HTTPS/WSS，并由环境变量提供密钥。默认允许自行注册；如只供内部 20 人使用，可在网关限制注册入口或创建完账户后关闭注册入口。

## HTTP 接口

除注册、登录和使用一次性凭证的 WebSocket 升级外，所有接口要求 `Authorization: Bearer <accessToken>`。

| 方法 | 路径 | 请求或用途 |
| --- | --- | --- |
| POST | `/api/v1/auth/register` | `{username,nickname,password}` |
| POST | `/api/v1/auth/login` | `{username,password}`，返回 accessToken |
| GET | `/api/v1/auth/me` | 当前账户信息 |
| GET | `/api/v1/chat/users` | 通讯录，支持 keyword/pageNum/pageSize |
| POST | `/api/v1/chat/direct-conversations` | `{peerId}`，创建或复用双方唯一单聊 |
| POST | `/api/v1/chat/group-conversations` | `{name,memberIds:[用户ID]}`，创建邀请制群聊 |
| GET | `/api/v1/chat/conversations` | 本人的会话列表，支持 pageNum/pageSize |
| GET | `/api/v1/chat/conversations/:conversationId/members` | 会话成员 |
| POST | `/api/v1/chat/conversations/:conversationId/members` | `{userIds:[用户ID]}`，仅群主可邀请 |
| DELETE | `/api/v1/chat/conversations/:conversationId/members/me` | 普通群成员退群 |
| POST | `/api/v1/chat/conversations/:conversationId/messages` | `{clientId,content}`，消息落库并推送 |
| GET | `/api/v1/chat/conversations/:conversationId/messages` | 历史消息/断线补拉，支持 beforeId/afterId/limit |
| POST | `/api/v1/chat/ws-tickets` | 获取 30 秒有效、仅一次使用的连接凭证 |
| GET | `/api/v1/chat/ws?ticket=...` | 升级为接收实时消息的 WebSocket |

ID 在 JSON 中是十进制字符串。注册用户名为 3–32 位英文字母或数字，不区分大小写；昵称最多 50 个字符；密码至少 8 个字符且不超过 72 字节，bcrypt 哈希保存。

群主自动加入群，群聊至少两名不同用户，创建时最多 100 人；每次追加最多 99 人，不限制累计成员数。第一版群主不能退群，不提供群主转让、解散、踢人或修改群名接口。单聊不支持退群。新加入和重新加入的群成员可以查看完整群历史。

## 两个账户联调

使用两个终端或两个客户端分别注册 Alice 与 Bob：

```sh
curl -s http://localhost:8080/api/v1/auth/register \
 -H 'Content-Type: application/json' \
 -d '{"username":"alice","nickname":"Alice","password":"Password123!"}'
curl -s http://localhost:8080/api/v1/auth/register \
 -H 'Content-Type: application/json' \
 -d '{"username":"bob","nickname":"Bob","password":"Password123!"}'

TOKEN=$(curl -s http://localhost:8080/api/v1/auth/login \
 -H 'Content-Type: application/json' \
 -d '{"username":"alice","password":"Password123!"}' \
 | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["accessToken"])')
```

通过通讯录查看 Bob 的真实 ID：

```sh
curl -s -H "Authorization: Bearer $TOKEN" \
 'http://localhost:8080/api/v1/chat/users?keyword=bob'
```

将 `PEER_ID` 替换为 Bob 的 ID。发起单聊和创建群聊：

```sh
PEER_ID=2
curl -s http://localhost:8080/api/v1/chat/direct-conversations \
 -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
 -d "{\"peerId\":\"$PEER_ID\"}"
curl -s http://localhost:8080/api/v1/chat/group-conversations \
 -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
 -d "{\"name\":\"测试群\",\"memberIds\":[\"$PEER_ID\"]}"
```

将返回的会话 ID 填入 `CONVERSATION_ID`：

```sh
CONVERSATION_ID=1
CLIENT_ID=$(python3 -c 'import uuid; print(uuid.uuid4())')
curl -s "http://localhost:8080/api/v1/chat/conversations/$CONVERSATION_ID/messages" \
 -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
 -d "{\"clientId\":\"$CLIENT_ID\",\"content\":\"你好\"}"
curl -s "http://localhost:8080/api/v1/chat/conversations/$CONVERSATION_ID/messages?limit=20" \
 -H "Authorization: Bearer $TOKEN"
```

`clientId` 由客户端生成，建议 UUID。同一发送者重试必须保留原 clientId 和内容，服务器返回原消息，不重复落库或推送；将同一 clientId 用于不同内容或会话返回 409。clientId 为 1–64 字节，只接受字母、数字、横线与下划线。文本去掉首尾空白后须为 1–2000 个字符。

## 浏览器 WebSocket 联调

打开与服务同源的 Swagger 页面，在浏览器开发者工具控制台执行以下示例，填入 Bob 登录返回的 token。浏览器 WebSocket 不支持自定义 Authorization 请求头，因此先通过 HTTP 获取一次性凭证。

```js
const token = '填入 Bob 的 accessToken';
const result = await fetch('/api/v1/chat/ws-tickets', {
  method: 'POST', headers: { Authorization: `Bearer ${token}` }
}).then(r => r.json());
if (result.code !== '00000') throw new Error(result.msg);
const protocol = location.protocol === 'https:' ? 'wss:' : 'ws:';
const ws = new WebSocket(`${protocol}//${location.host}/api/v1/chat/ws?ticket=${result.data.ticket}`);
ws.onmessage = event => console.log(JSON.parse(event.data));
ws.onclose = () => console.log('连接关闭，请重新获取凭证后连接并补拉消息');
```

连接成功后，Alice 向双方单聊或共同群聊发送消息，Bob 会收到：

```json
{
  "type": "message",
  "data": {
    "id": "1",
    "conversationId": "1",
    "senderId": "1",
    "clientId": "example-client-id",
    "content": "你好",
    "createTime": "2026-12-01T08:00:00Z"
  }
}
```

发送者的其他在线设备也收到相同事件。客户端按消息 id 去重，将内容作为纯文本渲染，避免将用户消息直接插入 HTML。

WebSocket 仅接收服务端事件；发送消息统一使用 HTTP POST，HTTP 成功响应代表持久化确认。连接每 25 秒发送 ping，浏览器自动 pong；无 pong 超过 60 秒断开。服务端也会在心跳时重新校验令牌和账户，失效后约 25 秒内断开。退出会话后，新发送的消息不再投递给该成员；退出前已提交并进入缓冲队列的事件可能仍到达。

默认只接受同源 Origin；前后端分开部署时，使用同一域名的反向代理转发 `/api`，并保留 WebSocket Upgrade/Connection 头。代理应支持空闲连接超过 60 秒。非浏览器客户端可以不发送 Origin，但仍须提供有效的一次性凭证。

## 历史记录和断线补拉

- 不传游标或使用 `beforeId`：按消息 id 倒序返回，向更早记录翻页。
- 使用 `afterId`：按消息 id 正序返回，向新记录补拉。
- 两种游标不可同时传入，limit 默认为 20，最大 100。
- 返回 `list/hasMore/nextCursor`。hasMore 为 true 时，用 nextCursor 按相同方向继续查询。
- 初次倒序查询时，最新一条消息的 id 可作为补拉起点；beforeId 查询返回的 nextCursor 只用于向前翻页，不应覆盖最新消息位置。afterId 查询无新消息时保留原游标。
- 所有会话、成员、历史和发送接口都检查成员资格；非成员返回 403。

客户端重连时先建立 WebSocket，再按各会话保存的游标补拉，并按消息 id 去重实时事件与补拉结果。HTTP 已确认的消息可能在进程异常退出时尚未来得及推送；MySQL 历史记录用于恢复。单实例保证消息提交与发布顺序；部署多个实例前必须补充跨实例分发和排序机制。

每个用户最多 4 个在线连接，单实例最多 100 个连接，每个连接缓冲 64 个事件。连接数达到上限时升级后的连接立即关闭；慢客户端队列满时断开，并通过重新连接后补拉恢复。注册与登录按 IP 合计限制 60 次/分钟，聊天 HTTP 接口按用户合计限制 120 次/分钟；反向代理场景应配置可信代理才能准确识别客户端 IP。

## 验证

```sh
make test
make vet
make build
# 独立运行 20 个已登录客户端的并发收发测试
go test -race ./internal/router -run TestTwentyOnlineClients -v
```

集成测试使用内存 SQLite 和真实 HTTP/WebSocket 连接，覆盖注册登录、密码哈希、单聊复用、群主邀请、退群权限、消息去重、游标补拉、凭证重放、Origin 校验、禁用账户和 20 个在线客户端各自接收 20 条并发消息。SQLite 仅是测试依赖，运行服务仍使用 MySQL。该功能测试不等同于生产 MySQL 的性能或并发事务压测；部署前需在实际 MySQL 环境执行建表脚本并联调。

WebSocket 读写模型参考 [Gorilla WebSocket 文档](https://pkg.go.dev/github.com/gorilla/websocket@v1.5.3)，密码长度约束参考 [bcrypt 文档](https://pkg.go.dev/golang.org/x/crypto/bcrypt)。
