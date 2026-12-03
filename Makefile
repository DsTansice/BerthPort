SHELL := /usr/bin/env bash

# 配置读取顺序：命令行 / 环境变量 > .env > 默认值
# 例：make dev BERTHPORT_PORT=9000 FRONTEND_PORT=3000
CONFIG_FILE ?= $(CURDIR)/.env
# 从配置文件读取 KEY=VALUE（忽略注释、行尾注释和引号）
cfg = $(shell [ -f "$(CONFIG_FILE)" ] && sed -nE 's/^[[:space:]]*(export[[:space:]]+)?$(1)[[:space:]]*=[[:space:]]*//p' "$(CONFIG_FILE)" | tail -n 1 | sed -E 's/[[:space:]]+\#.*$$//; s/^["'\'']//; s/["'\'']$$//')

BERTHPORT_PORT ?= $(or $(call cfg,BERTHPORT_PORT),8686)
FRONTEND_PORT ?= $(or $(call cfg,FRONTEND_PORT),5173)
# 配置文件中的相对数据目录相对于配置文件所在目录（与后端一致）
cfg_data := $(call cfg,BERTHPORT_DATA_DIR)
BERTHPORT_DATA_DIR ?= $(if $(cfg_data),$(if $(filter /%,$(cfg_data)),$(cfg_data),$(dir $(CONFIG_FILE))$(cfg_data)),data)
# 转为绝对路径（make backend 会切换到 backend 目录运行）
override BERTHPORT_DATA_DIR := $(abspath $(BERTHPORT_DATA_DIR))
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

# 其余配置（监听地址、数据库等）由后端直接读取 BERTHPORT_CONFIG
BERTHPORT_CONFIG := $(CONFIG_FILE)
export BERTHPORT_PORT FRONTEND_PORT BERTHPORT_DATA_DIR BERTHPORT_CONFIG

BACKEND_DIR := backend
FRONTEND_DIR := frontend
EMBED_DIR := $(BACKEND_DIR)/internal/web/dist
BIN := bin/berthport

DESKTOP_DIR := desktop

.PHONY: help install dev backend frontend build build-frontend test clean desktop-dev desktop-build

help:
	@echo "make install   安装前后端依赖"
	@echo "make dev       同时启动后端和前端开发服务器"
	@echo "make backend   只启动后端"
	@echo "make frontend  只启动前端开发服务器"
	@echo "make build     构建包含前端的单个可执行文件 $(BIN)"
	@echo "make test      运行后端测试"
	@echo "make clean     清理构建产物"
	@echo "make desktop-dev    开发桌面端（MyGo，窗口加载前端开发服务器）"
	@echo "make desktop-build  构建桌面端安装包，输出到 $(DESKTOP_DIR)/build"
	@echo ""
	@echo "配置：cp .env.example .env 后修改端口等，命令行参数优先"

install:
	cd $(BACKEND_DIR) && go mod download
	cd $(FRONTEND_DIR) && pnpm install

# Ctrl+C 时一起结束前后端进程
dev:
	@echo "backend:  http://127.0.0.1:$(BERTHPORT_PORT)"
	@echo "frontend: http://127.0.0.1:$(FRONTEND_PORT)"
	@echo "后端首次编译（含 mihomo 内核）可能需要 1~3 分钟，期间页面会自动重试连接"
	@trap 'kill 0' INT TERM EXIT; \
		$(MAKE) --no-print-directory backend & \
		$(MAKE) --no-print-directory frontend & \
		wait

# 配置文件不存在时不传 BERTHPORT_CONFIG，后端使用默认值
backend:
	cd $(BACKEND_DIR) && $(if $(wildcard $(CONFIG_FILE)),,BERTHPORT_CONFIG=) GIN_MODE=debug go run ./cmd/berthport

frontend:
	cd $(FRONTEND_DIR) && pnpm dev --host 127.0.0.1

build-frontend:
	cd $(FRONTEND_DIR) && pnpm build
	find $(EMBED_DIR) -mindepth 1 ! -name .gitkeep -exec rm -rf {} +
	cp -R $(FRONTEND_DIR)/dist/. $(EMBED_DIR)/

build: build-frontend
	cd $(BACKEND_DIR) && CGO_ENABLED=0 go build -trimpath \
		-ldflags "-s -w -X berthport/internal/api.Version=$(VERSION)" \
		-o ../$(BIN) ./cmd/berthport
	@echo "built $(BIN)"

# 桌面端需要 Go 1.27+ 和 mygo 命令（go install github.com/egoist/mygo/cmd/mygo@latest）
# 开发时与 make dev 共用端口和数据目录，二者不能同时运行
desktop-dev:
	cd $(DESKTOP_DIR) && $(if $(wildcard $(CONFIG_FILE)),,BERTHPORT_CONFIG=) mygo dev

desktop-build:
	cd $(DESKTOP_DIR) && mygo build

test:
	cd $(BACKEND_DIR) && go test ./...

clean:
	rm -rf bin $(FRONTEND_DIR)/dist $(DESKTOP_DIR)/build
	find $(EMBED_DIR) -mindepth 1 ! -name .gitkeep -exec rm -rf {} +
