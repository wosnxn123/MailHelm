# MailHelm 1.0 验证记录

本次验证使用独立 PostgreSQL 库、本机 Chromium 和回环 SMTP 模拟服务。未连接生产数据库，未向外部邮箱发送测试邮件。测试所用的示例域名、收件地址、用户和密钥均与部署环境分离。

## 环境与覆盖

| 项目 | 验证内容 |
| --- | --- |
| 源码构建 | 从 Git 索引导出干净目录，使用空 Go 模块缓存和空 npm 缓存。Go 1.26.12、Node.js 24.22.2、npm 11.19.1，安装锁定的依赖并构建内嵌控制台 |
| 服务端 | 19 项常规 Go 测试，包含 PostgreSQL 17.12 集成场景。另行运行竞态检测、`go vet`、`go mod verify` |
| 控制台 | 16 项 Vitest 测试、TypeScript 类型检查、生产构建和格式检查。七套语言资源各 565 项，校验词条、变量和浏览器语言选择 |
| 浏览器 | Chromium 156，15 项 Playwright 测试。包含首次初始化、真实管理接口、模拟投递、规则预演、发布、回滚、邮件追踪、配额快照、导出原文、重新登录、主题与语言持久化、事件流断开重连和本地存储不可用 |
| 响应式 | 在 320 至 1440 像素的多组窗口检查 14 个主页面。另以 320 像素分别检查 7 种语言，未发现整页横向溢出 |
| 客户端 | cURL 8.14、Python 3.12、Node.js 24、Go 1.26、Java 21、PHP 8.4。六个 HTTP 客户端交叉重放相同幂等请求，另测 Python STARTTLS 和签名回执，共 8 项 |
| 部署工具 | Compose v2.26 发布与本地构建配置、初始化脚本权限与重复执行、ShellCheck、actionlint、OpenAPI 3.1 结构校验 |
| 发布包 | Linux amd64 本机执行，Linux arm64 使用 QEMU 10.0 用户态模拟。两个包均以非 root UID 10001 完成数据库初始化、健康检查、前端资源加载、账号配置、邮件提交与重启验证 |

### Docker 发布验证

[手动 Docker 构建](https://github.com/wosnxn123/MailHelm/actions/workflows/docker.yml) 在 Linux AMD64 和 ARM64 原生运行器上各自构建、导出并重新导入镜像。`scripts/verify-docker.py` 使用解压后的 Compose 部署包，创建随机项目和独立卷，逐项检查以下行为。

- 本机端口绑定、数据库隔离、非 root 身份、主密钥权限、健康状态、内嵌控制台脚本以及 TLS 前的 SMTP 认证限制。
- 创建管理员，移除并重建容器，核对原密钥和管理员登录。把数据库备份恢复到新卷，安装原始主密钥，检查会话排除、迁移与再次登录。
- 两个平台均通过后，`publish` 模式才会组合并推送多架构索引。`verify-release` 模式从公开 Release 重新下载部署包和镜像，并匿名拉取 GHCR 镜像，比较同架构镜像 ID。各次运行结果可在上面的 GitHub Actions 页面查看。

## 故障与恢复

- **主通道暂时失败**。本地 SMTP 模拟主通道返回临时错误，备用通道收到邮件。明确拒收的收件人和已被接收的收件人互不影响。
- **进程被强制结束**。分别在上游等待 DATA 正文时，以及已经收到结束标记、尚未发出最终回复时停止发布版进程。只在测试库中把租约到期时间提前，再用同一数据库与密钥重启。前者恢复并完成投递，后者转为 `unknown` 并暂停补发。在两个架构的四次演练中，每次模拟服务均只收到一份完整邮件。HTTP 重放沿用原 ID。
- **数据库拒绝写入**。在隔离 schema 的事件写入阶段注入 PostgreSQL `53100`（disk full）。HTTP 返回 503，SMTP 返回 451，事务未留下消息、正文、收件人任务或事件。移除模拟故障后，使用原幂等键再次提交成功。本项用错误注入验证事务回滚，未实际耗尽磁盘。
- **配额和有效期**。验证滚动窗口、账期跨月和时区边界、并行预留、授权撤销、邮件过期、冷却恢复和原文清理。20 个并发相同幂等请求中，只有一个创建新消息。
- **备份恢复**。原生 PostgreSQL 模式从演示数据库导出并恢复到全新空库。核对 55,182 条消息、14 条仍保留的加密正文和 0 个登录会话。无关 schema 已排除。原密钥通过启动校验，错误主密钥被拒。脚本拒绝覆盖同名归档及恢复到非空目标。

## 持续负载

测试以固定到达节奏调用 `POST /api/v1/send`。每次使用独立幂等键，单收件人，正文编码后整封邮件平均 10,247 字节。HTTP 客户端、网关、8 个发送工作协程、本地 SMTP 模拟服务和专用 PostgreSQL 进程共享两个逻辑 CPU。PostgreSQL 通过 Unix socket 连接，`fsync` 与 `synchronous_commit` 均开启，`shared_buffers=128MB`，`work_mem=4MB`。Go 使用 `GOMAXPROCS=2`、`GOMEMLIMIT=512MiB`。宿主环境内存上限 32 GiB，未限定整机为 4 GiB。

统计从发出请求到读取完整 HTTP 答复的延迟。测试逐一核对已返回的消息 ID、数据库记录、上游接收结果和模拟服务收到的邮件总数。结束耗时包含排空、读取记录和核对 ID 的时间。

**每秒 30 封，连续 30 分钟**。提交 54,000 封，HTTP 确认 54,000 封，模拟上游接收 54,000 封，错误 0，所有已确认 ID 均有对应记录。入队 P50 为 1.82 ms，**P95 为 3.43 ms**，P99 为 5.67 ms，最大值为 90.77 ms。最后一次提交后排空及核对用时 146 ms。结束前采样的 Go 测试进程常驻内存高水位为 31,872 KiB，包含压测客户端与模拟收件端，未计 PostgreSQL 及内核缓存。

这轮长测包含配额快照记录。随后完善了 HTTP 请求类型检查、存储错误返回和界面本地化，最终构建再次进行了下述短时验证。

最终构建还在另一对逻辑 CPU 和独立 PostgreSQL 实例上进行了 2 分钟短时测试。每秒提交 120 封，共 14,400 封，模拟上游接收 14,400 封，错误 0。入队 P50 为 1.74 ms，P95 为 3.68 ms，P99 为 7.85 ms，最大值为 50.06 ms。最后一次提交后排空及核对用时 121 ms。

结果描述本机回环、单通道、无外部网络延迟和无限通道配额的受控场景。真实容量还取决于 PostgreSQL 存储、服务商响应与限额、TLS、附件大小、网络距离和重试率。接入生产前请用代表性邮件和自有测试通道重新测量。

## 复现

需要一个允许创建 schema 的专用测试数据库。测试会创建随机命名的隔离 schema 并在结束后清理。连接信息由环境提供。不要把生产库地址赋给测试变量。

```sh
export MAILHELM_TEST_DATABASE_URL='postgresql://tester@localhost/mailhelm_test?sslmode=disable'
make build
make checks
make race
make examples
```

`make examples` 需要上表中的六套客户端运行环境。PHP 需要 ext-curl，Java 需 JDK，cURL 需 8.3 或更高版本。Go 竞态检查需要受支持的编译器与 C 工具链。

```sh
# 指定系统已安装的 Chromium 或在 web 目录执行 npx playwright install chromium
CHROMIUM_PATH=/usr/bin/chromium make e2e

# 持续负载。请为测试数据、临时文件和 WAL 预留充足磁盘空间。
GOMAXPROCS=2 GOMEMLIMIT=512MiB MAILHELM_LOAD_RATE=30 MAILHELM_LOAD_SECONDS=1800 \
  go test -count=1 -timeout=40m -v ./internal/core -run '^TestSustainedDelivery$'
```

要复现 CPU 约束，使用独立测试数据库实例，把数据库和测试进程的 CPU 亲和性都限制在相同的两个可用逻辑 CPU。仅设置 `GOMAXPROCS` 不会限制数据库进程。`MAILHELM_LOAD_SECONDS` 可先设为 30 快速检查环境。

```sh
make package
(cd artifacts && sha256sum -c SHA256SUMS)
make package-compose
POSTGRES_PASSWORD=compose-validation docker compose config --quiet
POSTGRES_PASSWORD=compose-validation docker compose -f compose.yaml -f compose.build.yaml config --quiet
actionlint .github/workflows/docker.yml
# 在带 Docker 的主机上验证公开发行包，测试只清理临时项目和测试卷
python3 scripts/verify-docker.py artifacts/mailhelm-1.0.0-compose.tar.gz --from-release
shellcheck scripts/*.sh examples/send.sh
openapi-spec-validator docs/openapi.yaml
```

`make package` 使用 GNU tar 和 `sha256sum`。归档使用固定所有者、排序和时间戳，可用 `SOURCE_DATE_EPOCH` 指定构建时间。本次工作目录与干净导出目录独立构建的两个架构归档，其 SHA-256 分别一致。普通 `go test ./...` 没有数据库地址时跳过集成测试，浏览器、客户端和持续负载测试均需单独启用。

## 未覆盖范围

本地环境只验证 Compose 配置和原生发布包。容器启动与恢复检查在 GitHub 托管的 Linux 运行器执行。未核验真实服务商发信、公共 DNS、外部 Webhook、云服务计费或公网证书部署。界面测试验证布局和核心交互，未做完整无障碍认证或七种语言的母语人工审校。
