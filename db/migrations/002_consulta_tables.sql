-- 002_consulta_tables.sql
-- Master data, sanitized receipts (with B-Tree + pg_trgm indexes), and quarantine table.

CREATE TABLE IF NOT EXISTS consulta.centros_custo (
    codigo TEXT PRIMARY KEY,
    descricao TEXT NOT NULL,
    area_dona TEXT NOT NULL,
    restrito_raw TEXT NOT NULL DEFAULT 'não',
    is_folha BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS consulta.fornecedores (
    cnpj TEXT PRIMARY KEY,
    razao_social TEXT NOT NULL,
    razao_social_normalizada TEXT NOT NULL,
    centro_custo_padrao TEXT REFERENCES consulta.centros_custo(codigo),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_fornecedores_razao_trgm
    ON consulta.fornecedores USING GIN (razao_social_normalizada gin_trgm_ops);

CREATE TABLE IF NOT EXISTS consulta.solicitantes (
    email TEXT PRIMARY KEY,
    nome TEXT NOT NULL,
    area TEXT NOT NULL,
    id_slack TEXT UNIQUE NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_solicitantes_slack
    ON consulta.solicitantes (id_slack);

-- All valid sanitized receipts from XML, TXT, and Excel.
-- Monetary amounts are stored strictly as BIGINT cents (int64) to avoid floating-point drift.
-- is_canonical marks the winning record per protocolo (highest via, preferring latest emitido / deterministic tie-break).
CREATE TABLE IF NOT EXISTS consulta.comprovantes (
    id BIGSERIAL PRIMARY KEY,
    protocolo TEXT NOT NULL,
    arquivo TEXT NOT NULL,
    origem_formato TEXT NOT NULL CHECK (origem_formato IN ('xml', 'txt', 'excel')),
    data_pagamento DATE,
    valor_centavos BIGINT,
    favorecido TEXT NOT NULL,
    favorecido_normalizado TEXT NOT NULL,
    cnpj TEXT,
    centro_custo TEXT REFERENCES consulta.centros_custo(codigo),
    centro_custo_inferido BOOLEAN NOT NULL DEFAULT FALSE,
    area_dona TEXT,
    is_folha BOOLEAN NOT NULL DEFAULT FALSE,
    forma_pagamento TEXT,
    conta_destino_mascarada TEXT,
    via SMALLINT NOT NULL DEFAULT 1,
    emitido_em TIMESTAMPTZ,
    descricao TEXT,
    is_canonical BOOLEAN NOT NULL DEFAULT TRUE,
    anomalias_corrigidas TEXT[] NOT NULL DEFAULT '{}',
    ingested_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_comprovantes_protocolo
    ON consulta.comprovantes (protocolo) WHERE is_canonical = TRUE;

CREATE INDEX IF NOT EXISTS idx_comprovantes_canonical_date_val
    ON consulta.comprovantes (data_pagamento, valor_centavos) WHERE is_canonical = TRUE;

CREATE INDEX IF NOT EXISTS idx_comprovantes_canonical_val
    ON consulta.comprovantes (valor_centavos) WHERE is_canonical = TRUE;

CREATE INDEX IF NOT EXISTS idx_comprovantes_canonical_cnpj_date
    ON consulta.comprovantes (cnpj, data_pagamento) WHERE is_canonical = TRUE;

CREATE INDEX IF NOT EXISTS idx_comprovantes_canonical_folha_date
    ON consulta.comprovantes (is_folha, data_pagamento) WHERE is_canonical = TRUE AND is_folha = TRUE;

CREATE INDEX IF NOT EXISTS idx_comprovantes_fav_trgm
    ON consulta.comprovantes USING GIN (favorecido_normalizado gin_trgm_ops) WHERE is_canonical = TRUE;

-- Quarantine table for unrecoverable legacy records (for full auditability & Data Quality Report).
CREATE TABLE IF NOT EXISTS consulta.quarentena_comprovantes (
    id BIGSERIAL PRIMARY KEY,
    arquivo TEXT NOT NULL,
    origem_formato TEXT NOT NULL,
    linha_ou_ref TEXT,
    motivo TEXT NOT NULL,
    protocolo_bruto TEXT,
    snippet_sanitizado TEXT,
    ingested_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Read-only privileges for the runtime Go agent.
GRANT SELECT ON ALL TABLES IN SCHEMA consulta TO finance_agent_ro;
ALTER DEFAULT PRIVILEGES IN SCHEMA consulta GRANT SELECT ON TABLES TO finance_agent_ro;
