# HaloCanvas (哈喽画布) 生产多阶段单端口镜像（Go 1.26 云端商业后端 + Astro 官方网站 + React 19 Base UI 运营管理台 SPA）
# 构建启动（在项目根目录执行）：
#   docker compose --env-file .env.prod -f deploy/docker-compose.prod.yml up -d --build
ARG GOPROXY=https://goproxy.cn,direct
ARG NPM_REGISTRY=https://registry.npmmirror.com
ARG ALPINE_MIRROR=mirrors.aliyun.com

# ========== 阶段一：构建 Web 运营管理后台 SPA (/console/) ==========
FROM node:24-alpine AS fe
ARG NPM_REGISTRY
RUN npm config set registry $NPM_REGISTRY
WORKDIR /fe
COPY web/package.json web/package-lock.json ./
COPY web/vendor ./vendor
RUN npm ci --no-audit --no-fund --include=optional || npm install --no-audit --no-fund
COPY web/ ./
RUN npm run build

# ========== 阶段二：构建 Astro 官方网站与下载中心 (/) ==========
FROM node:24-alpine AS site
ARG NPM_REGISTRY
RUN npm config set registry $NPM_REGISTRY
WORKDIR /site
COPY website/package.json website/package-lock.json ./
RUN npm ci --no-audit --no-fund --include=optional || npm install --no-audit --no-fund
COPY website/ ./
RUN npm run build

# ========== 阶段二：编译 Go 1.26 原生商业后端二进制 ==========
FROM golang:1.26-alpine AS be
ARG GOPROXY
ENV GOPROXY=$GOPROXY
WORKDIR /be
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server

# ========== 阶段三：最小化安全运行镜像（非 root appuser 降权单端口运行）==========
FROM alpine:3.23 AS prod
ARG ALPINE_MIRROR
RUN sed -i "s/dl-cdn.alpinelinux.org/$ALPINE_MIRROR/g" /etc/apk/repositories \
    && apk add --no-cache ca-certificates tzdata curl su-exec
RUN adduser -D -u 10001 appuser && mkdir -p /app/storage && chown -R appuser:appuser /app/storage

COPY deploy/docker-entrypoint.sh /app/docker-entrypoint.sh
RUN sed -i 's/\r$//' /app/docker-entrypoint.sh && chmod +x /app/docker-entrypoint.sh

ENV TZ=Asia/Shanghai \
    APP_ENV=prod \
    HTTP_ADDR=:8080 \
    SITE_DIST_PATH=/app/site \
    SPA_DIST_PATH=/app/dist \
    UPLOAD_LOCAL_DIR=/app/storage

WORKDIR /app
COPY --from=be /out/server /app/server
COPY --from=fe /fe/dist /app/dist
COPY --from=site /site/dist /app/site

EXPOSE 8080
ENTRYPOINT ["/app/docker-entrypoint.sh"]
CMD ["/app/server"]
