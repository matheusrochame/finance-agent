# Finance Agent — Agente de Atendimento Financeiro (Comprovantes de Pagamento)

Automação em **tempo real** da triagem, busca, validação de permissões (*fail-closed*), resposta sanitizada e auditoria *append-only* para solicitações internas de comprovantes de pagamento vindas de múltiplos canais (**E-mail `.eml`**, **Slack `JSON`** e **Formulário `CSV`**).

## Stack & Versões

- **Banco de Dados:** **PostgreSQL 19** (`postgres:19-alpine`) com `pg_trgm`, `unaccent`, valores monetários em `BIGINT` (centavos) e separação de schemas/roles (`consulta` *read-only* vs. `auditoria` *append-only* imutável).
- **Fluxo A — ETL & Qualidade de Dados (`etl/`):** **Python 3.15** (`uv`, `psycopg 3`, `lxml`, `openpyxl`, `charset-normalizer`, `pytest`).
- **Fluxo B — Agente em Tempo Real (`agent/`):** **Go 1.27** em arquitetura Hexagonal (*Ports & Adapters*), `pgx/v5`, `chi/v5`, worker de auditoria assíncrono em background, endpoints `/v1/reports/*` e porta `NLUExtractor` totalmente desacoplada do núcleo de negócio (padrão: **Google Gemini** com *Structured Output*).
- **Frontend de Relatórios (`web/`):** **React 19.3** + **Vite 8.4** + **TypeScript 7** servido via Nginx 1.27 com proxy `/api/` → `agent:8080`, exibindo Visão Geral & FinOps, Qualidade de Dados & Quarentena, Auditoria & Segurança (5 blocos PRD) e Avaliação (Matriz de Confusão).

## Estrutura de Pastas de Dados (`input/` e `output/`)

O projeto utiliza duas pastas locais na raiz do repositório — **ambas ignoradas pelo Git** (apenas `.gitkeep` é versionado):

- **`input/`**: onde você deve extrair o arquivo ZIP da base (`base_candidato.zip`) contendo `comprovantes/`, `pedidos/`, `centros_de_custo.xlsx` e `treino/`.
- **`output/`**: onde são gravados automaticamente todos os artefatos gerados (`predicoes.csv`, `data_quality_report.md`/`.json`, `eval_report.json`, `finops_security_report.md`/`.json`, `audit_events.jsonl` e eventual fallback local de auditoria).

## Arquitetura

Veja os detalhes em [docs/architecture.md](docs/architecture.md) e [docs/adr/001-polyglot-python-go-postgres.md](docs/adr/001-polyglot-python-go-postgres.md).

- **Docker Compose (`make up`):** sobe juntos o **PostgreSQL 19** (`postgres`), o **Agente Go 1.27** (`agent`, API HTTP em `http://127.0.0.1:8080`) e o **Frontend React 19.3** (`web`, painel de relatórios em `http://127.0.0.1:3000`).
- **Comandos separados:** **ETL (`make etl`)**, **Replay HTTP real (`make replay`)**, **Avaliação (`make eval`)** e **Exportação de Auditoria/FinOps (`make export-audit`)** rodam sob demanda como comandos independentes.

## Segurança e Governança do Repositório

- **Nenhum arquivo da base de dados (`input/*`), saída gerada (`output/*`) ou segredo (`.env`) é versionado neste repositório.**
- **Política *Fail-Closed*:** diante de qualquer incerteza de identidade, área, folha de pagamento (`CC-RH-02`) ou falha técnica de NLU, o agente escala para o time financeiro sem confirmar existência de pagamentos restritos.
- **Auditoria não-bloqueante:** o registro nas 5 dimensões obrigatórias do PRD ocorre em background (*buffered channel* + *batch insert* no PostgreSQL + *fallback* JSONL local sanitizado em `output/` + *graceful drain*), garantindo que a auditoria nunca bloqueie nem derrube o atendimento principal.

## Como Executar Localmente

### 1. Configuração Inicial (`make setup`)
Cria o arquivo `.env` a partir de `.env.example` e garante as pastas `input/` e `output/`:
```bash
make setup
```
*(Opcional)* Edite `.env` caso queira informar `GEMINI_API_KEY` para acionamento de NLU via LLM em mensagens livres fora do *fast-path*.

### 2. Extrair a Base de Dados na Pasta `input/`
Extraia todo o conteúdo do arquivo ZIP (`base_candidato.zip`) **dentro da pasta `input/` na raiz do projeto**:
```bash
unzip /caminho/para/base_candidato.zip -d ./input
```
> O ETL e o *replay* detectam automaticamente tanto `./input/base_candidato/...` quanto os arquivos extraídos diretamente em `./input/...`.

### 3. Subir Banco (PostgreSQL 19), Agente (Go 1.27) e Painel (React 19.3) via Docker Compose
```bash
make up
```
- **Painel de Relatórios (React 19.3):** `http://localhost:3000`
- **Healthcheck da API Go:** `http://localhost:8080/healthz`

### 4. Executar o Fluxo A (ETL Python 3.15 + Relatório de Qualidade)
Processa os 175 arquivos legados em `input/`, carrega a base saneada no PostgreSQL 19 e gera `output/data_quality_report.md` e `output/data_quality_report.json`:
```bash
make etl
```

### 5. Executar Replay HTTP Real, Eval e Exportação de Auditoria
Dispara os 8.000 pedidos de `input/` como chamadas HTTP reais contra o container do agente (`http://127.0.0.1:8080`) e salva `output/predicoes.csv`:
```bash
make replay
```

Avalia `output/predicoes.csv` contra o gabarito (`treino/respostas_treino.csv` em `input/` ou outro arquivo via `GROUND_TRUTH=...`):
```bash
make eval
```

Exporta os registros imutáveis de auditoria (`output/audit_events.jsonl`) e o relatório consolidado de Segurança & FinOps (`output/finops_security_report.md` / `.json`):
```bash
make export-audit
```

### 6. Rodar Todos os Testes Automatizados (Fixtures Sintéticos)
```bash
make test
```

### Encerrar os Containers
```bash
make down
```
