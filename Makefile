ENV ?= local
ENV_FILE := .env.$(ENV)
COMPOSE_FILES := -f docker-compose.yaml -f docker-compose.$(ENV).yaml
GO ?= go
GO_CMD := GOCACHE=$(CURDIR)/tmp/go-build $(GO)
TEST_PKGS := ./internal/... ./pkg/... ./cmd/api

.PHONY: help sync-quran sync-quran-status sync-quran-reset up run dev build test cover cover-html vet fmt check down restart logs logs-db logs-redis ps config migrate-up migrate-down migrate-reset migrate-status seed-quran uat-down uat-up uat-up-api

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
	@echo "  make sync-quran           Sync QF Content Sync into qf_raw (one run)"
	@echo "  make sync-quran SYNC_ENV=.env.production"
	@echo "                            Same, loading QF credentials from that env file"
	@echo "  make sync-quran-status    Show sync checkpoint and the last 5 runs"
	@echo "  make sync-quran-reset     Clear synced data so sync can be tested from zero"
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
#   make sync-quran                              # pakai .env.local apa adanya
#   make sync-quran SYNC_ENV=.env.production     # muat file env lain lebih dulu
#
# Pakai SYNC_ENV=..., BUKAN --env. Make tidak mengenal opsi --env: argumen itu
# dibaca sebagai target tambahan ("Nothing to be done for `.env.production'")
# dan perintahnya jalan tanpa file yang dimaksud.
#
# ENV sendiri tidak bisa dipakai: sudah bermakna lingkungan compose (local/uat).
#
# File SYNC_ENV hanya menambah/menimpa variabel; .env.local tetap dimuat lebih dulu
# oleh cmd/quran_sync. Jadi .env.production cukup memuat kredensial QF.
#
# QURAN_DATA_ENABLED dipaksa true untuk proses ini, karena bawaannya false:
# deployment tanpa kredensial QF tetap harus bisa start (lihat config.Load).
# Dengan begitu file env tidak perlu diubah dan desain itu tetap utuh.
#
# Worker MENULIS ke qf_raw, sedangkan appuser hanya boleh membaca schema itu.
# DATABASE_URL_MIGRATOR dipakai bila ada; cmd/quran_sync juga mengalihkannya
# sendiri, jadi target ini tetap benar walau dijalankan tanpa make.
sync-quran:
	@if [ -n "$(SYNC_ENV)" ] && [ ! -f "$(SYNC_ENV)" ]; then \
		echo "SYNC_ENV='$(SYNC_ENV)' tidak ditemukan" >&2; exit 1; \
	fi; \
	set -a; \
	if [ -n "$(SYNC_ENV)" ]; then . "./$(SYNC_ENV)"; fi; \
	set +a; \
	QURAN_DATA_ENABLED=true \
	DATABASE_URL="$${DATABASE_URL_MIGRATOR:-$$DATABASE_URL}" \
		$(GO_CMD) run ./cmd/quran_sync

sync-quran-status:
	@DATABASE_URL="$${DATABASE_URL_MIGRATOR:-$$DATABASE_URL}" \
		$(GO_CMD) run ./cmd/quran_sync -status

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
