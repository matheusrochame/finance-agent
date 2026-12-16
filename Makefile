SHELL := /bin/bash

-include .env
export

GO ?= $(shell command -v /home/antigravity/.local/go/bin/go 2>/dev/null || echo go)
INPUT_DIR ?= ./input
OUTPUT_DIR ?= ./output
ABS_INPUT_DIR := $(abspath $(INPUT_DIR))
ABS_OUTPUT_DIR := $(abspath $(OUTPUT_DIR))
DATABASE_URL ?= postgres://finance_admin:finance_dev_password@127.0.0.1:5432/finance_agent?sslmode=disable
AGENT_READ_DATABASE_URL ?= postgres://finance_agent_ro:finance_ro_password@127.0.0.1:5432/finance_agent?sslmode=disable
AGENT_AUDIT_DATABASE_URL ?= postgres://finance_audit_writer:finance_audit_password@127.0.0.1:5432/finance_agent?sslmode=disable
AGENT_SERVER_URL ?= http://127.0.0.1:8080
REPLAY_WORKERS ?= 24

.PHONY: setup up down logs reset-db etl replay eval export-audit test-etl test-agent test-web test build-agent serve dev-web

setup:
	@mkdir -p "$(INPUT_DIR)" "$(OUTPUT_DIR)"
	@if [ ! -f .env ]; then \
		cp .env.example .env; \
		echo "Created .env from .env.example"; \
	else \
		echo ".env already exists (kept as-is)"; \
	fi
	@echo "Setup complete. Extract the dataset ZIP inside $(INPUT_DIR)/ before running 'make etl'."

up:
	docker compose up -d --build --wait

down:
	docker compose down

logs:
	docker compose logs -f

reset-db:
	docker compose down -v
	docker compose up -d --build --wait

etl:
	cd etl && uv run --python 3.15 finance-etl run \
		--data-dir "$(ABS_INPUT_DIR)" \
		--database-url "$(DATABASE_URL)" \
		--report-dir "$(ABS_OUTPUT_DIR)"

build-agent:
	cd agent && $(GO) build -o bin/finance-agent ./cmd/finance-agent

replay: build-agent
	@EXCLUDE_FILE="$(EXCLUDE_IDS)"; \
	if [ -z "$$EXCLUDE_FILE" ]; then \
		if [ -f "$(ABS_INPUT_DIR)/treino/respostas_treino.csv" ]; then \
			EXCLUDE_FILE="$(ABS_INPUT_DIR)/treino/respostas_treino.csv"; \
		elif [ -f "$(ABS_INPUT_DIR)/base_candidato/treino/respostas_treino.csv" ]; then \
			EXCLUDE_FILE="$(ABS_INPUT_DIR)/base_candidato/treino/respostas_treino.csv"; \
		fi; \
	fi; \
	./agent/bin/finance-agent replay \
		--data-dir "$(ABS_INPUT_DIR)" \
		--server-url "$(AGENT_SERVER_URL)" \
		--out "$(ABS_OUTPUT_DIR)/predicoes.csv" \
		--exclude-ids "$$EXCLUDE_FILE" \
		--workers $(REPLAY_WORKERS)

eval: build-agent
	@GT_FILE="$(GROUND_TRUTH)"; \
	if [ -z "$$GT_FILE" ]; then \
		if [ -f "$(ABS_INPUT_DIR)/treino/respostas_treino.csv" ]; then \
			GT_FILE="$(ABS_INPUT_DIR)/treino/respostas_treino.csv"; \
		elif [ -f "$(ABS_INPUT_DIR)/base_candidato/treino/respostas_treino.csv" ]; then \
			GT_FILE="$(ABS_INPUT_DIR)/base_candidato/treino/respostas_treino.csv"; \
		else \
			echo "Ground truth CSV not found in $(ABS_INPUT_DIR). Pass GROUND_TRUTH=/path/to/csv" >&2; \
			exit 1; \
		fi; \
	fi; \
	PRED_FILE="$(PREDICTIONS)"; \
	if [ -z "$$PRED_FILE" ]; then \
		PRED_FILE="$(ABS_OUTPUT_DIR)/eval_predicoes.csv"; \
		./agent/bin/finance-agent replay \
			--data-dir "$(ABS_INPUT_DIR)" \
			--server-url "$(AGENT_SERVER_URL)" \
			--out "$$PRED_FILE" \
			--filter-ids "$$GT_FILE" \
			--workers $(REPLAY_WORKERS); \
	fi; \
	./agent/bin/finance-agent eval \
		--predictions "$$PRED_FILE" \
		--ground-truth "$$GT_FILE" \
		--out-json "$(ABS_OUTPUT_DIR)/eval_report.json" \
		--summary-only

export-audit: build-agent
	./agent/bin/finance-agent export-audit \
		--audit-dsn "$(AGENT_AUDIT_DATABASE_URL)" \
		--out-dir "$(ABS_OUTPUT_DIR)"

test-etl:
	cd etl && uv run --python 3.15 pytest -v

test-agent:
	cd agent && $(GO) test -race -v ./...

test-web:
	cd web && npm run build

test: test-etl test-agent test-web

dev-web:
	cd web && npm run dev

serve: build-agent
	AGENT_READ_DATABASE_URL="$(AGENT_READ_DATABASE_URL)" \
	AGENT_AUDIT_DATABASE_URL="$(AGENT_AUDIT_DATABASE_URL)" \
	OUTPUT_DIR="$(ABS_OUTPUT_DIR)" \
	AUDIT_FALLBACK_PATH="$(ABS_OUTPUT_DIR)/audit_fallback.jsonl" \
	./agent/bin/finance-agent serve
