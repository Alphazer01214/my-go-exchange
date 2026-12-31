.DEFAULT_GOAL := help

GO ?= go
PNPM ?= pnpm
WEB := $(PNPM) --dir exchange-web
ADMIN_WEB := $(PNPM) --dir exchange-admin
BIN_DIR := dist
PKG ?= ./...
TEST_ARGS ?=
BOT_ARGS ?= -help

# Only the explicit start-bots target adds non-simulated test orders.
SERVICES := member account exchange_api market matching social settlement simulation admin
COMMANDS := $(SERVICES) tradebot
BUILD_TARGETS := $(addprefix build-,$(COMMANDS))
RUN_TARGETS := $(addprefix run-,$(SERVICES))
DEV_TARGETS := $(addprefix dev-,$(SERVICES))

ifeq ($(OS),Windows_NT)
SHELL := cmd.exe
.SHELLFLAGS := /d /c
EXE := .exe
endif

.PHONY: help all deps build $(BUILD_TARGETS) clean test vet check
.PHONY: $(RUN_TARGETS) run-tradebot web-dev web-build web-test admin-web-dev admin-web-build admin-web-test
.PHONY: dev $(DEV_TARGETS) db-up db-down test-integration

help:
	@echo Go services: $(SERVICES)
	@echo make deps             Download Go modules and install locked frontend dependencies
	@echo make build            Build all Go commands in $(BIN_DIR)
	@echo make build-member     Build a single command by name
	@echo make all              Build Go commands and the web app
	@echo make clean            Remove only the generated Go binaries
	@echo make test             Go tests, optional PKG=./internal/tradebot TEST_ARGS=-v
	@echo make vet              Go static checks
	@echo make check            Go tests, vet, frontend tests and production web build
	@echo make admin-web-dev    Start the Admin UI on 4174
	@echo make admin-web-build  Build Admin UI in dist/admin-web
	@echo make web-dev          Start Vite with the existing API proxy
	@echo make web-test         Run Vitest once
	@echo make web-build        Type-check and build the web app
	@echo make run-member       Run a service with current environment and project config
	@echo make run-tradebot     Show bot help. Explicit BOT_ARGS can place orders
ifeq ($(OS),Windows_NT)
	@echo make start             Start services, web 4173 and admin web 4174
	@echo make start-test        Start local stack with low latency settings
	@echo make admin-init        Set the first local administrator password interactively
	@echo make start-bots        Start internal markets with the profile in config/tradebot.yaml
	@echo make status / stop     Inspect or stop the managed stack
	@echo Windows development: PG_PORT=$(PG_PORT) and PG_BIN=$(PG_BIN)
	@echo make db-up            Start and migrate the development PostgreSQL instance
	@echo make db-down          Stop that development instance
	@echo make dev-member       Run one service with development DB and JWT settings
	@echo make dev              Run nine services and Vite in the foreground, excluding tradebot
	@echo make test-integration Run Go tests with EXCHANGE_API_TEST=1 on the development DB
	@echo Kafka, Redis and MongoDB still use config/config.yaml
endif

deps:
	$(GO) mod download
	$(WEB) install --frozen-lockfile
	$(ADMIN_WEB) install --frozen-lockfile

all: build web-build admin-web-build

build:
	$(GO) build -o $(BIN_DIR)/ ./cmd/...

$(BUILD_TARGETS): build-%:
	$(GO) build -o $(BIN_DIR)/ ./cmd/$*

$(RUN_TARGETS): run-%:
	$(GO) run ./cmd/$*

run-tradebot:
	$(GO) run ./cmd/tradebot $(BOT_ARGS)

test:
	$(GO) test $(TEST_ARGS) $(PKG)

vet:
	$(GO) vet ./...

check: test vet web-test web-build admin-web-test admin-web-build

admin-web-dev:
	$(ADMIN_WEB) dev

admin-web-test:
	$(ADMIN_WEB) test:unit --run

admin-web-build:
	$(ADMIN_WEB) build

web-dev:
	$(WEB) dev

web-test:
	$(WEB) test:unit --run

web-build:
	$(WEB) build

BINARIES := $(addprefix $(BIN_DIR)/,$(addsuffix $(EXE),$(COMMANDS)))
ifeq ($(OS),Windows_NT)
.PHONY: start start-bots start-test stop status admin-init
admin-init: build-admin
	powershell.exe -NoProfile -File scripts/admin-init.ps1
start start-bots start-test: all
start start-bots start-test stop status:
	powershell.exe -NoProfile -NonInteractive -File scripts/local-stack.ps1 $@

PS := powershell.exe -NoLogo -NoProfile -NonInteractive -Command
PG_BIN ?= D:\Code\PostgreSQL\bin
PG_PORT ?= 55432
# The script exports credentials to its own process. Run the child in that
# same PowerShell invocation and propagate its exit code back to Make.
DEV_DB = $$ErrorActionPreference = 'Stop'; & './scripts/dev-db.ps1' -PgBin '$(PG_BIN)' -Port $(PG_PORT)

db-up:
	@$(PS) "$(DEV_DB)"

db-down:
	@$(PS) "$(DEV_DB) -Stop"

$(DEV_TARGETS): dev-%:
	@$(PS) "$(DEV_DB); & '$(GO)' run ./cmd/$*; exit $$LASTEXITCODE"

dev:
	@$(PS) "$(DEV_DB); & '$(MAKE_COMMAND)' -j$(words $(RUN_TARGETS) web-dev admin-web-dev) $(RUN_TARGETS) web-dev admin-web-dev; exit $$LASTEXITCODE"

test-integration:
	@$(PS) "$(DEV_DB); $$env:EXCHANGE_API_TEST='1'; & '$(GO)' test -count=1 $(TEST_ARGS) $(PKG); exit $$LASTEXITCODE"

clean:
	@$(PS) "$$ErrorActionPreference = 'Stop'; foreach ($$file in '$(BINARIES)'.Split(' ')) { if (Test-Path -LiteralPath $$file -PathType Leaf) { Remove-Item -LiteralPath $$file } }"
else
dev $(DEV_TARGETS) db-up db-down test-integration:
	$(error scripts/dev-db.ps1 requires Windows. Configure PostgreSQL and use make run-member or make test)

clean:
	rm -f $(BINARIES)
endif
