# Arquitetura — Agente de Atendimento Financeiro

## Visão Geral

O sistema é dividido em dois fluxos independentes conectados por um banco **PostgreSQL 19** com separação estrita de privilégios (`consulta` somente-leitura para o agente vs. `auditoria` *append-only* imutável):

1. **Fluxo A — ETL & Qualidade de Dados (`etl/`, Python 3.15):**
   - Processa assincronamente os 175 arquivos legados (100 XML v1/v2, 50 TXT em 3 layouts e 25 planilhas Excel) e os cadastros mestres (`centros_de_custo.xlsx`).
   - Recupera defeitos estruturais determinísticos (encoding CP1252, `&` sem escape, tags não fechadas, `<pagamento>` aninhado, datas seriais do Excel, `||` duplicado, `;` faltante, deriva de ano vs protocolo) e coloca registros irrecuperáveis em `consulta.quarentena_comprovantes`.
   - Aplica *fallback* de centro de custo via `fornecedores.centro_custo_padrao` (Regra 2), marcação conservadora de Folha de Pagamento (`CC-RH-02`, Regra 1), resolução canônica de múltiplas vias (`2ª via` prevalece sobre `1ª via`, Regra 3) com *backfill* de campos faltantes e mascaramento bancário já na ingestão (Regra 4).
   - Emite `data_quality_report.md` / `.json` e carrega tudo atomicamente via `psycopg` `COPY`.

2. **Fluxo B — Agente de Atendimento em Tempo Real (`agent/`, Go 1.27):**
   - Arquitetura **Hexagonal (Ports & Adapters)**:
     - `internal/domain`: modelos puros, enums de segurança e contrato de decisão.
     - `internal/ports`: `ReceiptRepository`, `NLUExtractor`, `ConversationStore`, `AuditSink` — qualquer troca de provedor LLM (ex.: Gemini → OpenAI/Claude) ou storage de sessão (PostgreSQL → Redis) exige apenas um novo adapter sem alterar nenhuma linha do domínio ou das políticas.
     - `internal/policy`: motor 100% determinístico aplicando estritamente a **Precedência 1–7**, **Regras 1–6** e política **fail-closed**.
     - `internal/sanitizer`: barreira determinística da **Regra 4** aplicada em `resposta_rascunho`, `justificativa` e logs de auditoria.
     - `internal/adapters/channels`: adapters em memória para `.eml`, Slack `JSON` e `CSV`, com âncora temporal em `America/Sao_Paulo` e extração de `thread_id`/`thread_ts`/`In-Reply-To`.
     - `internal/adapters/audit`: worker assíncrono em background (*buffered channel* + *batch insert* + *graceful drain* + *fallback* JSONL local sanitizado), garantindo que a auditoria **nunca** bloqueie nem derrube o atendimento principal.

## Modos de Execução (`finance-agent`)

- `serve`: servidor HTTP em tempo real (`/v1/ingest/email`, `/v1/ingest/slack`, `/v1/ingest/csv`, `/v1/conversations/{thread_id}`, `/v1/reports/*`, `/healthz`).
- `replay`: *worker pool* concorrente que dispara requisições HTTP reais contra o `serve` para simular tráfego real. Por padrão no `make replay`, executa **exclusivamente as 7.800 solicitações sem gabarito**, excluindo automaticamente os **200 casos selecionados para avaliação** (`--exclude-ids treino/respostas_treino.csv`), e grava `output/predicoes.csv` (exatamente 7.800 linhas).
- `eval`: no `make eval`, dispara o replay isolado apenas para os **200 casos de avaliação** (`--filter-ids treino/respostas_treino.csv` → `output/eval_predicoes.csv`) e avalia contra o gabarito, verificando acurácia, correspondência exata `protocolo`+`arquivo` e os KPIs bloqueantes (`0,00%` violação de permissão e `0,00%` vazamento bancário) em `output/eval_report.json`.
- `export-audit`: exporta `auditoria.audit_events` para `audit_events.jsonl` e gera o relatório consolidado `finops_security_report.md` / `.json`.
