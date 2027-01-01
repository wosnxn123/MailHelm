# syntax=docker/dockerfile:1
FROM node:24-bookworm-slim AS console
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM golang:1.26-bookworm AS gateway
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/embed.go web/
COPY web/static/index.html web/static/
COPY --from=console /src/web/static/dist/ web/static/dist/
RUN CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags="-s -w" -o /mailhelm ./cmd/mailhelm

FROM debian:bookworm-slim
ARG VERSION=1.0.0
ARG REVISION=local
LABEL org.opencontainers.image.title="MailHelm" \
      org.opencontainers.image.description="Self-hosted SMTP and HTTP email gateway with a multilingual operations console" \
      org.opencontainers.image.source="https://github.com/wosnxn123/MailHelm" \
      org.opencontainers.image.url="https://github.com/wosnxn123/MailHelm" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${REVISION}"
RUN groupadd --gid 10001 mailhelm && useradd --uid 10001 --gid 10001 --shell /usr/sbin/nologin --home-dir /var/lib/mailhelm mailhelm \
    && install -d -m 0700 -o 10001 -g 10001 /var/lib/mailhelm
COPY --from=gateway /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --chmod=0755 --from=gateway /mailhelm /usr/local/bin/mailhelm
COPY THIRD_PARTY_NOTICES.md /usr/share/doc/mailhelm/
COPY third_party/licenses/ /usr/share/doc/mailhelm/third_party/licenses/
ENV MAILHELM_DATA_DIR=/var/lib/mailhelm MAILHELM_HTTP_ADDR=:8080 MAILHELM_SMTP_ADDR=:2525
USER 10001:10001
EXPOSE 8080 2525
HEALTHCHECK --start-period=30s --interval=15s --timeout=5s --retries=3 CMD ["mailhelm","health"]
ENTRYPOINT ["mailhelm"]
