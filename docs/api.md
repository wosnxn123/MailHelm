# 接入 MailHelm

使用 **SMTP** 可以保留现有的邮件库、附件和 MIME 模板。使用 **HTTP API** 可以按业务操作设置幂等键，并通过邮件 ID 查询每位收件人的状态。两个入口共用应用授权、发件域、路由版本、配额和队列。

[OpenAPI 3.1](./openapi.yaml) · [六种客户端示例](../examples/) · [生产配置](./operations.md)

## 获取凭据

1. 管理员在「发件域名」中登记服务商已授权的域，在「发送通道」中添加上游 SMTP 并进行连接测试。
2. 到「应用接入」创建应用，勾选可以发件的域名。按需要限制来源 CIDR、每日额度和优先级。
3. 保存一次性显示的应用 ID、SMTP 密码和 API 密钥。轮换会让旧的两种凭据立即失效，已入队任务保留。
4. 在「路由规则 → 预演」选择应用和发件域检查路径。预演无网络请求、无实际投递，也不消耗配额。

生产环境从服务端密钥管理器注入 `MAILHELM_API_KEY`。使用 HTTPS，勿把密钥打包进浏览器代码、仓库、命令历史或请求日志。API 和 SMTP 均按与网关直接连接的对端地址检查来源限制，部署代理时在边缘另行限制真实客户端地址。

## 用 HTTP 提交

`POST /api/v1/send` 接受 `application/json`。下面的示例使用 cURL 8.3+ 从环境读取密钥。替换发件域和收件地址后会真实投递，请使用自己的测试邮箱。

```sh
export MAILHELM_URL='https://mail.example.com'
export MAILHELM_FROM='orders@team.example'
export MAILHELM_TO='customer@example.net'
export MAILHELM_IDEMPOTENCY_KEY='order-1001-confirmation'

curl --fail-with-body --max-time 30 \
  --variable %MAILHELM_API_KEY \
  --variable %MAILHELM_IDEMPOTENCY_KEY \
  --expand-header 'Authorization: Bearer {{MAILHELM_API_KEY}}' \
  --expand-header 'Idempotency-Key: {{MAILHELM_IDEMPOTENCY_KEY}}' \
  --header 'Content-Type: application/json' \
  --data '{"from":"orders@team.example","to":["customer@example.net"],"subject":"订单已确认","text":"我们已收到你的订单。"}' \
  "$MAILHELM_URL/api/v1/send"
```

| 字段 | 要求 |
| --- | --- |
| `from` | 一个已授权的纯邮箱地址。域名支持 IDNA |
| `to` | 1 至 50 个纯邮箱地址。域名标准化后重复地址会合并 |
| `subject` | 可选，最多 800 个 UTF-8 字节。不能包含换行或 NUL |
| `text`、`html` | 至少提供一种非空正文。两种同时提供时生成 `multipart/alternative` |

**隐私提醒**　同一请求的所有 `to` 地址均出现在邮件的 To 头。给互不认识的收件人发信时，请逐人提交并分别设置幂等键。HTTP 入口只接受上表的字段。编码后的 MIME 总大小不能超过 10 MiB，邮件头不超过 128 KiB。附件、抄送和密送请使用 SMTP。

成功后返回 HTTP `202`。这时网关已把消息和收件人任务提交到 PostgreSQL。

```json
{"id":"06978f09-2e44-4c12-a09e-cb64c0d5ff1c","replay":false}
```

- `Idempotency-Key` 可选，建议使用不含个人数据的业务操作 ID，最长 160 字节。同一应用重试时保持键、收件人顺序和请求字段值不变。JSON 排版和对象字段顺序不影响判定。
- 内容相同会返回原 ID 和 `"replay":true`，不会重复创建任务。内容变化返回 `409 idempotency_conflict`。
- 幂等记录随消息历史一起清理。需要跨越保留期去重的业务应自行持久保存操作与邮件 ID 的对应关系。
- 遇到网络超时或服务暂时不可用时，有限次退避重试并保留原键。收到 `202` 后使用查询接口跟踪进度。

### 可运行的示例

仓库根目录下任选一个命令。六份程序读取相同的五个环境变量，发送相同的 `Hello / MailHelm` 内容。上面的中文 cURL 示例内容不同，请先设置新键，例如 `export MAILHELM_IDEMPOTENCY_KEY='examples-1001'`。

| 环境 | 命令 |
| --- | --- |
| cURL 8.3+ | `sh examples/send.sh` |
| Python 3 | `python3 examples/send.py` |
| Node.js 20+ | `node examples/send.mjs` |
| Go 1.26 | `go run examples/go/main.go` |
| Java 17+ | `java examples/Send.java` |
| PHP 8.1+ 和 ext-curl | `php examples/send.php` |

## 查询投递状态

`GET /api/v1/messages/{id}` 需要原应用当前有效的 Bearer 密钥。其他应用的记录、已清理的历史和不存在的邮件均返回 `404`。

```sh
export MESSAGE_ID='06978f09-2e44-4c12-a09e-cb64c0d5ff1c'
curl --fail-with-body --max-time 15 \
  --variable %MAILHELM_API_KEY --expand-header 'Authorization: Bearer {{MAILHELM_API_KEY}}' \
  "$MAILHELM_URL/api/v1/messages/$MESSAGE_ID"
```

```json
{
  "id": "06978f09-2e44-4c12-a09e-cb64c0d5ff1c",
  "deliveries": [
    {
      "id": "b4043e8b-2202-47b1-8a4a-1fd6cae86d34",
      "recipient": "customer@example.net",
      "status": "accepted",
      "attempts": 1,
      "reason": "reply",
      "updated_at": "2027-01-01T12:00:00Z"
    }
  ]
}
```

外层 `id` 标识整封邮件，`deliveries[].id` 标识一次收件人投递。控制台可以按两者搜索。应用接口返回实际收件地址，日志中应避免写入完整响应。

| 状态 | 意义及处理 |
| --- | --- |
| `queued` / `sending` | 已持久化，正在等待调度或传输 |
| `waiting` | 缺少合格通道或容量，等待本身不消耗发送次数 |
| `retry` | 遇到临时错误，将按退避策略重试 |
| `accepted` | 上游已接管，或管理员已人工核实接收。尚未确认最终收件服务器结果 |
| `delivered` | 适配器报告收件服务器已接收。无法由此判断是否进入收件箱或被阅读 |
| `bounced` / `complained` | 永久退信或投诉，地址加入工作空间抑制名单 |
| `unknown` | 已到达可能被接收的阶段且没有最终答复。自动重发暂停，请先查上游记录 |
| `dead` | 明确永久错误、尝试次数耗尽或存储错误，查看 `reason` 和时间线 |
| `expired` / `cancelled` / `suppressed` | 已过有效期、人工取消、抑制名单命中或发送权限撤销 |

## SMTP 提交

应用连接网关默认端口 `2525`，先使用 STARTTLS 并校验证书，再用 PLAIN 或 LOGIN 认证。用户名为**应用 ID**，密码为该应用的 **SMTP 密码**。默认未安装证书时不提供 SMTP AUTH。HTTP 的 API 密钥和控制台账号不能用于 SMTP 登录。

```sh
export MAILHELM_SMTP_HOST='smtp.example.com'
export MAILHELM_SMTP_PORT='2525'
export MAILHELM_APP_ID='your-application-id'
# 通过密钥管理器提供 MAILHELM_SMTP_PASSWORD
python3 examples/smtp_send.py
```

该示例沿用 `MAILHELM_FROM`、`MAILHELM_TO`。客户端如信任私有 CA，可将 `MAILHELM_CLIENT_CA` 指向相应 PEM 文件。服务端证书名应匹配访问的主机名。

- 每封邮件最多 50 个信封收件人。信封发件域和邮件中唯一的 From 头所属域均须获授权。MailHelm 在转发前移除 Bcc、Resent-Bcc 和外部传入的 `X-MailHelm-*` 头，再添加本次投递的 `X-MailHelm-ID`。
- 信封或邮件头需要 SMTPUTF8 时，只选择声明支持该能力的通道。请以服务商实际支持情况设置。
- 网关成功提交数据库后回复 `250 2.0.0 queued as <id>`。应用可拿此邮件 ID 用 HTTP 查询。`451` / `452` 表示临时错误，`550` 包括格式或域名授权问题。
- SMTP 没有本服务 HTTP 接口的幂等键。提交连接在成功回复前断开时，先核对追踪记录，避免重复投递。

## 接受签名回执

`POST /api/v1/receipts` 用于**受信任的适配器**。上游服务商的原生回调格式不同，适配器负责验证服务商签名和事件来源，再把投递事件转换为下列 JSON。可从上游保留的 `X-MailHelm-ID` 或应用保存的映射得到投递 ID。部分服务商不会回传自定义邮件头，接入前需确认关联方式。

```json
{
  "event_id": "provider-a/event-1001",
  "delivery_id": "b4043e8b-2202-47b1-8a4a-1fd6cae86d34",
  "outcome": "delivered"
}
```

在「系统设置 → 通知与回执」生成独立的回执签名密钥。将显示的字符串直接按 UTF-8 编码作为 HMAC 密钥。轮换后旧密钥立即失效。

1. 将 `X-MailHelm-Timestamp` 设置为当前 Unix 秒数的十进制字符串，时钟偏差不超过 300 秒。
2. 以该字符串、一个英文句点和**实际发送的 JSON 字节**顺序拼接。对结果计算 HMAC-SHA256，将十六进制摘要放入 `X-MailHelm-Signature`。
3. 使用 `Content-Type: application/json` 提交签名时的原始内容，最大 8192 字节。重试保留原事件 ID 并重新生成时间戳和签名。

可运行 `python3 examples/receipt.py`，需提供 `MAILHELM_URL`、`MAILHELM_RECEIPT_KEY`、`MAILHELM_EVENT_ID`、`MAILHELM_DELIVERY_ID` 和 `MAILHELM_OUTCOME`。事件 ID 在整个工作空间中唯一，最长 100 字节，建议带服务商前缀。重复事件返回 `{"ok":true}`。

回执可以更新 `accepted`、`unknown` 及已有回执的任务。优先级为 `complained` 高于 `bounced` 高于 `delivered`，较晚的低优先级事件不会覆盖已确认结果。**仅把永久退信映射到 bounced**。临时退信、打开和点击不应送往此接口。若回执早于 SMTP 结果而收到 `409 not_actionable`，先查询任务状态，再决定是否短暂退避重试。

## 常见错误

错误响应形如 `{"error":"domain_denied"}`。

| HTTP | 常见错误码 | 建议 |
| --- | --- | --- |
| 400 / 415 | `invalid_json`、`invalid_message`、`invalid_email`、`json_required` | 检查字段、地址、正文、Content-Type |
| 401 / 403 | `unauthorized`、`forbidden`、`domain_denied` | 检查密钥、来源网络、发件域或回执签名 |
| 404 | `not_found` | 核对应用、邮件 ID 与投递 ID |
| 409 | `idempotency_conflict`、`not_actionable` | 检查请求内容和当前状态 |
| 413 | `message_too_large` | 减小编码后的邮件大小 |
| 429 | `app_limit`、`rate_limited` | 应用日额度在 UTC 零点重置，回执限流后退避 |
| 503 / 504 | `queue_full`、`storage_unavailable`、`timeout` | 检查网关和数据库，使用原幂等键重试 |
