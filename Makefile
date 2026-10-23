# Go 由 vfox 管理，需要登录 shell 才能定位；swag / sqlc 位于 GOPATH/bin
SERVER := apps/server
GO_BIN := $(shell bash -lc 'dirname "$$(command -v go)"' 2>/dev/null | tail -1)
GOBIN  := $(shell bash -lc 'go env GOPATH' 2>/dev/null | tail -1)/bin
export PATH := $(GO_BIN):$(GOBIN):$(PATH)

.PHONY: gen-client migrate-up migrate-down migrate-new migrate-version install dev-web build-web swag sqlc tidy build-server run-server dev-server test-server vet-server

install:
	pnpm install

dev-web:
	pnpm dev:web

build-web:
	pnpm build:web

swag:
	cd $(SERVER) && swag init -g cmd/hub/main.go -o docs --parseDependency=false

sqlc:
	cd $(SERVER) && sqlc generate

tidy:
	cd $(SERVER) && go mod tidy

# 版本号：默认取 git describe；可覆盖：make build-server VERSION=v1.2.3
VERSION    ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo v0.0.0)
COMMIT     ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_TIME ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS    := -X aione-llm-hub/server/internal/pkg/buildinfo.Version=$(VERSION) \
              -X aione-llm-hub/server/internal/pkg/buildinfo.Commit=$(COMMIT) \
              -X aione-llm-hub/server/internal/pkg/buildinfo.BuildTime=$(BUILD_TIME)

build-server:
	cd $(SERVER) && go build -ldflags "$(LDFLAGS)" -o bin/hub ./cmd/hub

# 用法：make run-server APP_ENV=local-dev
run-server:
	cd $(SERVER) && APP_ENV=$(APP_ENV) go run ./cmd/hub

# 热重载：go 文件变化后自动重新编译并重启；用法：make dev-server APP_ENV=local-dev
dev-server:
	cd $(SERVER) && APP_ENV=$(APP_ENV) go run github.com/air-verse/air@latest -c .air.toml

test-server:
	cd $(SERVER) && go test ./...

vet-server:
	cd $(SERVER) && go vet ./...

# 迁移：make migrate-up APP_ENV=local-dev；回退 make migrate-down APP_ENV=local-dev N=1
# 新建：make migrate-new NAME=add_xxx APP_ENV=local-dev
migrate-up:
	cd $(SERVER) && APP_ENV=$(APP_ENV) go run ./cmd/migrate up

migrate-down:
	cd $(SERVER) && APP_ENV=$(APP_ENV) go run ./cmd/migrate down $(N)

migrate-new:
	cd $(SERVER) && APP_ENV=$(APP_ENV) go run ./cmd/migrate new $(NAME)

migrate-version:
	cd $(SERVER) && APP_ENV=$(APP_ENV) go run ./cmd/migrate version

# 由 swagger.json 生成前端 TypeScript 类型（需先 make swag）
gen-client:
	pnpm --filter @aione/web gen:api
