# Makefile for the OSS 管理 (qiniuoss) NSGo app.
#
# Common tasks are wrapped here; run `make` (or `make help`) to list them.

SHELL := /bin/sh

NSGO    ?= nsgo
TARGET  ?= macos_arm64
OUTPUT  ?= dist
APP     := qiniuoss
VERSION := $(shell sed -n 's/^version:[[:space:]]*//p' nsgo.yaml)
GOFILES := $(shell find . -name '*.go' -not -path './.nsgo/*' -not -path './$(OUTPUT)/*')

.DEFAULT_GOAL := help
.PHONY: help build build-all dev run test vet fmt fmt-check tidy i18n doctor check clean

help: ## 显示可用命令
	@echo "可用命令："
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

build: ## 构建 macOS 运行包（.app + DMG）
	$(NSGO) build -target $(TARGET) -output $(OUTPUT)

build-all: ## 构建 nsgo.yaml 中配置的全部目标
	$(NSGO) build -target all -output $(OUTPUT)

dev: ## 开发运行（热重载）
	$(NSGO) dev

run: build ## 构建并打开 .app
	open "$(OUTPUT)/$(APP)-$(VERSION)-$(TARGET)/$(APP).app"

test: ## 运行单元测试
	go test ./...

vet: ## 静态检查
	go vet ./...

fmt: ## 格式化 Go 源码
	gofmt -w $(GOFILES)

fmt-check: ## 检查 Go 源码格式（不通过则报错）
	@files=$$(gofmt -l $(GOFILES)); if [ -n "$$files" ]; then echo "需要 gofmt: $$files"; exit 1; fi

tidy: ## 整理 go.mod / go.sum
	go mod tidy

i18n: ## 由 locales/*.yaml 重新生成 locales/catalog_gen.go
	$(NSGO) i18n

doctor: ## 查看本机可用的打包目标
	$(NSGO) doctor

check: fmt-check vet test ## 本地校验：格式 + 静态检查 + 测试

clean: ## 删除构建产物
	rm -rf $(OUTPUT)
