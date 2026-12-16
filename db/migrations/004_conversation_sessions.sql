-- 004_conversation_sessions.sql
-- Multi-turn conversational state persistence (PostgreSQL 19) + thread tracking in audit_events.

CREATE SCHEMA IF NOT EXISTS conversas;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'finance_conv_rw') THEN
        CREATE ROLE finance_conv_rw LOGIN PASSWORD 'finance_conv_password';
    END IF;
END
$$;

GRANT USAGE ON SCHEMA conversas TO finance_conv_rw;
GRANT USAGE ON SCHEMA conversas TO finance_agent_ro;

CREATE TABLE IF NOT EXISTS conversas.sessions (
    thread_id TEXT PRIMARY KEY,
    canal TEXT NOT NULL CHECK (canal IN ('email', 'slack', 'csv')),
    remetente_id TEXT NOT NULL,
    solicitante_area TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL CHECK (status IN ('AWAITING_INFO', 'RESOLVED', 'ESCALATED', 'EXPIRED')),
    turn_count SMALLINT NOT NULL DEFAULT 1,
    accumulated_intent JSONB NOT NULL DEFAULT '{}'::jsonb,
    candidate_protocols TEXT[] NOT NULL DEFAULT '{}',
    last_id_pedido TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_conversas_sessions_expires
    ON conversas.sessions (expires_at) WHERE status = 'AWAITING_INFO';

CREATE INDEX IF NOT EXISTS idx_conversas_sessions_sender
    ON conversas.sessions (remetente_id, updated_at DESC);

GRANT SELECT, INSERT, UPDATE ON conversas.sessions TO finance_conv_rw;
GRANT SELECT, INSERT, UPDATE ON conversas.sessions TO finance_agent_ro;

-- Extend immutable audit_events with optional multi-turn correlation columns.
ALTER TABLE auditoria.audit_events
    ADD COLUMN IF NOT EXISTS thread_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS turn_number SMALLINT NOT NULL DEFAULT 1;

CREATE INDEX IF NOT EXISTS idx_audit_events_thread
    ON auditoria.audit_events (thread_id) WHERE thread_id <> '';
