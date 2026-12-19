# asu-go 开发命令（替代 Makefile；需安装 just：https://github.com/casey/just）

# 同时启动 Go 服务与 Nuxt 开发服务器（若有前端）
dev:
    #!/usr/bin/env bash
    set -euo pipefail
    if [ -d web ]; then
        (cd web && bun install)
        (cd web && bun run dev) &
        web_pid=$!
        trap 'kill "$web_pid" 2>/dev/null || true' INT TERM EXIT
    fi
    go run ./cmd/asu serve

# 生成前端静态资源（产物经 go:embed 嵌入二进制）
web:
    @if [ -d web ]; then cd web && bun install && bun run generate; fi

# 构建单一二进制到 bin/asu
build: web
    go build -o bin/asu ./cmd/asu

# 单元测试（Go + 前端）
test:
    go test ./...
    @if [ -d web ]; then cd web && bun run test; fi

# 静态检查（Go + 前端）
lint:
    golangci-lint run ./...
    @if [ -d web ]; then cd web && bun run lint; fi
