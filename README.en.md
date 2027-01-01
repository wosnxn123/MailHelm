<div align="center">
  <img src="web/public/mark.svg" width="74" height="74" alt="MailHelm">
  <h1>MailHelm</h1>
  <p><strong>Follow each email from submission to its last confirmed outcome.</strong></p>
  <p>Self-hosted outbound email gateway with SMTP submission, HTTP APIs and an embedded operations console.</p>
  <p><a href="README.md">简体中文</a> · English · <a href="https://github.com/wosnxn123/MailHelm/releases/tag/v1.0.0">Download v1.0.0</a> · <a href="https://github.com/wosnxn123/MailHelm/pkgs/container/mailhelm">Container image</a> · <a href="DOCKER.md#english">Docker</a> · <a href="docs/openapi.yaml">OpenAPI 3.1</a> · <a href="examples/">Client examples</a></p>
</div>

![English dashboard in dark mode with a rolling traffic chart and provider share](docs/assets/overview-dark.png)

Applications submit mail to one gateway. MailHelm stores the message in PostgreSQL, creates independent recipient tasks and routes them to your authorized SMTP providers. If one provider runs out of capacity, a rule can select another. If a connection drops after the end of DATA, MailHelm pauses retries for that recipient until the outcome is known.

The responsive console supports **English, 简体中文, 繁體中文, 日本語, Deutsch, Español and Français**. It provides light, dark and system themes, a language selector, time zone settings and live updates with a polling fallback.

## Run your own gateway with Docker

Use a Linux AMD64 or ARM64 host with Docker Engine, Compose v2.26+, Git, curl and a SHA-256 utility. This installs the prebuilt console and gateway alongside PostgreSQL 17. The installer pulls the public multi-platform image from GHCR. No registry login or local compilation is required.

```sh
git clone --depth 1 --branch v1.0.0 https://github.com/wosnxn123/MailHelm.git
cd MailHelm
./scripts/deploy.sh
docker compose exec mailhelm cat /var/lib/mailhelm/setup.token
```

For a smaller download, use the [standalone Compose bundle](https://github.com/wosnxn123/MailHelm/releases/download/v1.0.0/mailhelm-1.0.0-compose.tar.gz) and [SHA256SUMS](https://github.com/wosnxn123/MailHelm/releases/download/v1.0.0/SHA256SUMS). The [Docker guide](DOCKER.md#english) includes manual imports and air-gapped setup. The default image is `ghcr.io/wosnxn123/mailhelm:1.0.0`. If GHCR is unreachable, the installer downloads and verifies the matching Docker archive from GitHub Releases.

Read the token only on a trusted terminal. Visit <http://127.0.0.1:8080> and create the first administrator. The initialization script leaves any existing `.env` intact.

1. Register a sender domain already approved by your relay provider. The DNS tool looks for SPF, DKIM and DMARC TXT records. Configure signing and domain ownership with the provider.
2. Add an SMTP provider. Use STARTTLS or implicit TLS, set credentials and limits, then run the connection test.
3. Create an application and save its SMTP password and API key when displayed. Select allowed sender domains and optional source CIDRs.
4. Simulate the route. Review changes before publishing. Queued messages keep the original rule version.
5. Send a real test to a mailbox you control. Open the message details to see the selected provider, attempts, quota snapshots and last reply stage.

Both ports bind to the host loopback address by default. Put the HTTP endpoint behind HTTPS, forward the original Host, disable buffering for `/api/stream` and set `MAILHELM_SECURE_COOKIES=1`. When using a reverse proxy, apply client IP restrictions there, too. MailHelm checks the direct peer address.

SMTP submission on port 2525 requires STARTTLS by default. Mount the certificate chain and key under `certificates/`, set `MAILHELM_TLS_CERT` and `MAILHELM_TLS_KEY` to their paths under `/certificates/` and set `MAILHELM_SMTP_DOMAIN` to the client-facing hostname. UID 10001 must be able to read the files. Recreate the service after configuration changes.

## Try it locally

With Go 1.26, Node.js 24, npm, Make and Docker installed, run the following commands.

```sh
git clone https://github.com/wosnxn123/MailHelm.git
cd MailHelm
make demo
```

Open <http://127.0.0.1:8081>. Explore **Routing → Simulator**, change the provider failure scenario and inspect a delivery timeline. The sandbox uses synthetic data and simulates SMTP delivery, DNS checks and webhooks. It allows unauthenticated local access. Keep it on loopback.

By default the demo starts a disposable PostgreSQL 17 container. Ctrl+C removes it. To use an existing database instead, set `MAILHELM_DEMO_URL` to a **dedicated demo database**. In that mode, keep the demo database and its `MAILHELM_DEMO_DIR` together for future runs.

## Integrate an application

Use the application ID and SMTP password for PLAIN or LOGIN after STARTTLS. The HTTP API accepts a separate bearer key. Provide `MAILHELM_API_KEY` through your service's secret store, set the following environment variables, and substitute your authorized sender and test mailbox.

```sh
export MAILHELM_URL='https://mail.example.com'
export MAILHELM_FROM='orders@team.example'
export MAILHELM_TO='customer@example.net'
export MAILHELM_IDEMPOTENCY_KEY='order-1001'
node examples/send.mjs
```

[cURL 8.3+](examples/send.sh) · [Python 3](examples/send.py) · [Node.js 20+](examples/send.mjs) · [Go](examples/go/main.go) · [Java 17+](examples/Send.java) · [PHP 8.1+ with curl](examples/send.php) · [SMTP](examples/smtp_send.py) · [Receipt adapter](examples/receipt.py)

| Endpoint | Purpose |
| --- | --- |
| `POST /api/v1/send` | Queue text or HTML. HTTP 202 confirms a committed message. Reuse the same application, payload and idempotency key for a retry |
| `GET /api/v1/messages/{id}` | Read per-recipient status, attempts, reason and last update for the application |
| `POST /api/v1/receipts` | Accept signed delivery, permanent bounce and complaint events from a trusted adapter |
| `GET /healthz` | Check database connectivity and application version |
| `GET /metrics` | Prometheus gauges, available only with a separate `MAILHELM_METRICS_TOKEN` bearer value |

The encoded message limit is 10 MiB. Each request supports up to 50 recipients. All HTTP recipients appear in the To header. Submit separately when recipients need privacy. Use SMTP for attachments and custom MIME.

An `accepted` outcome means the relay accepted responsibility. A signed `delivered` event indicates acceptance at the destination server. Neither guarantees inbox placement or a read. Check the provider's records before resending an `unknown` result. SMTP cannot guarantee exactly-once delivery.

## Operate and recover

- Select providers by priority, stable weights or cost. Track concurrent sends and second, minute, hour, day and billing-month limits. Attempt reservations and cost estimates cover activity seen by MailHelm. Check actual bills with the provider.
- Use roles for administrators, operators and viewers. Enable TOTP for administrators. Application keys are hashed. MIME content and stored integration secrets are encrypted. Envelope metadata is searchable, so protect database access and backups.
- Keep the `postgres` and `keys` Compose volumes. Back up the database with `MAILHELM_BACKUP_MODE=compose ./scripts/database.sh backup /secure-backups/mailhelm.dump`. Store the **original** `/var/lib/mailhelm/master.key` separately. The inventory export omits secrets and cannot restore the gateway.
- Restore trusted archives into a fresh, empty database with the application stopped. Install the matching key and run `mailhelm migrate`. Reconcile pending sends against the old gateway and provider logs before starting a restored worker. A snapshot may predate successful delivery.
- A trusted adapter must authenticate provider events and map them to the `X-MailHelm-ID` delivery header. Sign the Unix timestamp, a dot and the exact body bytes with HMAC-SHA256. Follow the [API contract](docs/openapi.yaml) and [Python example](examples/receipt.py).

## Build and verify

In a source checkout, `make up-local` builds the image and starts both Compose services. `make package-compose` produces the standalone deployment bundle.

`make build` installs pinned frontend dependencies and produces `bin/mailhelm`. Set a dedicated PostgreSQL 17 `DATABASE_URL` and persistent `MAILHELM_DATA_DIR`, then run `bin/mailhelm migrate` and `bin/mailhelm`. The production process needs a CA trust store. `make package` creates [Linux amd64 and arm64 archives](BINARY.md) and checksums using GNU tar and sha256sum.

Use a separate `MAILHELM_TEST_DATABASE_URL` for integration tests. Each test creates and removes its own schema. Run `make checks`, `make race`, `make examples` and `make e2e`. Set `CHROMIUM_PATH` to an installed Chromium executable or install the Playwright browser in the web directory. The browser and delivery tests use a local SMTP sink.

[Operations guide (中文)](docs/operations.md) · [Validation notes (中文)](docs/validation.md) · [Third-party notices](THIRD_PARTY_NOTICES.md) · [Original design (中文)](docs/design.md)

MailHelm was inspired by the multi-provider routing model of [SMTP-Switch](https://github.com/saderi/SMTP-Switch).
