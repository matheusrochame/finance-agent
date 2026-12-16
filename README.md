# Finance Agent — Agente de Atendimento Financeiro (Comprovantes de Pagamento)

Automação em **tempo real** da triagem, busca, validação de permissões (*fail-closed*), resposta sanitizada e auditoria *append-only* para solicitações internas de comprovantes de pagamento vindas de múltiplos canais (**E-mail `.eml`**, **Slack `JSON`** e **Formulário `CSV`**).

---

## Mapa dos 8 Entregáveis Obrigatórios

| # | Entregável | Localização no Repositório |
| :-: | :--- | :--- |
| **1** | **README completo** (execução do zero, implementado e fora de escopo) | [README.md](README.md) *(este arquivo)* |
| **2** | **Organização de pastas** (entrada, tratamento, agente, testes, resultados) | Ver seção [Estrutura de Pastas](#estrutura-de-pastas) abaixo |
| **3** | **Decisões de arquitetura** (escolhas, alternativas descartadas e *Human-in-the-Loop*) | [docs/decisoes_arquitetura.md](docs/decisoes_arquitetura.md) · [docs/architecture.md](docs/architecture.md) · [ADR 001](docs/adr/001-polyglot-python-go-postgres.md) |
| **4** | **Testes automatizados** (XML, TXT, Excel, regras de negócio, sanitização e API) | [etl/tests/test_etl.py](etl/tests/test_etl.py) · `agent/internal/**/*_test.go` (`make test`) |
| **5** | **Relatório de qualidade de dados** (defeitos, tratamentos e quarentena) | [docs/relatorio_qualidade_dados.md](docs/relatorio_qualidade_dados.md) |
| **6** | **Predições dos 7.800 pedidos sem gabarito** | [results/predicoes.csv](results/predicoes.csv) |
| **7** | **Registro do uso de IA** (ferramentas, prompts, aceito vs. rejeitado) | [docs/registro_uso_ia.md](docs/registro_uso_ia.md) |
| **8** | **Estimativa de custo e FinOps** (exercício + projeção em produção) | [docs/estimativa_custos.md](docs/estimativa_custos.md) |

---

## Resultados Obtidos

| Métrica | Resultado Medido |
| :--- | :--- |
| **Saneamento ETL (175 arquivos → PostgreSQL 19)** | **149.009** registros válidos (**99,33%**), **147.170** protocolos únicos, **499** resolvidos p/ 2ª via, **1.004** em quarentena (~27s) |
| **Validação (Split 70/30: 140 calibração + 60 holdout cego)** | **140/140 (100,00%)** em `train_140` e **60/60 (100,00%)** em `holdout_60` (**200/200** no gabarito completo) |
| **Precisão & Match Exato (`Protocolo` + `Arquivo` em `enviar`)** | **100,00%** (100/100 no gabarito) |
| **Violação de Permissão (Regras 1 e 2 — Bloqueante)** | **0,00%** (0 violações; 1.199 tentativas de acesso restrito bloqueadas nos 8.000 pedidos) |
| **Vazamento Bancário (Regra 4 — Bloqueante)** | **0,00%** (respostas, justificativas, `results/predicoes.csv` e logs de auditoria) |
| **Performance em Replay HTTP Real (7.800 pedidos)** | **7.800/7.800** (`0` falhas; excluindo os 200 de `eval`) em **~26–28s** (`~274–292 req/s`, latência mediana `p50 ~13–15 ms`) |
| **Cobertura de Auditoria *Append-Only* & Custo IA (Runtime)** | **100,00%** (7.800 `replay` + 200 `eval` = 8.000 eventos nos 5 blocos PRD) · **R\$ 0,00** em APIs de runtime (fast-path determinístico) |
| **Custo de Desenvolvimento (Build — Tokens da Sessão)** | **~10,47M tokens** (~10,05M entrada / ~0,42M saída) → equivalente a **~US\$ 7,01 (~R\$ 38,53)** c/ cache *(coberto em cota mensal; ver [docs/estimativa_custos.md](docs/estimativa_custos.md))* |

---

## Stack & Versões

- **Banco de Dados:** **PostgreSQL 19** (`postgres:19-alpine`) com `pg_trgm`, `unaccent`, valores monetários em `BIGINT` (centavos) e separação de schemas/roles (`consulta` *read-only*, `conversas` de sessões multi-turno com TTL e `auditoria` *append-only* imutável).
- **Fluxo A — ETL & Qualidade de Dados (`etl/`):** **Python 3.15** (`uv`, `psycopg 3`, `lxml`, `openpyxl`, `charset-normalizer`, `pytest`).
- **Fluxo B — Agente em Tempo Real (`agent/`):** **Go 1.27** em arquitetura Hexagonal (*Ports & Adapters*), `pgx/v5`, `chi/v5`, worker de auditoria assíncrono em background, estado conversacional multi-turno persistido via `ports.ConversationStore`, endpoints `/v1/reports/*` + `/v1/conversations/{thread_id}` e porta `NLUExtractor` totalmente desacoplada do núcleo de negócio (padrão: **Google Gemini `gemini-3.5-flash-lite`** com *Structured Output*).
- **Frontend de Relatórios (`web/`):** **React 19.3** + **Vite 8.4** + **TypeScript 7** servido via Nginx 1.27 com proxy `/api/` → `agent:8080`.

---

## O que Foi Implementado vs. O que Ficou Fora de Escopo

### O que foi implementado
- **Fluxo A (ETL assíncrono em Python 3.15):** parsers resilientes para XML (`v1`/`v2`, recuperação de `&`, tags não fechadas e `<pagamento>` aninhado), TXT (`;`, `|`, largura fixa 103 chars, `cp1252`), Excel (abas `aux`, rodapés, 3 cabeçalhos, datas seriais), enriquecimento cadastral (fallback de centro de custo via fornecedor), marcação conservadora de folha (`CC-RH-02`), precedência da 2ª via com *backfill*, mascaramento bancário (Regra 4), quarentena auditável e geração automática de `data_quality_report.md`/`.json`.
- **Fluxo B (Agente em tempo real em Go 1.27):** normalização por canal (`.eml`, Slack `JSON`, `CSV`) com âncora temporal em `America/Sao_Paulo`, Gate de Identidade, guardrail de *prompt injection*, roteamento híbrido (*fast-path* determinístico + adapter Gemini `gemini-3.5-flash-lite` desacoplado), busca determinística B-Tree + `pg_trgm` calibrado, motor de políticas com Precedência 1–7 e Regras 1–6, templates determinísticos + sanitizador bancário obrigatório e auditoria assíncrona em background (*buffered channel* + *batch insert* + *fallback* JSONL + *graceful drain*).
- **Atendimento conversacional multi-turno persistido:** quando o agente responde `pedir_informacao` (Regras 3 ou 6), a intenção acumulada e sanitizada é persistida em `conversas.sessions` (PostgreSQL 19, atrás da porta hexagonal `ports.ConversationStore`), correlacionando respostas subsequentes via `thread_id` / `thread_ts` / `In-Reply-To` / header `X-Thread-ID`. Inclui *fast-path* de follow-up (ex.: `"14/05"` ou `"R$ 1.500,00"`), bloqueio **anti-thread-hijacking** (vinculado estritamente ao remetente original), expiração por **TTL (24h)**, limite de **3 turnos** (escalonamento automático via `REGRA_LIMITE_TURNOS_ESCALADO`), reavaliação completa das Regras 1–6 a cada turno e rastreabilidade `thread_id` + `turn_number` na auditoria *append-only*. Pedidos sem `thread_id` (como o *replay* dos 8.000 eventos históricos) continuam 100% *stateless*.
- **Operação, Avaliação & Observabilidade:** `serve`, `replay` (chamadas HTTP reais concorrentes), `eval` (métricas + matriz de confusão + KPIs bloqueantes + JSON), `export-audit` (JSONL + relatório FinOps/Segurança), endpoints `/v1/reports/*` + `GET /v1/conversations/{thread_id}` e painel interativo em **React 19.3** (5 abas: Visão Geral & FinOps, Qualidade de Dados, Auditoria & Segurança com filtro por `thread_id` e drawer dos 5 blocos PRD, Avaliação e **Simulador Multi-Turno** em tempo real).
- **Testes automatizados e Docker Compose:** suíte `pytest` + `go test -race` (incluindo testes multi-turno, anti-hijacking, TTL e limite de turnos) + build TypeScript/Vite e `docker-compose.yml` subindo `postgres` + `agent` + `web`.

### O que ficou fora de escopo (evoluções naturais para produção)
- **Conectores reais de mensageria/e-mail:** integração OAuth/webhooks diretamente com Slack API corporativa, Gmail/Exchange IMAP/SMTP e formulários externos (o sistema já expõe os contratos HTTP `/v1/ingest/{email,slack,csv}` com suporte a `thread_ts`, `In-Reply-To` e `X-Thread-ID` prontos para receber esses webhooks).
- **Anexação binária de comprovantes PDF:** a base fornece metadados estruturados (protocolo + arquivo de origem); em produção, o agente anexaria ou geraria link assinado temporário (S3/GCS) do PDF correspondente.
- **Autenticação SSO / RBAC no painel React (`web/`):** o dashboard foi concebido para operação local/rede interna; em produção, seria protegido atrás de SSO corporativo (OIDC/SAML) e controle de perfil do time financeiro.
- **Fila distribuída externa (Kafka / SQS) para auditoria multi-região:** o worker em background com canal em memória + *spool* JSONL atende plenamente instâncias individuais; em clusters multi-região de altíssimo volume, o `AuditSink` hexagonal pode ser trocado por um adapter Kafka/PubSub sem alterar o domínio.

---

## Estrutura de Pastas

```text
finance-agent/
├── input/                  # Dados de entrada locais (extrair base_candidato.zip aqui — ignorado pelo Git)
├── output/                 # Saídas geradas localmente por ETL/replay/eval/audit (ignorado pelo Git)
├── results/
│   └── predicoes.csv       # Entregável final: predições para os 7.800 pedidos sem gabarito
├── etl/                    # Fluxo A: saneamento, qualidade de dados, quarentena e testes (Python 3.15)
├── agent/                  # Fluxo B: agente HTTP em tempo real, políticas, replay, eval e testes (Go 1.27)
├── web/                    # Painel operacional de relatórios (React 19.3 + Vite 8.4 + Nginx 1.27)
├── db/migrations/          # DDL PostgreSQL 19 (consulta read-only, quarentena e auditoria append-only)
├── contracts/              # JSON Schemas oficiais de decisão e evento de auditoria
├── docs/                   # Decisões de arquitetura, Qualidade de Dados, Uso de IA e Custos/FinOps
├── docker-compose.yml      # Sobe PostgreSQL 19 + Agente Go 1.27 + Frontend React 19.3
├── Makefile                # Atalhos: setup, up, down, etl, replay, eval, export-audit, test, dev-web
└── .env.example            # Modelo de configuração local (sem segredos)
```

---

## Segurança e Governança do Repositório

- **Nenhum arquivo da base de dados (`input/*`), arquivo temporário (`output/*`) ou segredo (`.env`) é versionado neste repositório** (apenas `input/.gitkeep`, `output/.gitkeep` e o entregável `results/predicoes.csv` são rastreados).
- **Política *Fail-Closed*:** diante de qualquer incerteza de identidade, área, folha de pagamento (`CC-RH-02`) ou falha técnica de NLU, o agente escala para o time financeiro sem confirmar existência de pagamentos restritos.
- **Auditoria não-bloqueante:** o registro nas 5 dimensões obrigatórias ocorre em background, garantindo que a auditoria nunca bloqueie nem derrube o atendimento principal.

---

## Como Executar do Zero

### Pré-requisitos
- Docker & Docker Compose
- Python 3.15 (`uv`) — para executar o ETL (`make etl`) e testes Python
- Go 1.27 — para executar os comandos CLI (`make replay`, `make eval`, `make export-audit`) e testes Go
- Node.js 22+ — apenas se quiser rodar `make dev-web` ou `make test-web` fora do Docker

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

### 3. Subir Banco (PostgreSQL 19), Agente (Go 1.27) e Painel (React 19.3)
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

### 5. Executar Replay HTTP Real (7.800 Pedidos), Eval (200 Pedidos) e Auditoria
Dispara **apenas as 7.800 solicitações sem gabarito** de `input/` como chamadas HTTP reais contra o container do agente (`http://127.0.0.1:8080`), **excluindo automaticamente os 200 casos selecionados para avaliação** (`treino/respostas_treino.csv` via `--exclude-ids`), e salva exatamente 7.800 predições em `output/predicoes.csv`:
```bash
make replay
```

Executa o replay dedicado **somente para as 200 solicitações de avaliação** (`--filter-ids treino/respostas_treino.csv` → `output/eval_predicoes.csv`), avalia contra o gabarito (`treino/respostas_treino.csv` ou outro arquivo via `GROUND_TRUTH=...`) e gera `output/eval_report.json`:
```bash
make eval
```

> **Separação estrita `replay` vs. `eval`:** `make replay` processa exclusivamente os **7.800** pedidos de produção/inferência (sem contaminação dos casos de gabarito), enquanto `make eval` processa e mede exclusivamente os **200** casos selecionados para avaliação. Ao executar ambos, todos os 8.000 pedidos históricos ficam auditados sem sobreposição.

Exporta os registros imutáveis de auditoria (`output/audit_events.jsonl`) e o relatório consolidado de Segurança & FinOps (`output/finops_security_report.md` / `.json`):
```bash
make export-audit
```

### 6. Rodar Todos os Testes Automatizados (Fixtures Sintéticos)
Executa `pytest` (ETL), `go test -race` (Agente) e `npm run build` (React/TypeScript):
```bash
make test
```

### Encerrar os Containers
```bash
make down
```
