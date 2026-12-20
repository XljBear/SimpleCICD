# EasyCICD 构建与运行
#
# 常用命令：
#   make              构建前端 + 三个平台的可执行程序（输出到 dist/）
#   make run          本地编译运行
#   make test         运行后端测试
#   make clean        清理构建产物
#   make help         查看全部命令

APP_NAME  ?= easycicd
DIST_DIR  ?= dist
GO        ?= go
NPM       ?= npm

# 最小化构建：
#   CGO_ENABLED=0          纯静态链接，跨平台无需 C 工具链
#   -trimpath              去除编译机本地文件路径
#   -ldflags="-s -w"       去除符号表与 DWARF 调试信息
#   -buildvcs=false        不嵌入 git 提交信息，构建可复现
BUILD_FLAGS := -trimpath -ldflags="-s -w" -buildvcs=false

.PHONY: all build frontend build-windows build-linux build-darwin run test clean help

all: build

## 构建前端到 web/dist（go:embed 依赖该目录）
frontend:
	$(NPM) --prefix frontend run build

## 构建全部三个平台
build: frontend build-windows build-linux build-darwin

build-windows: | $(DIST_DIR)
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build $(BUILD_FLAGS) -o $(DIST_DIR)/$(APP_NAME)-windows-amd64.exe .

build-linux: | $(DIST_DIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build $(BUILD_FLAGS) -o $(DIST_DIR)/$(APP_NAME)-linux-amd64 .

build-darwin: | $(DIST_DIR)
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 $(GO) build $(BUILD_FLAGS) -o $(DIST_DIR)/$(APP_NAME)-darwin-amd64 .

$(DIST_DIR):
	mkdir -p $(DIST_DIR)

## 本地编译运行（默认 :18080，数据目录 ./data）
run: frontend
	$(GO) run . -addr :18080 -data ./data

## 运行后端测试
test:
	$(GO) test ./...

## 清理构建产物
clean:
	rm -rf $(DIST_DIR) web/dist

## 帮助
help:
	@echo "EasyCICD 可用命令："
	@echo "  make                构建前端 + windows/linux/darwin 三个平台（输出 dist/）"
	@echo "  make frontend       仅构建前端到 web/dist"
	@echo "  make build-windows  仅构建 windows amd64"
	@echo "  make build-linux    仅构建 linux amd64"
	@echo "  make build-darwin   仅构建 darwin amd64"
	@echo "  make run            本地编译运行（:18080，./data）"
	@echo "  make test           运行后端测试"
	@echo "  make clean          清理 dist/ 与 web/dist"
