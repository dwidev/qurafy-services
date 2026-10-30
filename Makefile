ENV ?= local
ENV_FILE := .env.$(ENV)
COMPOSE_FILES := -f docker-compose.yaml -f docker-compose.$(ENV).yaml
GO ?= go
GO_CMD := GOCACHE=$(CURDIR)/tmp/go-build $(GO)
TEST_PKGS := ./internal/... ./pkg/... ./cmd/api

.PHONY: help up run dev build test cover cover-html vet fmt check down restart logs logs-db logs-redis ps config migrate-up migrate-down migrate-reset migrate-status seed-quran uat-down uat-up uat-up-api

help:
	@echo "Qurafy backend commands:"
	@echo "  make up                    Start local Postgres and Redis"
	@echo "  make run                  Run API with go run"
	@echo "  make dev                  Run API with air"
	@echo "  make build                Build API binary"
	@echo "  make test                 Run Go tests"
	@echo "  make cover                Run Go test coverage summary"
	@echo "  make cover-html           Generate HTML test coverage report"
	@echo "  make vet                  Run go vet"
	@echo "  make check                Run format check, tests, vet, and Compose validation"
	@echo "  make migrate-up           Apply database migrations"
	@echo "  make migrate-down         Roll back the latest migration"
	@echo "  make migrate-reset        Roll back ALL migrations to initial zero state"
	@echo "  make migrate-status       Show migration status"
	@echo "  make seed-quran           Seed Quran master data (surahs, verses, audio timings)"
	@echo "  make uat-down             Stop UAT stack"
	@echo "  make uat-up               Start UAT stack"
	@echo "  make uat-up-api           Build/deploy UAT API"

_compose:
	@docker compose --env-file $(ENV_FILE) $(COMPOSE_FILES) $(ARGS)

up:
	@$(MAKE) _compose ARGS="up -d db redis"

run:
	@$(GO_CMD) run ./cmd/api

dev:
	@air

build:
	@$(GO_CMD) build -o ./tmp/qurafy-api ./cmd/api

test:
	@$(GO_CMD) test $(TEST_PKGS)

cover:
	@mkdir -p tmp
	@$(GO_CMD) test -coverprofile=./tmp/coverage.out $(TEST_PKGS)
	@$(GO_CMD) tool cover -func=./tmp/coverage.out | grep -E "total:|usecase|pagination|quran/metadata"

cover-html:
	@mkdir -p tmp
	@$(GO_CMD) test -coverprofile=./tmp/coverage.out $(TEST_PKGS)
	@$(GO_CMD) tool cover -html=./tmp/coverage.out -o ./tmp/coverage.html
	@echo "Coverage HTML report generated at ./tmp/coverage.html"

vet:
	@$(GO_CMD) vet $(TEST_PKGS)

fmt:
	@test -z "$$($(GO)fmt -l .)" || (echo "Files need gofmt:"; $(GO)fmt -l .; exit 1)

check: fmt test vet config

down:
	@$(MAKE) _compose ARGS="down"

restart:
	@$(MAKE) down
	@$(MAKE) up

logs:
	@$(MAKE) _compose ARGS="logs -f"

logs-db:
	@$(MAKE) _compose ARGS="logs -f db"

logs-redis:
	@$(MAKE) _compose ARGS="logs -f redis"

ps:
	@$(MAKE) _compose ARGS="ps"

config:
	@$(MAKE) _compose ARGS="config --quiet"

migrate-up:
	@$(GO_CMD) run ./cmd/migrate

migrate-down:
	@$(GO_CMD) run ./cmd/migrate down

migrate-reset:
	@$(GO_CMD) run ./cmd/migrate reset

migrate-status:
	@$(GO_CMD) run ./cmd/migrate status

# Sync Quran Foundation Content Sync ke schema qf_raw.
#
# Worker menulis ke qf_raw, dan appuser sengaja hanya boleh membaca schema itu.
# Karena itu DATABASE_URL_MIGRATOR dipakai kalau ada di environment. Kalau tidak
# ada, cmd/quran_sync memuat .env.local / .env.uat / .env sendiri dan memakai
# DATABASE_URL dari sana — pastikan nilainya kredensial penulis.
sync-quran:
	@DATABASE_URL="$${DATABASE_URL_MIGRATOR:-$$DATABASE_URL}" \
		$(GO_CMD) run ./cmd/quran_sync

sync-quran-status:
	@DATABASE_URL="$${DATABASE_URL_MIGRATOR:-$$DATABASE_URL}" \
		$(GO_CMD) run ./cmd/quran_sync -status

# Sama seperti sync-quran, tapi kredensial dan flag diambil dari .env.production.
#
# QURAN_DATA_ENABLED di .env.local bawaannya false supaya deployment tanpa
# kredensial tetap bisa start. Target ini mengaktifkannya hanya untuk satu
# proses, jadi .env.local tidak perlu diubah.
#
# Pemakaian: make sync-quran-prod
sync-quran-prod:
	@set -a; . ./.env.production; set +a; \
	QURAN_DATA_ENABLED=true \
	DATABASE_URL="$${DATABASE_URL_MIGRATOR:-$$DATABASE_URL}" \
		$(GO_CMD) run ./cmd/quran_sync

# Kosongkan qf_raw supaya sync bisa diuji dari nol.
sync-quran-reset:
	@bash scripts/reset_qf_raw.sh

seed-quran:
	@$(GO_CMD) run ./cmd/seed_quran

uat-down:
	@docker compose --env-file .env.uat -f deploy/uat/docker-compose.yaml down

uat-up:
	@docker compose --env-file .env.uat -f deploy/uat/docker-compose.yaml up -d

uat-up-api:
	@docker compose --env-file .env.uat -f deploy/uat/docker-compose.yaml up -d --pull always api
