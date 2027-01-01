<div align="center">
  <img src="web/public/mark.svg" width="74" height="74" alt="MailHelm">
  <h1>MailHelm</h1>
  <p><strong>让每封邮件，去向清晰。</strong></p>
  <p>自托管出站邮件网关 · SMTP 与 HTTP API · 多通道路由 · 逐收件人追踪</p>
  <p>
    简体中文 · <a href="README.en.md">English</a> ·
    <a href="https://github.com/wosnxn123/MailHelm/releases/tag/v1.0.0">下载 v1.0.0</a> ·
    <a href="https://github.com/wosnxn123/MailHelm/pkgs/container/mailhelm">容器镜像</a> ·
    <a href="DOCKER.md">Docker 部署</a> ·
    <a href="docs/operations.md">运维与恢复</a> ·
    <a href="docs/api.md">接入文档</a> ·
    <a href="docs/openapi.yaml">OpenAPI</a> ·
    <a href="docs/validation.md">验证记录</a>
  </p>
</div>

![MailHelm 运行概览，显示接入趋势、上游接收率、通道分布与最近邮件](docs/assets/overview.png)

订单服务、登录验证码和系统告警可以共用一个发信入口。MailHelm 把邮件存入 PostgreSQL，按应用和发件域选择已授权的 SMTP 通道。主通道限流时，网关可以切换到有容量的备用通道。没有收到上游最终答复时，网关会暂停自动补发，让运维先核对结果。

控制台内置 **简体中文、繁體中文、English、日本語、Deutsch、Español 和 Français**。语言、时区和深浅主题独立设置，布局适配桌面、平板和手机。示例截图均来自运行中的隔离演示环境。

## 快速开始

### 用 Docker 启动正式实例

准备 Linux AMD64 或 ARM64 主机、Docker Engine、Compose v2.26+、Git、curl 和 SHA-256 工具。以下命令使用 [GHCR 多架构镜像](https://github.com/wosnxn123/MailHelm/pkgs/container/mailhelm)，启动 MailHelm 和 PostgreSQL 17。无需本地编译或登录。

```sh
git clone --depth 1 --branch v1.0.0 https://github.com/wosnxn123/MailHelm.git
cd MailHelm
./scripts/deploy.sh
docker compose exec mailhelm cat /var/lib/mailhelm/setup.token
```

也可以只下载 [Compose 部署包](https://github.com/wosnxn123/MailHelm/releases/download/v1.0.0/mailhelm-1.0.0-compose.tar.gz) 和 [SHA256SUMS](https://github.com/wosnxn123/MailHelm/releases/download/v1.0.0/SHA256SUMS)，按 [Docker 指南](DOCKER.md) 校验并解压。脚本优先复用本地镜像或拉取 `ghcr.io/wosnxn123/mailhelm:1.0.0`。若 GHCR 不可达，会按架构下载同版本的 GitHub Release 镜像，校验 SHA-256 后导入。

打开 <http://127.0.0.1:8080>，用初始化令牌创建首位管理员。请在可信终端查看令牌。初始没有预设账号或密码。数据库和密钥保存在独立的命名卷。

1. **发件域名**　登记服务商已授权的域并检查 SPF、DKIM、DMARC 记录。
2. **发送通道**　填写上游 SMTP 连接信息，执行 TLS 和认证测试，设置通道限额。
3. **应用接入**　选择允许使用的域名，保存仅显示一次的 SMTP 密码与 API 密钥。
4. **路由规则**　预演正常和故障场景，核对发布影响，再发布所需规则。默认规则也可直接使用。
5. **运行概览**　向自己控制的测试邮箱发送一封真实测试邮件，打开追踪详情查看结果。

> 默认仅绑定本机。远程使用前请配置 HTTPS 和 Secure Cookie。应用通过 SMTP 登录还需安装 STARTTLS 证书。**将原始 `master.key` 与数据库备份分开保存**，丢失主密钥会导致数据无法解密。详见[运维手册](docs/operations.md)。

### 试用本地演示

本地准备 Go 1.26、Node.js 24、npm、Make 和 Docker。已有专用演示数据库时，可通过 `MAILHELM_DEMO_URL` 指定 PostgreSQL 连接，无需 Docker。

```sh
git clone https://github.com/wosnxn123/MailHelm.git
cd MailHelm
make demo
```

打开 <http://127.0.0.1:8081>，进入「路由规则 → 路由预演」，切换主通道故障、限额用尽和最终回复超时场景。演示环境使用虚构数据，模拟发信、DNS 和通知，**不会向外部邮箱发送邮件**。默认临时数据库会在按 Ctrl+C 退出后移除。自行提供的演示数据库会保留数据。

## 核心能力

| 场景 | MailHelm 1.0 |
| --- | --- |
| 应用接入 | SMTP AUTH、STARTTLS、HTTP Bearer、幂等提交、应用级域名和来源网络限制 |
| 通道调度 | 优先级、加权或成本策略，秒至月额度、并发限制、故障切换、熔断与恢复 |
| 配置变更 | 规则草稿、只读预演、发布影响、版本历史、回滚。排队中的邮件保留原规则 |
| 投递可靠性 | 加密 MIME、按收件人独立投递、超时退避、有效期、结果未知保护、重启恢复 |
| 排查异常 | 邮件与投递 ID 搜索、通道跳过原因、配额快照、协议阶段、批量操作预览 |
| 投递结果 | 签名回执、事件去重、永久退信与投诉抑制。支持受信任的服务商事件适配器 |
| 管理与监控 | 三种角色、TOTP、操作审计、HTTPS / Slack 告警、用量与成本估算、Prometheus 指标 |

### 先预演，再发布

使用实际通道配置和当前额度，或人为设定故障场景，查看预计的发送路径。预演不会入队，也不会占用通道配额。

![MailHelm 路由预演，主通道进入冷却后选择备用通道](docs/assets/simulation.png)

<details>
<summary><strong>查看邮件轨迹、深色主题和移动端</strong></summary>

#### 逐收件人追踪

![从邮件列表查看投递 ID、规则与时间线](docs/assets/trace.png)

#### 深色主题

![英文深色主题概览](docs/assets/overview-dark.png)

#### 手机界面

<p align="center">
  <img src="docs/assets/mobile-home.png" width="38%" alt="手机运行概览">
  <img src="docs/assets/mobile-routing.png" width="38%" alt="手机路由预演">
</p>

#### 初始化

![初始化 MailHelm 的首位管理员](docs/assets/setup.png)
</details>

## 接入示例

已有应用可以沿用 SMTP 邮件库。默认提交端口为 `2525`，应用 ID 作为用户名，使用应用专属 SMTP 密码。HTTP 发送和查询接口使用单独的 API 密钥。

```sh
# 密钥由服务端环境变量 MAILHELM_API_KEY 提供。替换为自己的网关、授权域和测试邮箱。
export MAILHELM_URL='https://mail.example.com'
export MAILHELM_FROM='orders@team.example'
export MAILHELM_TO='customer@example.net'
export MAILHELM_IDEMPOTENCY_KEY='order-1001'
python3 examples/send.py
```

返回 `{"id":"…","replay":false}` 和 HTTP `202` 表示已持久化入队。使用 `GET /api/v1/messages/{id}` 查询每位收件人的任务状态。上游接收、收件服务器确认和用户阅读是三个不同阶段，MailHelm 不推断收件箱位置或阅读情况。

[cURL](examples/send.sh) · [Python](examples/send.py) · [Node.js](examples/send.mjs) · [Go](examples/go/main.go) · [Java](examples/Send.java) · [PHP](examples/send.php) · [SMTP](examples/smtp_send.py) · [签名回执](examples/receipt.py)

每封邮件限制 10 MiB、50 位信封收件人。HTTP 支持纯文本和 HTML。附件请使用 SMTP。HTTP 同一请求中的多个收件地址会出现在 To 头，涉及隐私时请分开提交。

## 本地验证

在网关、PostgreSQL 和模拟 SMTP 服务共用两个逻辑 CPU 的环境中，每秒提交 30 封约 10 KiB 的单收件人邮件，持续 30 分钟。54,000 封全部接收，入队延迟 P95 为 3.43 ms。此结果仅反映本地受控环境，公网投递速度取决于服务商和网络。[查看测试方法、故障演练与未覆盖范围](docs/validation.md)。

## 架构与开发

```text
应用 ── SMTP / HTTP ──→ MailHelm ──→ PostgreSQL 持久队列
                           ↑                 ↓
                    React 管理控制台    按收件人调度
                           ↑                 ↓
                      事件与告警 ←──── 已授权 SMTP 通道
```

服务端采用 Go，控制台使用 React、TypeScript、Vite、TanStack Query 和 i18next。构建后把前端静态资源嵌入同一个二进制文件。单工作空间适合一个团队管理多个业务应用。MailHelm 依赖上游 SMTP 服务商完成公网转发，域名验证和 DKIM 签名由服务商侧配置。

```sh
make build       # 生成 bin/mailhelm
make checks      # 单元测试、类型检查、Go 测试和 vet
make race        # Go 竞态检测
make examples    # 本地模拟收件服务验证接入示例
make e2e         # Chromium 中运行端到端测试
make up-local    # 从源码构建 Docker 镜像并启动
make package     # Linux amd64 / arm64 原生归档与 SHA256SUMS
make package-compose  # 生成独立的 Docker Compose 部署包
```

集成测试使用专用的 `MAILHELM_TEST_DATABASE_URL`。未指定时普通 Go 测试会跳过数据库场景。浏览器、示例和长时间负载测试的依赖与复现命令见[验证记录](docs/validation.md)。

- [Docker 镜像下载与离线安装](DOCKER.md) · [Linux 二进制包安装](BINARY.md)
- [部署、监控、备份与升级](docs/operations.md)
- [接口约定与错误处理](docs/api.md) · [OpenAPI 3.1](docs/openapi.yaml)
- [最初的设计提案](docs/design.md) · [早期离线原型](docs/console.html)
- [第三方组件与许可声明](THIRD_PARTY_NOTICES.md)

设计参考了 [SMTP-Switch](https://github.com/saderi/SMTP-Switch) 的多通道 SMTP 网关思路。
