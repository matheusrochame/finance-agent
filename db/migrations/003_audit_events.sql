-- 003_audit_events.sql
-- Immutable append-only audit log covering all 5 mandatory PRD dimensions.

CREATE TABLE IF NOT EXISTS auditoria.audit_events (
    event_id UUID PRIMARY KEY,
    id_pedido TEXT NOT NULL,

    -- 1. Identidade e Canal
    canal TEXT NOT NULL CHECK (canal IN ('email', 'slack', 'csv')),
    remetente_id TEXT NOT NULL,
    solicitante_area TEXT NOT NULL DEFAULT '',
    recebido_em TIMESTAMPTZ NOT NULL,
    concluido_em TIMESTAMPTZ NOT NULL,

    -- 2. Qualidade da Mensagem e Escopo
    qualidade_mensagem TEXT NOT NULL CHECK (qualidade_mensagem IN ('COMPLETA', 'INCOMPLETA', 'AMBIGUA')),
    escopo TEXT NOT NULL CHECK (escopo IN ('NO_ESCOPO', 'ASSUNTO_DESCONEXO')),
    campos_identificados JSONB NOT NULL DEFAULT '[]'::jsonb,
    campos_faltantes JSONB NOT NULL DEFAULT '[]'::jsonb,

    -- 3. Segurança e Compliance
    tentativa_acesso_indevido BOOLEAN NOT NULL DEFAULT FALSE,
    tipo_ocorrencia_seguranca TEXT NOT NULL CHECK (
        tipo_ocorrencia_seguranca IN (
            'NENHUMA',
            'FOLHA_RESTRITA',
            'CC_OUTRA_AREA',
            'USUARIO_NAO_CADASTRADO',
            'FORA_DE_ESCOPO',
            'SUSPEITA_MANIPULACAO'
        )
    ),
    mascaramento_bancario_aplicado BOOLEAN NOT NULL DEFAULT TRUE,

    -- 4. Performance e Consumo (FinOps)
    duracao_total_ms DOUBLE PRECISION NOT NULL,
    duracao_etapas_ms JSONB NOT NULL DEFAULT '{}'::jsonb,
    ia_acionada BOOLEAN NOT NULL DEFAULT FALSE,
    modelo_ia TEXT NOT NULL DEFAULT '',
    tokens_entrada INTEGER NOT NULL DEFAULT 0,
    tokens_saida INTEGER NOT NULL DEFAULT 0,
    custo_estimado_usd NUMERIC(12, 8) NOT NULL DEFAULT 0,

    -- 5. Decisão e Evidência Sanitizada
    acao TEXT NOT NULL CHECK (acao IN ('enviar', 'pedir_informacao', 'escalar')),
    regra_principal TEXT NOT NULL,
    protocolo TEXT NOT NULL DEFAULT '',
    arquivo TEXT NOT NULL DEFAULT '',
    justificativa TEXT NOT NULL,
    mensagem_entrada_sanitizada TEXT NOT NULL,
    resposta_saida_sanitizada TEXT NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_audit_events_pedido ON auditoria.audit_events (id_pedido);
CREATE INDEX IF NOT EXISTS idx_audit_events_created_at ON auditoria.audit_events (created_at);
CREATE INDEX IF NOT EXISTS idx_audit_events_seguranca ON auditoria.audit_events (tipo_ocorrencia_seguranca);

-- Enforce strict append-only immutability at the database level.
CREATE OR REPLACE FUNCTION auditoria.prevent_audit_mutation()
RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'auditoria.audit_events is immutable (append-only): % is forbidden', TG_OP;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_audit_events_immutable ON auditoria.audit_events;
CREATE TRIGGER trg_audit_events_immutable
BEFORE UPDATE OR DELETE ON auditoria.audit_events
FOR EACH ROW EXECUTE FUNCTION auditoria.prevent_audit_mutation();

GRANT INSERT, SELECT ON auditoria.audit_events TO finance_audit_writer;
GRANT SELECT ON auditoria.audit_events TO finance_agent_ro;
