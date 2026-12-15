SHELL := /bin/bash
GO ?= /home/antigravity/.local/go/bin/go
DATA_DIR ?= /home/antigravity/data/raw/base_candidato
OUTPUT_DIR ?= /home/antigravity/data/outputs
DATABASE_URL ?= postgres://finance_admin:finance_dev_password@127.0.0.1:5432/finance_agent?sslmode=disable
AGENT_READ_DATABASE_URL ?= postgres://finance_agent_ro:finance_ro_password@127.0.0.1:5432/finance_agent?sslmode=disable
AGENT_AUDIT_DATABASE_URL ?= postgres://finance_audit_writer:finance_audit_password@127.0.0.1:5432/finance_agent?sslmode=disable

.PHONY: up down reset-db etl test-etl test-agent test build-agent serve

up:
	docker compose up -d --wait

down:
	docker compose down

reset-db:
	docker compose down -v
	docker compose up -d --wait

etl:
	cd etl && uv run --python 3.15 finance-etl run --data-dir "$(DATA_DIR)" --database-url "$(DATABASE_URL)" --report-dir "$(OUTPUT_DIR)"

test-etl:
	cd etl && uv run --python 3.15 pytest -v

build-agent:
	cd agent && $(GO) build -o bin/finance-agent ./cmd/finance-agent

test-agent:
	cd agent && $(GO) test -race -v ./...

test: test-etl test-agent

serve: build-agent
	AGENT_READ_DATABASE_URL="$(AGENT_READ_DATABASE_URL)" \
	AGENT_AUDIT_DATABASE_URL="$(AGENT_AUDIT_DATABASE_URL)" \
	./agent/bin/finance-agent serve
