# aione LLM Hub：前端构建 + 后端构建，最终镜像由后端同时托管前端静态资源。
# 构建：docker build -t aione-llm-hub .
# 运行见 docs/deploy.md；镜像不含数据库：一键部署（含内置 PostgreSQL）见 docker-compose.example.yml，
# 首次访问进入安装向导；也可使用已有的 PostgreSQL。

# ---- 1) 前端 ----
FROM node:24-alpine AS web
WORKDIR /src
RUN corepack enable
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
COPY apps/web/package.json apps/web/
RUN pnpm install --frozen-lockfile --filter @aione/web...
COPY apps/web apps/web
RUN pnpm --filter @aione/web build

# ---- 2) 后端 ----
FROM golang:1.26-alpine AS server
WORKDIR /src/apps/server
COPY apps/server/go.mod apps/server/go.sum ./
RUN go mod download
COPY apps/server ./
ARG VERSION=v0.0.0
ARG COMMIT=unknown
ARG BUILD_TIME=unknown
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w \
    -X aione-llm-hub/server/internal/pkg/buildinfo.Version=${VERSION} \
    -X aione-llm-hub/server/internal/pkg/buildinfo.Commit=${COMMIT} \
    -X aione-llm-hub/server/internal/pkg/buildinfo.BuildTime=${BUILD_TIME}" -o /out/hub ./cmd/hub \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate

# ---- 3) 运行镜像 ----
FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata \
 && addgroup -S app && adduser -S -G app app
WORKDIR /app
COPY --from=server /out/hub /out/migrate /app/
COPY apps/server/migrations /app/migrations
COPY apps/server/env /app/env
# 系统设置页面与首次安装向导会在此目录写入 settings.<APP_ENV>.json，需对运行用户可写
# （compose 把命名卷挂在此目录：首次挂载会继承本目录的内容与属主）
RUN chown app:app /app/env
COPY --from=web /src/apps/web/dist /app/web
ENV WEB_DIST_DIR=/app/web \
    MIGRATIONS_DIR=/app/migrations \
    ENV_DIR=/app/env \
    TZ=Asia/Shanghai
USER app
EXPOSE 40001
# APP_ENV 必须由运行方显式指定（local-dev / local-uat / local-prod / uat / prod），不提供默认值
ENTRYPOINT ["/app/hub"]
