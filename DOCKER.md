# MailHelm 1.0.0 · Docker

[GitHub Release](https://github.com/wosnxn123/MailHelm/releases/tag/v1.0.0) · [GHCR](https://github.com/wosnxn123/MailHelm/pkgs/container/mailhelm) · [English](#english) · [运维与恢复](docs/operations.md) · [接入示例](examples/)

支持 Linux AMD64 和 ARM64。镜像包含网关和七种语言的控制台。部署包提供 Compose 配置、安装和备份脚本、接入示例与文档。PostgreSQL 17 使用独立的官方镜像。宿主机需要 Docker Engine、Docker Compose v2.26 或更新版本、POSIX Shell、curl、tar 和 SHA-256 校验工具。无需安装 Go 或 Node.js。

## 首次安装

已解压部署包或已克隆仓库时，可跳过下载步骤，从 `compose.yaml` 所在目录运行 `./scripts/deploy.sh`。首次从 GitHub 下载时，在一个新的空目录执行以下命令。

```sh
set -e
base=https://github.com/wosnxn123/MailHelm/releases/download/v1.0.0
curl -fLsS "$base/mailhelm-1.0.0-compose.tar.gz" -o mailhelm-1.0.0-compose.tar.gz
curl -fLsS "$base/SHA256SUMS" -o SHA256SUMS
grep '  mailhelm-1\.0\.0-compose\.tar\.gz$' SHA256SUMS | sha256sum -c -
tar -xzf mailhelm-1.0.0-compose.tar.gz
cd mailhelm
```

```sh
./scripts/deploy.sh
docker compose ps
curl -fsS http://127.0.0.1:8080/healthz
docker compose exec mailhelm cat /var/lib/mailhelm/setup.token
```

初始化脚本会创建权限为 `0600` 的 `.env`，重复运行不会更换密码。安装脚本优先使用本机镜像或从 GHCR 拉取，并等待两个容器健康。拉取失败时会按 Docker 服务端架构下载公开发行包，验证 SHA-256 后导入。打开 <http://127.0.0.1:8080>，使用最后一条命令显示的令牌创建管理员。只在可信终端读取令牌。

| 用途 | 命令 |
| --- | --- |
| 首选本机镜像或 GHCR，拉取失败时尝试同版本的 GitHub Release | `./scripts/deploy.sh` |
| 直接使用公开发布包，跳过 GHCR 登录 | `./scripts/deploy.sh --from-release` |
| 只准备镜像与配置，恢复数据库前不启动服务 | `./scripts/deploy.sh --from-release --image-only` |
| 查看状态和最近的日志 | `docker compose ps` 和 `docker compose logs --tail 100 mailhelm` |
| 停止容器并保留数据 | `docker compose down` |
| 使用本地镜像重新启动 | `docker compose up -d --wait` |

## 镜像与离线安装

GHCR 多架构标签为 `ghcr.io/wosnxn123/mailhelm:1.0.0`、`:v1.0.0` 和 `:latest`。生产部署建议锁定明确版本。[公开镜像](https://github.com/wosnxn123/MailHelm/pkgs/container/mailhelm) 支持匿名拉取。若希望手动操作，可以运行以下命令。

```sh
./scripts/init.sh
docker pull ghcr.io/wosnxn123/mailhelm:1.0.0
docker compose up -d --wait
```

无法连接 GHCR 时，可使用公开的 [AMD64 镜像](https://github.com/wosnxn123/MailHelm/releases/download/v1.0.0/mailhelm-1.0.0-docker-linux-amd64.tar.gz) 或 [ARM64 镜像](https://github.com/wosnxn123/MailHelm/releases/download/v1.0.0/mailhelm-1.0.0-docker-linux-arm64.tar.gz)。文件名含 `-docker-` 的归档可由 `docker load` 直接读取。其他 `-linux-` 归档为原生二进制包。

完全离线时，在联网主机准备与目标主机架构相同的两份镜像。把 Compose 部署包、MailHelm 镜像、`SHA256SUMS`、PostgreSQL 镜像和它的校验文件传到目标机的空目录。下例使用 GNU coreutils，ARM 服务器将 `amd64` 改为 `arm64`。

```sh
# 联网主机
set -e
arch=amd64
base=https://github.com/wosnxn123/MailHelm/releases/download/v1.0.0
for file in SHA256SUMS mailhelm-1.0.0-compose.tar.gz "mailhelm-1.0.0-docker-linux-$arch.tar.gz"; do
  curl -fLsS "$base/$file" -o "$file"
done
docker pull --platform "linux/$arch" postgres:17-bookworm
docker image save -o postgres.tar postgres:17-bookworm
sha256sum postgres.tar > postgres.sha256
```

```sh
# 离线主机
set -e
arch=amd64
grep '  mailhelm-1\.0\.0-compose\.tar\.gz$' SHA256SUMS | sha256sum -c -
grep "  mailhelm-1\.0\.0-docker-linux-$arch\.tar\.gz$" SHA256SUMS | sha256sum -c -
sha256sum -c postgres.sha256
docker image load -i postgres.tar
docker image load -i "mailhelm-1.0.0-docker-linux-$arch.tar.gz"
tar -xzf mailhelm-1.0.0-compose.tar.gz
cd mailhelm
./scripts/init.sh
docker compose up -d --pull never --wait
```

## 配置、备份与升级

- **端口**　默认只在 `127.0.0.1` 提供 HTTP `8080` 和 SMTP `2525`，数据库不会映射到宿主机。可在安装前先运行 `./scripts/init.sh`，编辑 `.env` 中的 `MAILHELM_HTTP_PORT` 和 `MAILHELM_SMTP_PORT`。远程访问建议通过 SSH 隧道或 HTTPS 反向代理。
- **证书**　启用 HTTPS 后设置 `MAILHELM_SECURE_COOKIES=1`。SMTP 认证需要 STARTTLS，证书链和私钥放入 `certificates/`，容器内 UID 10001 必须可读。见[证书与代理配置](docs/operations.md#3-https-和-starttls)。
- **持久化**　保留 Compose 项目名和 `postgres`、`keys` 卷。先备份数据库，另存原始 `master.key`，再更新。目录名更改可能令 Compose 使用另一套卷。不要使用 `docker compose down -v`。
- **升级**　先看目标版本的发布说明，核对新配置和迁移要求。保留原来的 `.env` 和证书，在原项目中更新部署文件并执行 `./scripts/deploy.sh`。若配置了 `MAILHELM_IMAGE`，同时改成目标镜像。脚本只对官方 `X.Y.Z` 标签执行 GitHub 下载回退。自定义仓库或摘要按原设置拉取。
- **回退**　确认数据库格式兼容后切回上个版本镜像。若格式不兼容，从备份恢复匹配的数据库与主密钥。恢复后先核对可能已投递的任务，再启用调度。详见[备份与恢复](docs/operations.md#6-备份和恢复)。

## English

Use a Linux AMD64 or ARM64 Docker host with Compose v2.26+, a POSIX shell, curl, tar and a SHA-256 utility. Download the [Compose bundle](https://github.com/wosnxn123/MailHelm/releases/download/v1.0.0/mailhelm-1.0.0-compose.tar.gz) and [checksums](https://github.com/wosnxn123/MailHelm/releases/download/v1.0.0/SHA256SUMS) into an empty directory. Verify and extract the bundle with the first command block above. From the extracted `mailhelm` directory or a source checkout, run the following commands.

```sh
./scripts/deploy.sh --from-release
docker compose exec mailhelm cat /var/lib/mailhelm/setup.token
```

The installer selects the Docker server architecture, verifies the public GitHub Release archive, loads the image and waits for MailHelm and PostgreSQL 17 to become healthy. Open <http://127.0.0.1:8080> with the setup token on a trusted device. The default `./scripts/deploy.sh` reuses a local image or pulls the public GHCR image first and falls back to the public archive for pinned official versions. Add `--image-only` to prepare the image without starting either service.

For an air-gapped installation, transfer the architecture-specific `-docker-` archive, the Compose bundle, `SHA256SUMS` and a matching `postgres:17-bookworm` Docker archive from a trusted online host. Verify both archives and the bundle, load both images with `docker image load -i`, run `./scripts/init.sh` and start with `docker compose up -d --pull never --wait`.

The HTTP and SMTP listeners bind to loopback by default. Configure HTTPS, secure cookies and SMTP STARTTLS before opening access. Preserve the project name, `.env`, certificates, database and key volumes on upgrades. Store the original master key separately from database backups. See the [English guide](https://github.com/wosnxn123/MailHelm/blob/v1.0.0/README.en.md) for client configuration and recovery.
