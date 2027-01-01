# MailHelm 1.0 · Linux

本文适用于 [v1.0.0](https://github.com/wosnxn123/MailHelm/releases/tag/v1.0.0) 中的 `mailhelm-1.0.0-linux-*.tar.gz`。文件名含 `-docker-` 的归档请按 [Docker 指南](https://github.com/wosnxn123/MailHelm/blob/v1.0.0/DOCKER.md) 导入。

安装包已包含网关和七种语言的控制台。使用前请从与发布包相同的可信来源取得 `SHA256SUMS`，在归档所在目录运行 `sha256sum -c --ignore-missing SHA256SUMS`。选择与机器匹配的 `linux-amd64` 或 `linux-arm64` 包。

## 试用

在解压目录运行 `./scripts/demo.sh`。默认使用 Docker 启动临时 PostgreSQL 17，也可通过 `MAILHELM_DEMO_URL` 指向专用的空演示数据库。打开 <http://127.0.0.1:8081>。演示无需登录，使用虚构数据且不会对外发信。请勿将演示端口开放到公网。

## 正式运行

1. 为 MailHelm 创建专用 PostgreSQL 17 数据库。以非 root 用户运行，设置 `DATABASE_URL` 和可持久保存的 `MAILHELM_DATA_DIR`。本机需安装系统 CA 证书。
2. 执行 `./bin/mailhelm migrate` 检查数据库并创建初始密钥。单独备份数据目录下的 `master.key`。
3. 运行 `./bin/mailhelm`，打开 <http://127.0.0.1:8080>。使用数据目录的 `setup.token` 创建管理员。默认配置仅监听回环地址。
4. 安装证书后启用 HTTPS 和 SMTP STARTTLS。登记发件域、发送通道和应用，再用自有测试邮箱验证配置。

[部署与恢复](./docs/operations.md) · [HTTP 和 SMTP API](./docs/api.md) · [OpenAPI 3.1](./docs/openapi.yaml) · [示例](./examples/) · [第三方声明](./THIRD_PARTY_NOTICES.md) · [GitHub](https://github.com/wosnxn123/MailHelm)

## Quick start

The console and all language packs are embedded in `bin/mailhelm`. Use `./scripts/demo.sh` for a loopback-only sandbox with Docker or a dedicated `MAILHELM_DEMO_URL`. For a live instance, supply a dedicated PostgreSQL 17 `DATABASE_URL` and a persistent `MAILHELM_DATA_DIR`. Run `./bin/mailhelm migrate`, back up `master.key` separately and start `./bin/mailhelm`. Open <http://127.0.0.1:8080> with the token from `setup.token`. Set up HTTPS and SMTP STARTTLS before admitting clients. [English guide](https://github.com/wosnxn123/MailHelm/blob/main/README.en.md)
