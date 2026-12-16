-- 001_init_schemas.sql
-- Extensions, schemas, and least-privilege roles for PostgreSQL 19.

CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS unaccent;

CREATE SCHEMA IF NOT EXISTS consulta;
CREATE SCHEMA IF NOT EXISTS auditoria;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'finance_agent_ro') THEN
        CREATE ROLE finance_agent_ro LOGIN PASSWORD 'finance_ro_password';
    END IF;

    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'finance_audit_writer') THEN
        CREATE ROLE finance_audit_writer LOGIN PASSWORD 'finance_audit_password';
    END IF;
END
$$;

GRANT USAGE ON SCHEMA consulta TO finance_agent_ro;
GRANT USAGE ON SCHEMA auditoria TO finance_agent_ro;
GRANT USAGE ON SCHEMA auditoria TO finance_audit_writer;
