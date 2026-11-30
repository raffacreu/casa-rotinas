SHELL := /bin/bash
.DEFAULT_GOAL := help

export PATH := $(HOME)/go/bin:$(HOME)/.local/bin:$(PATH)

DB_URL   ?= postgres://casa:casa@localhost:5432/casa?sslmode=disable
GO       ?= go
SQLC     ?= sqlc
GOOSE    ?= goose
NPM      ?= npm

.PHONY: help db dev up down logs migrate migrate-new sqlc test lint check build seed backup passwd

help: ## Show this help
	@grep -hE '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) \
		| awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

db: ## Start Postgres and wait until healthy
	@docker compose up -d --wait db
	@echo "db: ready on localhost:5432"

dev: db ## Run API (air) and web (vite) with hot reload
	@test -f .env || { echo "missing .env; copy .env.example and fill it in"; exit 1; }; \
	db_override="$$DATABASE_URL"; \
	set -a; . ./.env; set +a; \
	if [ -n "$$db_override" ]; then export DATABASE_URL="$$db_override"; fi; \
		trap 'kill 0' INT TERM EXIT; \
		( cd backend && air -c .air.toml ) & \
		( cd web && $(NPM) run dev ) & \
		wait

up: ## Build and run everything in Docker
	@docker compose up --build -d
	@echo "app: $(APP_BASE_URL)"

down: ## Stop everything (keeps the database volume)
	@docker compose down

logs: ## Follow container logs
	@docker compose logs -f --tail=100

migrate: ## Apply pending migrations
	@$(GOOSE) -dir backend/migrations postgres "$(DB_URL)" up

migrate-new: ## Create a migration: make migrate-new name=add_tasks
	@test -n "$(name)" || { echo "usage: make migrate-new name=<slug>"; exit 1; }
	@$(GOOSE) -dir backend/migrations create $(name) sql

sqlc: ## Regenerate typed queries from SQL
	@$(SQLC) generate -f backend/sqlc.yaml

test: db ## Run backend and frontend tests
	@cd backend && $(GO) test -p 1 ./...
	@cd web && $(NPM) test -- --run

lint: ## Format check, vet and type check
	@out=$$(gofmt -l backend); \
		if [ -n "$$out" ]; then echo "gofmt required on:"; echo "$$out"; exit 1; fi
	@cd backend && $(GO) vet ./...
	@cd web && $(NPM) run check

check: lint test ## Required before declaring a milestone done

build: ## Build the single binary into ./bin
	@cd web && $(NPM) run build
	@rm -rf backend/internal/webui/dist && mkdir -p backend/internal/webui/dist
	@cp -r web/build/. backend/internal/webui/dist/
	@touch backend/internal/webui/dist/.gitkeep
	@cd backend && $(GO) build -trimpath -o ../bin/casa-rotinas ./cmd/server
	@echo "bin/casa-rotinas"

passwd: ## Reset a password from the shell: make passwd email=you@example.com
	@test -n "$(email)" || { echo "usage: make passwd email=<email>"; exit 1; }
	@test -x ./bin/casa-rotinas || { echo "build first: make build"; exit 1; }
	@test -f .env || { echo "missing .env; copy .env.example and fill it in"; exit 1; }; \
	db_override="$$DATABASE_URL"; \
	set -a; . ./.env; set +a; \
	if [ -n "$$db_override" ]; then export DATABASE_URL="$$db_override"; fi; \
		printf 'nova senha: '; read -r -s pw; echo; \
		printf 'repita a senha: '; read -r -s pw2; echo; \
		test "$$pw" = "$$pw2" || { echo "as senhas não conferem"; exit 1; }; \
		printf '%s' "$$pw" | ./bin/casa-rotinas passwd --email "$(email)"

seed: ## Demo data (arrives in M5)
	@echo "seed: demo data lands in M5 — see docs/milestones/M5-polish.md"
	@exit 1

backup: ## Dump the database into ./backups
	@mkdir -p backups
	@docker compose exec -T db pg_dump -U casa -d casa --format=custom \
		| gzip > backups/casa-$$(date +%Y%m%d-%H%M%S).sql.gz
	@ls -1t backups | head -1