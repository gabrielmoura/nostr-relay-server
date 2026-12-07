# =============================================================================
# NRServer — Build System
# =============================================================================

MODULE       := $(shell go list -m 2>/dev/null || echo nrserver)
BINARY_NAME  := nrserver
CMD_PATH     := ./cmd/nrserver
BUILD_DIR    := bin
DASH_DIR     := infra/dash
DASH_LOCK    := $(DASH_DIR)/pnpm-lock.yaml
DASH_STAMP   := $(DASH_DIR)/node_modules/.install-stamp

VERSION      := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT       := $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_TIME   := $(shell date -u +'%Y-%m-%dT%H:%M:%SZ')

# Injeta metadados de versão no binário sem depender de paths locais.
# Ajuste "internal/version" para o pacote real onde essas vars existem.
LDFLAGS := -w -s \
	-X '$(MODULE)/internal/version.Version=$(VERSION)' \
	-X '$(MODULE)/internal/version.Commit=$(COMMIT)' \
	-X '$(MODULE)/internal/version.BuildTime=$(BUILD_TIME)'

# Flags comuns a todos os builds:
#   -trimpath      remove paths absolutos do filesystem (ex: /media/all/.../nostr-relay-server)
#                  tanto de informações de pacote quanto de stack traces em panics
#   -buildvcs=false evita embutir metadados de VCS (que podem incluir paths/remote URLs)
#   CGO_ENABLED=0  garante binário estático, sem dependências de libc do host
COMMON_FLAGS := -a -trimpath -buildvcs=false -installsuffix cgo -ldflags="$(LDFLAGS)"

.DEFAULT_GOAL := help

# Remove artefatos parciais (ex.: binário truncado) quando um comando falha.
.DELETE_ON_ERROR:

.PHONY: generate-relaysync
generate-relaysync: ## Gera o schema Protobuf do RelaySync v2
	@command -v protoc >/dev/null || (echo "protoc is required" >&2; exit 1)
	@command -v protoc-gen-go >/dev/null || (echo "protoc-gen-go is required" >&2; exit 1)
	@protoc --version | grep -q 'libprotoc 35\.' || (echo "protoc 35.x is required" >&2; exit 1)
	@protoc-gen-go --version | grep -q 'v1.34.2' || (echo "protoc-gen-go v1.34.2 is required" >&2; exit 1)
	@PATH="$$(dirname "$$(command -v protoc-gen-go)"):$$PATH" protoc \
		--go_out=. --go_opt=paths=source_relative \
		pkg/relaySync/proto/relaysync/v2/relaysync.proto
	@gofmt -w pkg/relaySync/proto/relaysync/v2/relaysync.pb.go

# -----------------------------------------------------------------------------
# Help
# -----------------------------------------------------------------------------
.PHONY: help
help: ## Mostra esta ajuda
	@echo "NRServer — Build Instructions"
	@echo ""
	@echo "Uso: make <target>"
	@echo ""
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

# -----------------------------------------------------------------------------
# Builds por plataforma
# -----------------------------------------------------------------------------
# O install só roda quando package.json/lockfile/workspace/.npmrc mudam.
# O stamp fica dentro de node_modules, então apagar node_modules o invalida.
$(DASH_STAMP): $(DASH_LOCK) $(DASH_DIR)/package.json $(DASH_DIR)/pnpm-workspace.yaml
	@echo "==> Installing dashboard dependencies"
	pnpm --dir $(DASH_DIR) install --frozen-lockfile
	@touch $@

.PHONY: dashboard-deps
dashboard-deps: $(DASH_STAMP) ## Instala deps do dashboard (somente se o lockfile mudou)

.PHONY: build-prerequisites
build-prerequisites: $(DASH_STAMP) ## Gera o dashboard embutido
	@echo "==> Building embedded dashboard assets"
	pnpm --dir $(DASH_DIR) build

.PHONY: check
check: $(DASH_STAMP) ## Typecheck + testes do dashboard
	pnpm --dir $(DASH_DIR) run typecheck
	pnpm --dir $(DASH_DIR) run test

.PHONY: linux-pc
linux-pc: build-prerequisites ## Build para Linux PC (x86-64)
	@echo "==> Building $(BINARY_NAME) $(VERSION) for linux/amd64"
	@mkdir -p $(BUILD_DIR)
	GOOS=linux GOARCH=amd64 GOAMD64=v2 CGO_ENABLED=0 \
		go build $(COMMON_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-linux-amd64 $(CMD_PATH)

.PHONY: binary
binary: ## Build apenas o binário Linux x86-64, sem reconstruir o dashboard
	@echo "==> Building $(BINARY_NAME) $(VERSION) for linux/amd64 (binary only)"
	@mkdir -p $(BUILD_DIR)
	GOOS=linux GOARCH=amd64 GOAMD64=v2 CGO_ENABLED=0 \
		go build $(COMMON_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-linux-amd64 $(CMD_PATH)

.PHONY: linux-rpi
linux-rpi: build-prerequisites ## Build para Linux Raspberry Pi (ARM64)
	@echo "==> Building $(BINARY_NAME) $(VERSION) for linux/arm64"
	@mkdir -p $(BUILD_DIR)
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 \
		go build $(COMMON_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-linux-arm64 $(CMD_PATH)

.PHONY: windows
windows: build-prerequisites ## Build para Windows (x86-64)
	@echo "==> Building $(BINARY_NAME) $(VERSION) for windows/amd64"
	@mkdir -p $(BUILD_DIR)
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
		go build $(COMMON_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-windows-amd64.exe $(CMD_PATH)

.PHONY: windows32
windows32: build-prerequisites ## Build para Windows (x86-32)
	@echo "==> Building $(BINARY_NAME) $(VERSION) for windows/386"
	@mkdir -p $(BUILD_DIR)
	GOOS=windows GOARCH=386 CGO_ENABLED=0 \
		go build $(COMMON_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-windows-386.exe $(CMD_PATH)

.PHONY: darwin
darwin: build-prerequisites ## Build para macOS (arm64, Apple Silicon)
	@echo "==> Building $(BINARY_NAME) $(VERSION) for darwin/arm64"
	@mkdir -p $(BUILD_DIR)
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 \
		go build $(COMMON_FLAGS) -o $(BUILD_DIR)/$(BINARY_NAME)-darwin-arm64 $(CMD_PATH)

# -----------------------------------------------------------------------------
# Release: builda tudo e gera checksums
# -----------------------------------------------------------------------------
.PHONY: release
release: clean linux-pc linux-rpi windows windows32 darwin ## Builda todas as plataformas e gera checksums
	@echo "==> Generating checksums"
	@cd $(BUILD_DIR) && sha256sum * > checksums.txt
	@echo "==> Release $(VERSION) pronto em ./$(BUILD_DIR)"

# -----------------------------------------------------------------------------
# Docker
# -----------------------------------------------------------------------------
.PHONY: docker
docker: ## Builda a imagem Docker
	@echo "==> Building Docker image gmouradev96/nrserver:$(VERSION)"
	docker build \
		-t gmouradev96/nrserver:$(VERSION) \
		-t gmouradev96/nrserver:latest \
		--build-arg VERSION=$(VERSION) \
		--build-arg BUILD_DATE=$(BUILD_TIME) \
		--build-arg COMMIT=$(COMMIT) \
		.

# -----------------------------------------------------------------------------
# Utilitários
# -----------------------------------------------------------------------------
.PHONY: verify
verify: ## Confirma que nenhum path local vazou para o(s) binário(s)
	@echo "==> Checking for leaked local paths in $(BUILD_DIR)/"
	@! grep -laR "$$(pwd)" $(BUILD_DIR) 2>/dev/null || (echo "FAIL: local path found in binary" && exit 1)
	@echo "OK: nenhum path local encontrado"

.PHONY: clean
clean: ## Remove artefatos de build
	@echo "==> Cleaning $(BUILD_DIR)"
	@rm -rf $(BUILD_DIR)

.PHONY: version
version: ## Mostra as informações de versão que serão injetadas
	@echo "Version:    $(VERSION)"
	@echo "Commit:     $(COMMIT)"
	@echo "Build time: $(BUILD_TIME)"

.PHONY: all
all: help

.PHONY: dev-race
dev-race: build-prerequisites ## Gera binário local com diagnostics e detector de corrida (não é artefato de produção)
	@mkdir -p $(BUILD_DIR)
	GOCACHE=$${GOCACHE:-/tmp/nrserver-go-build} go build -race -tags=diagnostics -o $(BUILD_DIR)/$(BINARY_NAME)-dev-race $(CMD_PATH)
