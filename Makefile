ENV ?= local

ENV_FILE := .env.$(ENV)
COMPOSE_FILES := -f docker-compose.yaml -f docker-compose.$(ENV).yaml

_compose:
	@echo "Composing env [$(ENV)] using [$(ENV_FILE)]..."
	@docker compose --env-file $(ENV_FILE) $(COMPOSE_FILES) $(ARGS)

.PHONY: up run down uat-up uat-deploy logs-db ps help

# =========================
# COMMON
# =========================

down:
	@echo "Stopping services for [$(ENV)]..."
	@$(MAKE) _compose ARGS="down"

logs-db:
	@$(MAKE) _compose ARGS="logs -f db"

ps:
	@$(MAKE) _compose ARGS="ps"

help:
	@echo "Usage:"
	@echo "  make run                 Local development"
	@echo "  make uat-up              Start UAT"
	@echo "  make uat-deploy          Deploy API to UAT"
	@echo "  make down ENV=uat        Stop UAT"
	@echo "  make logs-db ENV=uat     DB logs"
	@echo "  make ps ENV=uat          Show containers"


# =========================
# LOCAL
# =========================

up:
	@echo "Starting dependencies for [$(ENV)]..."
	@$(MAKE) _compose ARGS="up db -d"

run:
	@$(MAKE) up
	@air


# =========================
# UAT
# =========================

uat-up:
	@echo "Starting UAT..."
	@$(MAKE) _compose ENV=uat ARGS="up -d --build"

uat-deploy:
	@echo "Deploying API to UAT..."
	@$(MAKE) _compose ENV=uat ARGS="up -d --build api"
