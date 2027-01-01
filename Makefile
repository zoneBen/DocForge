# DocForge 单据坊 开发与构建入口
# 约定：所有命令均在仓库根目录执行（Windows 请使用 Git Bash / WSL）。
.DEFAULT_GOAL := help

SERVER_DIR  := server
DESKTOP_DIR := desktop
CONFIG_DEV  := ../deploy/env/config.dev.yaml

ifeq ($(OS),Windows_NT)
SERVER_BIN := docforge-server.exe
else
SERVER_BIN := docforge-server
endif

.PHONY: help server-run server-build server-test server-lint desktop-install desktop-dev \
        desktop-build desktop-typecheck desktop-test install-hooks

help: ## 显示帮助
	@awk 'BEGIN {FS = ":.*##"; printf "\nDocForge targets:\n\n"} /^[a-zA-Z0-9_.-]+:.*##/ {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}' $(MAKEFILE_LIST)
	@echo ""

server-run: ## 启动 Go 服务端（读取 deploy/env/config.dev.yaml，先确保 MySQL 3308 在运行）
	cd $(SERVER_DIR) && go run ./cmd/docforge-server --config $(CONFIG_DEV)

server-build: ## 静态编译服务端到 .runtime/
	@mkdir -p .runtime
	cd $(SERVER_DIR) && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o ../.runtime/$(SERVER_BIN) ./cmd/docforge-server

server-test: ## 运行服务端单元测试
	cd $(SERVER_DIR) && go test ./...

server-lint: ## gofmt 检查 + go vet
	@cd $(SERVER_DIR) && files=$$(gofmt -l .); if [ -n "$$files" ]; then echo "[lint] gofmt needed:"; echo "$$files"; exit 1; fi
	cd $(SERVER_DIR) && go vet ./...

desktop-install: ## 安装桌面端依赖
	pnpm -C $(DESKTOP_DIR) install

desktop-dev: ## 启动 Tauri 桌面端开发模式
	pnpm -C $(DESKTOP_DIR) tauri dev

desktop-browser-dev: ## 仅启动 Vite 浏览器调试模式（http://127.0.0.1:1420）
	pnpm -C $(DESKTOP_DIR) dev

desktop-typecheck: ## 桌面端 TypeScript 类型检查
	pnpm -C $(DESKTOP_DIR) typecheck

desktop-test: ## 桌面端单元测试（vitest）
	pnpm -C $(DESKTOP_DIR) test

desktop-build: ## 构建桌面端安装包（Tauri NSIS）
	pnpm -C $(DESKTOP_DIR) tauri build
