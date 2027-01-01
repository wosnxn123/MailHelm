# 部署和日常运维

MailHelm 1.0 面向一个团队、多个应用。建议先部署一个网关进程和一套专用 PostgreSQL 17 数据库。控制台、HTTP API、SMTP 提交端和队列调度器由同一个可执行文件提供。控制台字体和脚本随程序发布，运行时不依赖 CDN。

[客户端接入及回执](./api.md) · [仓库与源码构建](https://github.com/wosnxn123/MailHelm)

## 1. Docker Compose

在 [v1.0.0 部署包](https://github.com/wosnxn123/MailHelm/releases/tag/v1.0.0) 解压后的 `mailhelm` 目录或同版本源码目录中运行。准备 Linux AMD64 或 ARM64、Docker Engine、Compose v2.26+、curl 和 SHA-256 工具。完整的[部署包校验与离线安装](https://github.com/wosnxn123/MailHelm/blob/v1.0.0/DOCKER.md)包含手动导入两份镜像的方法。

```sh
./scripts/deploy.sh
docker compose ps
curl --fail http://127.0.0.1:8080/healthz
docker compose exec mailhelm cat /var/lib/mailhelm/setup.token
```

最后一条命令只应在可信终端执行。打开 <http://127.0.0.1:8080>，输入初始化令牌、姓名、邮箱及强密码，创建首位管理员。远程服务器可先用 `ssh -L 8080:127.0.0.1:8080 user@host` 建立本机隧道。令牌只在系统尚无用户时有效，服务日志仅提示文件位置。

- 初始化脚本以 `0600` 权限生成 `.env`，重复执行不会覆盖现有文件。已有空文件时先检查 `POSTGRES_PASSWORD`。手工设置时使用随机、可安全放入 URL 的密码，例如 32 字节随机值的十六进制形式。
- 默认只将主机回环地址的 `8080` 和 `2525` 分别映射到 HTTP 与 SMTP。数据库无宿主机端口。Compose 服务之间使用隔离网络上的 PostgreSQL 连接，跨主机请使用验证服务器身份的加密连接。
- PostgreSQL 数据保存在 `postgres` 命名卷，密钥保存在 `keys` 命名卷。`docker compose down` 保留这些卷。**不要执行 `down -v` 来升级或排错。**
- 容器进程为 UID/GID 10001，根文件系统只读。自管挂载时确保密钥目录归服务用户所有且可写，证书目录可遍历，证书和私钥对该用户可读。
- 数据库初次初始化后，编辑 `.env` 不能单独修改数据库账号密码。轮换密码需要协调数据库和应用连接配置。
- Web 入口默认可用。配置提交证书前，SMTP 端口不会提供可用的认证机制。

### 镜像来源

默认使用[公开镜像](https://github.com/wosnxn123/MailHelm/pkgs/container/mailhelm) `ghcr.io/wosnxn123/mailhelm:1.0.0`，支持匿名拉取。`./scripts/deploy.sh --from-release` 可直接下载公开的 Docker 归档，在校验 SHA-256 后导入固定版本的本机镜像。省略 `--from-release` 时会优先使用本地镜像或 GHCR。PostgreSQL 17 仍需从 Docker Hub 拉取或从可信介质预先导入。使用自定义 `MAILHELM_IMAGE` 或摘要时，请先确认对应的读取权限。

有源码且要自行构建时，使用以下命令。构建需要能访问 Docker Hub、Go 模块代理和 npm。此后更新本地构建时继续使用同一组 `-f` 参数，避免切换回发布版镜像。

```sh
./scripts/init.sh
docker compose -f compose.yaml -f compose.build.yaml up -d --build --wait
```

## 2. 原生运行

使用发布包中的 `bin/mailhelm`，或在源码根目录安装 Go 1.26、Node.js 24、npm 和 Make 后运行 `make build`。单独运行 `go build` 可能只包含前端构建提示页。已有数据库时使用专属非超级用户，授予在专用库 `public` 模式创建和使用对象的权限。以下命令由普通服务用户执行，连接参数由部署环境安全注入。

```sh
export MAILHELM_DATA_DIR="$HOME/.local/share/mailhelm"
export MAILHELM_HTTP_ADDR=127.0.0.1:8080
export MAILHELM_SMTP_ADDR=127.0.0.1:2525
# 预先注入 DATABASE_URL，例如 postgresql://mailhelm@localhost/mailhelm?sslmode=verify-full
./bin/mailhelm version
./bin/mailhelm migrate
./bin/mailhelm
```

`migrate` 在事务锁下初始化数据库并验证主密钥后退出，不启动调度器。普通启动也会执行同样的检查。保持工作目录、数据库、主密钥与数据目录一致。另开终端查看 `$MAILHELM_DATA_DIR/setup.token`。进程监听 SIGINT 和 SIGTERM，停止时应给正在持久化结果的任务留出时间。

原生程序直接读取环境变量。Compose 读取仓库 `.env` 并仅将服务定义列出的变量传入容器。建议把敏感配置保存在权限受限的环境文件或专用密钥存储中。

| 配置 | 默认值及用途 |
| --- | --- |
| `DATABASE_URL` | 原生运行必填。PostgreSQL URL，默认使用 `public` 模式，连接时区固定 UTC |
| `MAILHELM_DATA_DIR` | 原生 `data`，容器 `/var/lib/mailhelm` |
| `MAILHELM_MASTER_KEY` | 可选。32 字节随机值以无填充 URL-safe Base64 表示。未设置时读取或生成 `master.key` |
| `MAILHELM_SETUP_TOKEN` | 可选。至少 16 字符，未设置时读取或生成 `setup.token` |
| `MAILHELM_HTTP_ADDR` / `MAILHELM_SMTP_ADDR` | 原生分别为 `127.0.0.1:8080` / `127.0.0.1:2525` |
| `MAILHELM_IMAGE` | Compose 镜像引用，默认 `ghcr.io/wosnxn123/mailhelm:1.0.0`。可改为私有镜像地址或固定摘要 |
| `MAILHELM_HTTP_PORT` / `MAILHELM_SMTP_PORT` | Compose 宿主机端口，默认 `8080` / `2525`，容器内端口保持不变 |
| `MAILHELM_HTTP_BIND` / `MAILHELM_SMTP_BIND` | 只用于 Compose 宿主机绑定，均为 `127.0.0.1` |
| `MAILHELM_SMTP_DOMAIN` | 默认 `mailhelm.local`。生产建议使用可解析、与提交服务相符的主机名 |
| `MAILHELM_WORKERS` | 默认 6，允许 1–64。数据库连接池上限为此值加 12 |
| `MAILHELM_TLS_CERT` / `MAILHELM_TLS_KEY` | 提交端 STARTTLS 的 PEM 证书链与配对私钥，必须同时提供 |
| `MAILHELM_SMTP_CA` | 可选附加 PEM 根证书，供访问私有上游 SMTP 使用 |
| `MAILHELM_TRUSTED_NETWORKS` | 可选，逗号或空格分隔的私网 CIDR，允许连接指定私有 SMTP 中继 |
| `MAILHELM_ALLOW_PLAIN_LOCAL` | 默认关闭。仅供隔离开发测试，设为 `1` 后回环和明确允许的私网可使用明文；Compose 默认不传入 |
| `MAILHELM_SECURE_COOKIES` | HTTPS 部署设为 `1`，登录 Cookie 将带 Secure 属性 |
| `MAILHELM_METRICS_TOKEN` | 未设置时 `/metrics` 返回 401。使用独立的高熵随机值 |
| `MAILHELM_HEALTH_URL` | `mailhelm health` 使用的地址，默认 `http://127.0.0.1:8080/healthz` |
| `MAILHELM_DEMO` | 仅供独立演示库使用，设为 `1` 时无登录、回环监听、模拟投递且不启动 SMTP 入口 |

## 3. HTTPS 和 STARTTLS

### Web 入口

在可信反向代理完成 HTTPS 终止，保留包含访问端口的原始 Host，挂在网站根路径。请关闭事件流的代理缓冲，避免记录 Authorization、Cookie、邮件正文、令牌和回执签名。以下 Nginx 片段放入已有证书的 HTTPS server 块，假设代理直接运行在同一宿主机。

```nginx
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_http_version 1.1;
    proxy_set_header Host $http_host;
    proxy_set_header Connection "";
    proxy_buffering off;
    proxy_read_timeout 90s;
    client_max_body_size 21m;
}
```

切换 `MAILHELM_SECURE_COOKIES=1` 后重新创建容器。控制台写操作校验同源与专用请求头。网关依据 TCP 对端地址判定来源网络，不读取代理传来的客户端 IP。代理后的 IP 白名单和限流应同时在反向代理实施，避免所有用户共用同一来源规则。

### SMTP 提交端

将证书链和私钥放入 `certificates/`，按容器内路径设置 `.env`。证书中的 DNS 名称应与客户端实际连接的主机一致。避免让私钥对所有本机用户可读。

```dotenv
MAILHELM_SMTP_DOMAIN=smtp.example.com
MAILHELM_TLS_CERT=/certificates/fullchain.pem
MAILHELM_TLS_KEY=/certificates/privkey.pem
MAILHELM_SECURE_COOKIES=1
```

```sh
docker compose up -d --force-recreate --wait mailhelm
openssl s_client -starttls smtp -connect 127.0.0.1:2525 \
  -servername smtp.example.com -verify_hostname smtp.example.com -verify_return_error </dev/null
```

如使用私有 CA，请给验证命令和客户端指定受信任的根证书。证书续期后重启应用使其生效。服务端使用 TLS 1.2 或更高版本。对外提供 SMTP 时，明确配置 `MAILHELM_SMTP_BIND` 并在防火墙限制来源，优先使用内网或 VPN。

### SMTP 上游

可选择 STARTTLS（通常 587）或隐式 TLS（通常 465）。程序按上游主机名验证证书链，支持 PLAIN / LOGIN 和无认证的受控中继。修改目的主机、端口、传输方式或用户名后需重填密码。若使用私网中继，设置最小范围的 `MAILHELM_TRUSTED_NETWORKS`，按需设置 `MAILHELM_SMTP_CA`。

连接测试执行握手与配置的认证，不发送邮件。用「发送测试邮件」才能检验真实服务商的发件域授权与策略，收件人应为自有测试邮箱。DNS 检查只查找 SPF、DKIM、DMARC 的 TXT 记录特征。服务商侧身份验证、DKIM 签名、Return-Path 和策略配置仍需独立完成。

## 4. 路由、队列和数据

- 规则从上到下按应用和信封发件域匹配，最后一条为默认规则。未列明目标时使用可用通道集合。可按显式顺序、稳定加权或每封成本排序。发布前的影响预览采用当前健康度和额度样本。发布或回滚生成新版本，已经入队的邮件保留原规则，同时遵守当前域授权、通道状态和抑制名单。
- 默认规则有效期 24 小时，支持 1 分钟至 7 天。验证码可独立设置为 5 分钟。默认最多尝试 8 次，基础退避 30 秒，指数增长至 1 小时并加入随机延迟。通道临时故障时一轮最多尝试 3 个通道。默认连续 4 次故障触发 90 秒冷却，认证和加密错误可直接触发。
- 秒、分钟、小时使用滚动窗口。通道日、月额度按通道时区和月重置日计算。每次实际尝试前预留容量，即使失败也计入本地额度。应用日额度则按 UTC 当日入队的去重收件人任务数计算。通道额度和账单可能与服务商实际统计不同。
- 队列默认约 100,000 个待处理任务时拒绝新提交，等待容量不增加尝试次数。管理员可以从详情下载仍保留的原文，下载会记入审计。批量重试或取消会预览排除项，并在执行时再次检查任务。
- `unknown` 表示上游可能已经接收。先用投递 ID、时间、收件人和上游记录核对。管理员可以逐条确认已接收或明确承担重复风险后补发。被永久拒绝、已过期、已完成或已清理正文的任务不应强制重排。
- 默认在全部收件人处理结束后，成功原文保存 24 小时，其他原文保存 7 天，历史保存 30 天。每小时以及启动时清理。历史清理还会移除所关联的事件和幂等键。已确认告警保留 90 天，审计保留 365 天，额度预留记录保留 40 天。规则版本和抑制名单不会随邮件历史一起到期。
- 费用按已接收任务的发送时定价估算，月度预算告警按 UTC 自然月计算。保留历史过短可能低估用量，建议月报场景设置至少 31 天。价格、实际扣费和外部发送量以服务商账单为准。
- 邮件 MIME、通道密码、TOTP 密钥、回执密钥和通知 URL 使用 AES-GCM 加密。应用凭据仅保存摘要。信封地址、配置、审计等元数据用于检索和统计，仍须对数据库、磁盘和备份实施访问控制。
- 管理员管理凭据、成员、审计和系统设置。运维可发布路由、处理常规队列、维护抑制名单和通道状态。只读用户查看脱敏记录与预演。建议为管理员启用 TOTP，保留另一个受控管理员账号，单独保管双因素恢复资料。

## 5. 监控和通知

`GET /healthz` 检查数据库连接，成功返回 HTTP 200 和版本号，连接异常返回 503。它不会向服务商发信。设置 `MAILHELM_METRICS_TOKEN` 后，Prometheus 可用独立 Bearer 凭据抓取 `/metrics`，建议限制在监控网络。

| 指标 | 说明 |
| --- | --- |
| `mailhelm_deliveries{status}` | 当前保留的各状态收件人任务数量 |
| `mailhelm_oldest_wait_seconds` | 仍在队列、等待或退避中的最老任务年龄 |
| `mailhelm_provider_state{provider,state}` | 通道当前所处状态 |
| `mailhelm_provider_inflight{provider}` | 通道正在处理的任务数 |
| `mailhelm_provider_latency_ms{provider}` | 通道平滑响应耗时 |
| `mailhelm_provider_month_used{provider}` | 本地计量的结算月用量 |

这些值均为当前快照。建议另外监控数据库连接数、磁盘余量、WAL、备份时间和证书有效期。

「系统设置 → 通知与回执」可保存公共 HTTPS 地址，选择通用 JSON 或 Slack Incoming Webhook。通用通知包含 `source`、`type`、`subject`、`count`、`time`。同类未确认告警按对象合并，通知失败最多尝试 5 次，确认会停止后续通知。服务不会跟随 Webhook 重定向。入站投递回执有独立签名和协议，见[接入说明](./api.md)。

## 6. 备份和恢复

### 保存数据库与主密钥

使用专用数据库的 `public` 模式。脚本生成 PostgreSQL 自定义格式归档，不保存登录会话数据，拒绝覆盖同名文件。控制台导出的 JSON 仅供核对配置，无法代替数据库和原始主密钥。

```sh
umask 077
mkdir -p backups
MAILHELM_BACKUP_MODE=compose ./scripts/database.sh backup "backups/mailhelm-$(date -u +%Y%m%dT%H%M%SZ).dump"
```

使用独立的受保护介质或密钥管理器保存主密钥。下例中的 `/secure-keys` 应为已经存在且仅备份管理员可访问的独立存储。禁止把导出的主密钥和数据库放进同一个归档。使用环境变量提供主密钥的实例应备份对应密钥管理器版本。

```sh
(umask 077; set -C; docker compose exec -T mailhelm cat /var/lib/mailhelm/master.key > /secure-keys/mailhelm-master.key)
```

原生部署备份 `$MAILHELM_DATA_DIR/master.key`。通过标准 `PGHOST`、`PGPORT`、`PGUSER`、`PGDATABASE` 和 `PGPASSFILE` 为数据库工具提供连接信息，使用兼容的 PostgreSQL 客户端。

```sh
MAILHELM_BACKUP_MODE=native ./scripts/database.sh backup /secure-backups/mailhelm.dump
```

备份会包含个人数据和机密配置，须加密传输、分开保存并定期演练恢复。迁移时另存 TLS 证书、部署配置和反向代理配置。

### 恢复到全新的空库

只从受信任来源恢复。先停用旧网关或把恢复环境与业务网络隔离，保持目标网关进程关闭。**恢复快照之后，原实例可能已经成功发出快照中仍在排队的邮件。** 新进程一启动便会调度任务，务必先核对上游记录。若需要严格切换，可先停止入口，等队列排空后停止旧实例并制作最后一次备份。

在独立恢复主机的同版本部署目录设置新的 Compose 项目名和配置，确保使用全新卷。若借用原宿主机，必须核实项目和卷没有与旧实例共用，避免端口冲突。

```sh
export COMPOSE_PROJECT_NAME=mailhelm_restore
./scripts/deploy.sh --image-only
docker compose up -d --wait db
MAILHELM_BACKUP_MODE=compose ./scripts/database.sh restore /secure-backups/mailhelm.dump
docker compose run --rm -T --no-deps --entrypoint /bin/sh mailhelm \
  -c 'umask 077; set -C; cat > /var/lib/mailhelm/master.key' < /secure-keys/mailhelm-master.key
docker compose run --rm -T --no-deps mailhelm migrate
docker compose exec -T db psql -U mailhelm -d mailhelm -c \
  "SELECT status, count(*) FROM deliveries GROUP BY status ORDER BY status"
```

核实当前 schema、主密钥、配置、积压任务、投递回执和通知后，确认旧实例已停止，再运行 `docker compose up -d --wait mailhelm`。观察 `/healthz`、告警和队列。原生部署则设置指向新空库的 `PG*` 环境并运行 `MAILHELM_BACKUP_MODE=native ./scripts/database.sh restore /secure-backups/mailhelm.dump`，安装原密钥后用对应的 `DATABASE_URL` 执行 `bin/mailhelm migrate`。

恢复脚本会将归档转换为临时 SQL，再在单个数据库事务中执行。预留足够空间，建议让 `TMPDIR` 指向受保护的本地磁盘。它拒绝非空目标、缺失核心表或不兼容的 schema。演示库和正式库不能互换。

## 7. 排查与升级

| 现象 | 先检查 |
| --- | --- |
| 镜像拉取被拒绝 | 运行 `./scripts/deploy.sh --from-release` 直接导入同版本官方镜像。单独核对 Docker Hub 的 PostgreSQL 拉取权限 |
| 健康检查未通过 | 用 `docker compose ps` 和 `docker compose logs --tail 100 db mailhelm` 检查端口、磁盘、数据库连接和密钥权限 |
| 配置后无法登录 | 代理保留的 Host、HTTPS 与 Secure Cookie 是否匹配，TOTP 设备时钟是否同步 |
| SMTP 未显示 AUTH | 确认配置证书、启动后完成 STARTTLS，核对证书链与客户端访问主机名 |
| 通道连接失败 | 检查出站策略、主机端口、TLS 模式、账号权限、私有 CA 和可信 CIDR |
| 邮件一直等待 | 通过预演查看跳过原因，再检查可用额度、并发、熔断、域授权和 SMTPUTF8 |
| 主密钥不匹配 | 立即停止启动尝试，找回与该数据库对应的原始密钥，核对挂载和变量 |
| 告警长时间未到达 | 检查 HTTPS 可达性、通知格式、是否已确认、是否已达到重试上限 |

升级前保存数据库与主密钥，记录当前镜像或源码提交以及 Compose 项目名。阅读目标版本的变更说明，先在独立环境验证。在原目录更新部署文件，保留 `.env`、证书和命名卷。若覆盖了 `MAILHELM_IMAGE`，同时更新该配置。使用 `./scripts/deploy.sh` 启动目标版本，检查 `docker compose ps` 与 `/healthz` 返回的版本。

需要回退时，先停止新版本。确认数据库格式兼容后恢复上一版本的部署文件和镜像。数据库格式发生变化时按第 6 节恢复匹配的快照和主密钥。避免在同一数据库并行运行不同版本的网关。
