# Finance Agent — Agente de Atendimento Financeiro (Comprovantes de Pagamento)

Automação em **tempo real** da triagem, busca, validação de permissões (*fail-closed*), resposta sanitizada e auditoria *append-only* para solicitações internas de comprovantes de pagamento vindas de múltiplos canais (**E-mail `.eml`**, **Slack `JSON`** e **Formulário `CSV`**).

## Stack & Versões

- **Banco de Dados:** **PostgreSQL 19** (`postgres:19-alpine`) com `pg_trgm`, `unaccent`, valores monetários em `BIGINT` (centavos) e separação de schemas/roles (`consulta` *read-only* vs. `auditoria` *append-only* imutável).
- **Fluxo A — ETL & Qualidade de Dados (`etl/`):** **Python 3.15** (`uv`, `psycopg 3`, `lxml`, `openpyxl`, `charset-normalizer`, `pytest`).
- **Fluxo B — Agente em Tempo Real (`agent/`):** **Go 1.27** em arquitetura Hexagonal (*Ports & Adapters*), `pgx/v5`, `chi/v5`, worker de auditoria assíncrono em background e porta `NLUExtractor` totalmente desacoplada do núcleo de negócio (padrão: **Google Gemini** com *Structured Output*).

## Arquitetura

Veja os detalhes em [docs/architecture.md](docs/architecture.md) e [docs/adr/001-polyglot-python-go-postgres.md](docs/adr/001-polyglot-python-go-postgres.md).

- **Fluxo A (assíncrono):** saneia os 175 arquivos legados (100 XML, 50 TXT e 25 Excel) + cadastros mestres (`centros_de_custo.xlsx`), recupera anomalias estruturais com segurança, coloca registros irrecuperáveis em `consulta.quarentena_comprovantes`, resolve múltiplas vias (`2ª via` prevalece sobre `1ª via`), aplica *fallback* de centro de custo via fornecedor (Regra 2), máscara bancária (Regra 4) e gera o **Relatório de Qualidade de Dados**.
- **Fluxo B (tempo real, *stateless* na entrada):**
  - `serve`: servidor HTTP com endpoints `/v1/ingest/email`, `/v1/ingest/slack`, `/v1/ingest/csv` e `/healthz`.
  - `replay`: *worker pool* concorrente que dispara chamadas HTTP reais contra o `serve` para simular tráfego real nos 8.000 pedidos e gerar `predicoes.csv`.
  - `eval`: valida predições contra gabarito (`train_140.csv` / `holdout_60.csv`), verificando acurácia, match exato `protocolo`+`arquivo` e os KPIs bloqueantes (`0,00%` violação de permissão e `0,00%` vazamento bancário).
  - `export-audit`: exporta `auditoria.audit_events` em JSONL e gera o relatório consolidado de Segurança & FinOps.

## Segurança e Governança do Repositório

- **Nenhum arquivo da base de dados, predição, log real ou chave de API é versionado neste repositório** (bloqueado em `.gitignore`).
- **Política *Fail-Closed*:** diante de qualquer incerteza de identidade, área, folha de pagamento (`CC-RH-02`) ou falha técnica de NLU, o agente escala para o time financeiro sem confirmar existência de pagamentos restritos.
- **Auditoria não-bloqueante:** o registro nas 5 dimensões obrigatórias do PRD ocorre em background (*buffered channel* + *batch insert* no PostgreSQL + *fallback* JSONL local sanitizado + *graceful drain*), garantindo que a auditoria nunca bloqueie nem derrube o atendimento principal.

## Como Executar Localmente

### 1. Posicionar a Base de Dados (Fora do Git)
Extraia `base_candidato.zip` em um diretório local fora do repositório, por exemplo:
```bash
export DATA_DIR=/caminho/local/base_candidato
export OUTPUT_DIR=/caminho/local/outputs
```

### 2. Subir PostgreSQL 19 e Migrations
```bash
cp .env.example .env
make up
```

### 3. Executar Fluxo A (ETL Python 3.15 + Relatório de Qualidade)
```bash
make etl
```

### 4. Subir Agente em Tempo Real (Go 1.27)
```bash
# Opcional: configurar GEMINI_API_KEY para NLU LLM em mensagens livres fora do fast-path
export GEMINI_API_KEY="sua-chave-aqui"
make serve
```

### 5. Executar Replay HTTP Real, Eval e Exportação de Auditoria
```bash
./agent/bin/finance-agent replay \
  --data-dir "$DATA_DIR" \
  --server-url http://127.0.0.1:8080 \
  --out "$OUTPUT_DIR/predicoes.csv" \
  --workers 24

./agent/bin/finance-agent eval \
  --predictions "$OUTPUT_DIR/predicoes.csv" \
  --ground-truth "$DATA_DIR/treino/respostas_treino.csv" \
  --summary-only

./agent/bin/finance-agent export-audit --out-dir "$OUTPUT_DIR"
```

### 6. Rodar Todos os Testes Automatizados (Fixtures Sintéticos)
```bash
make test
```
