# 构建上下文为项目根目录：docker build -f deploy/Dockerfile .

# ---------- 前端 ----------
FROM node:24-alpine AS frontend
WORKDIR /src/frontend
# 与本地开发一致的 pnpm 版本，保证 lockfile 兼容
RUN corepack enable && corepack prepare pnpm@10.31.0 --activate
COPY frontend/package.json frontend/pnpm-lock.yaml ./
RUN pnpm install --frozen-lockfile
COPY frontend/ ./
RUN pnpm build

# ---------- 后端（内嵌前端，纯 Go 编译，不依赖 CGO） ----------
FROM golang:1.26-alpine AS backend
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY --from=frontend /src/frontend/dist/ ./internal/web/dist/
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X berthport/internal/api.Version=${VERSION}" \
    -o /out/berthport ./cmd/berthport

# ---------- 运行 ----------
FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata \
    && addgroup -S berthport \
    && adduser -S -G berthport -h /data berthport \
    && mkdir -p /data \
    && chown berthport:berthport /data
COPY --from=backend /out/berthport /usr/local/bin/berthport

ENV BERTHPORT_HOST=0.0.0.0 \
    BERTHPORT_PORT=8686 \
    BERTHPORT_DATA_DIR=/data \
    TZ=Asia/Shanghai

USER berthport
WORKDIR /data
VOLUME ["/data"]
EXPOSE 8686

HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
    CMD wget -qO- "http://127.0.0.1:${BERTHPORT_PORT}/api/v1/healthz" > /dev/null || exit 1

ENTRYPOINT ["berthport"]
