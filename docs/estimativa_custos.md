# Estimativa de Custo e FinOps (Exercício e Produção)

Este documento apresenta o **custo real incorrido no exercício** e a **projeção financeira em 3 cenários claros de acionamento de IA (0%, 50% e 100%)** utilizando o modelo **`gemini-3.5-flash-lite`**, alinhados às métricas FinOps gravadas em 100% dos eventos em `auditoria.audit_events`.

---

## 1. Premissas de Precificação (`gemini-3.5-flash-lite`)

- **Modelo configurado no adapter NLU (`ports.NLUExtractor`):** **Google Gemini 3.5 Flash-Lite (`gemini-3.5-flash-lite`)** — otimizado para extração estruturada de baixa latência e alto volume.
- **Tabela de preços oficial (Google AI Studio / Vertex AI):**
  - **Entrada (input):** `US$ 0,30` por 1 milhão de tokens (com *prompt caching*: `US$ 0,03` / 1M tokens — 90% de desconto).
  - **Saída (output):** `US$ 2,50` por 1 milhão de tokens.
- **Consumo médio estimado por pedido quando a IA é acionada:**
  - `~450` tokens de entrada (*system prompt* enxuto + texto limpo do canal + âncora temporal + contexto de turno anterior quando multi-turno).
  - `~120` tokens de saída (JSON estruturado de entidades — a resposta final ao usuário continua sendo gerada por templates determinísticos a custo zero).
  - **Custo unitário por chamada LLM:** `(450 × 0,30 + 120 × 2,50) / 1.000.000 = US$ 0,000435` (**US\$ 0,435 por 1.000 chamadas**).
- **Taxa de câmbio de referência:** `US$ 1,00 = R$ 5,50`.

---

## 2. Comparativo Claro nos 3 Cenários de Acionamento de IA (0% · 50% · 100%)

### 2.1. Cenários no Exercício (8.000 pedidos)

| Cenário de Acionamento de IA | Chamadas LLM (`gemini-3.5-flash-lite`) | Tokens Entrada / Saída | Custo em API (USD) | Custo em API (BRL) | Observação |
| :--- | ---: | ---: | ---: | ---: | :--- |
| **Cenário 1 — 0% de chamadas em IA *(medido no exercício)*** | **0** | 0 / 0 | **US\$ 0,00** | **R\$ 0,00** | 100% dos 8.000 pedidos resolvidos pelo *Fast-Path* determinístico em Go (`p50 ~13–15 ms`). |
| **Cenário 2 — 50% de chamadas em IA *(híbrido conservador)*** | **4.000** | 1,80M / 0,48M | **US\$ 1,74** | **R\$ 9,57** | Simula entrada corporativa mais informal, metade indo ao *fast-path* e metade ao `gemini-3.5-flash-lite`. |
| **Cenário 3 — 100% de chamadas em IA *(LLM em todo pedido)*** | **8.000** | 3,60M / 0,96M | **US\$ 3,48** | **R\$ 19,14** | Teto máximo de custo caso 100% dos pedidos passem pela extração via `gemini-3.5-flash-lite`. |

### 2.2. Projeção Mensal em Produção (10k · 30k · 100k pedidos/mês)

| Volume mensal | **0% IA** *(100% Fast-Path)* | **50% IA** *(Híbrido 50/50)* | **100% IA** *(LLM em todos)* | Economia do Híbrido (50%) vs. 100% IA |
| :--- | ---: | ---: | ---: | ---: |
| **10.000 pedidos/mês** | **US\$ 0,00** (R\$ 0,00) | **US\$ 2,18** (~R\$ 11,96) | **US\$ 4,35** (~R\$ 23,93) | **-50,0%** |
| **30.000 pedidos/mês** | **US\$ 0,00** (R\$ 0,00) | **US\$ 6,53** (~R\$ 35,89) | **US\$ 13,05** (~R\$ 71,78) | **-50,0%** |
| **100.000 pedidos/mês** | **US\$ 0,00** (R\$ 0,00) | **US\$ 21,75** (~R\$ 119,63) | **US\$ 43,50** (~R\$ 239,25) | **-50,0%** |

---

## 3. Custo de Desenvolvimento (Contagem de Tokens da Sessão)

Mesmo tendo sido consumidos **dentro da cota/limite de assinatura mensal** (sem fatura incremental de API paga à parte), para transparência de **FinOps (TCO real do projeto)** contabilizamos abaixo o volume de tokens e o **custo econômico equivalente em tabela pública de API** gastos no desenvolvimento desta solução.

> **Nota metodológica de transparência:** o ambiente sandbox da VM não expõe a telemetria bruta de faturamento do provedor (`usageMetadata` por turno). Por isso, a contagem abaixo é uma **estimativa auditável *bottom-up*** baseada nos artefatos verificáveis produzidos na sessão:
> - **Código e documentação autorados no Git (5 commits, 85 arquivos — excluindo `results/predicoes.csv` e lockfiles):** `452.372 caracteres` (**~113.093 tokens** líquidos finais, sendo ~48,6k Go, ~32,0k React/TS/CSS, ~15,3k Python, ~12,9k Docs/Contratos e ~4,4k SQL/Infra), totalizando `12.307` linhas adicionadas ao longo das iterações.
> - **Dinâmica da sessão agêntica:** ~150 turnos de engenharia no agente principal (com 1 compactação de contexto, leituras de arquivos, saídas de terminal/testes e tokens de raciocínio) + **3 execuções do subagente `browser`** (`70 passos` somados: 28 + 8 + 34, em modelo `Flash`) + sessão anterior de criação do PRD no chat do Google Gemini (modelo **Neon**).

### 3.1. Inventário de Tokens e Custo Equivalente de Desenvolvimento

| Componente do Desenvolvimento | Modelo / Referência de Tabela | Tokens Entrada (Cache / Fresh) | Tokens Saída (incl. raciocínio) | Total de Tokens | Custo Equivalente (c/ Cache ~80%) | Teto sem Cache |
| :--- | :--- | ---: | ---: | ---: | ---: | ---: |
| **Sessão Principal (Arquitetura, Código, Testes, Docs)** | Google Antigravity *(ref. tier Pro: US\$ 1,25/1M in · US\$ 0,125 cached · US\$ 10,00/1M out)* | **8,25M** *(6,60M / 1,65M)* | **0,36M** *(113k final + 67k iter. + 180k thinking)* | **8,61M** | **US\$ 6,49** (~R\$ 35,68) | US\$ 13,91 (~R\$ 76,52) |
| **Validação E2E no Navegador (3 subagentes, 70 passos)** | Subagente `browser` *(ref. tier Flash: US\$ 0,30/1M in · US\$ 0,03 cached · US\$ 2,50/1M out)* | **1,75M** *(1,20M / 0,55M)* | **0,042M** | **1,79M** | **US\$ 0,31** (~R\$ 1,68) | US\$ 0,63 (~R\$ 3,46) |
| **Criação do PRD (sessão anterior)** | Chat Google Gemini — modelo **Neon** *(estimativa conservadora)* | **0,05M** | **0,015M** | **0,065M** | **US\$ 0,21** (~R\$ 1,17) | US\$ 0,21 (~R\$ 1,17) |
| **TOTAL DE DESENVOLVIMENTO (CAPEX / Build)** | — | **10,05M** | **0,417M** | **~10,47M** | **US\$ 7,01 (~R\$ 38,53)** | **US\$ 14,76 (~R\$ 81,15)** |

- **Separação FinOps (Build vs. Run):**
  - **Build / Desenvolvimento (custo único — coberto na cota mensal):** **~10,47M tokens** → equivalente a **~US\$ 7,01 (~R\$ 38,53)** com *prompt caching* (ou **~US\$ 14,76 / ~R\$ 81,15** no teto sem cache).
  - **Run / Operação no Exercício (8.000 pedidos):** **0 tokens** em API de runtime (**US\$ 0,00 / R\$ 0,00** no cenário medido de 0% IA; **US\$ 1,74 / R\$ 9,57** a 50% IA; **US\$ 3,48 / R\$ 19,14** a 100% IA).

---

## 4. Estimativa de Infraestrutura em Produção (Nuvem)

Como o agente em Go 1.27 consome ~30–60 MB de RAM por réplica e sustenta **>270 req/s** por instância, a infraestrutura necessária para até 100k pedidos/mês é muito enxuta:

| Recurso | Especificação sugerida (AWS / GCP) | Custo mensal estimado |
| :--- | :--- | ---: |
| **PostgreSQL 19 Gerenciado** (`consulta` + `conversas` + `auditoria`) | 2 vCPU, 4 GB RAM, 50 GB SSD (RDS / Cloud SQL) | ~US\$ 55 – 85 / mês |
| **Agente Go (`finance-agent`)** | 2 réplicas (0,5 vCPU, 256 MB RAM — Cloud Run / ECS Fargate) | ~US\$ 15 – 25 / mês |
| **Frontend React 19.3 (`web`)** | Estático em CDN (CloudFront / Cloud Storage) ou container Nginx leve | ~US\$ 2 – 5 / mês |
| **Job ETL Assíncrono (Python 3.15)** | Execução agendada diária/horária (Batch / Cloud Run Jobs) | ~US\$ 2 – 5 / mês |
| **Total Infraestrutura + IA (30k pedidos/mês, cenário 50% IA)** | **~US\$ 81 – 127 / mês (~R\$ 445 – R\$ 698 / mês)** | — |

---

## 5. Alavancas de Otimização FinOps Implementadas

1. **Curto-circuito no Gate de Identidade (Precedência 1):** remetentes não cadastrados são escalados antes de qualquer chamada ao LLM ou consulta de comprovantes.
2. **Roteamento Híbrido (*Fast-Path* primeiro):** pedidos com protocolo explícito, folha padrão, estrutura clara de fornecedor + data/valor e respostas curtas de follow-up multi-turno (`"14/05"`, `"R$ 5.230,10"`) são resolvidos em Go em `<1 ms` a custo zero.
3. **Templates Determinísticos na Saída:** elimina 100% dos tokens de redação livre (reduzindo a parcela mais cara do pricing — output tokens — e blindando contra alucinação e vazamento bancário).
4. **Limpeza de Ruído por Canal antes do NLU:** remoção de assinaturas corporativas, avisos legais, histórico de threads de e-mail e marcações internas do Slack reduz os tokens de entrada quando o LLM é acionado.
5. **Context Caching & Desacoplamento de Modelo:** em produção com alto volume de chamadas LLM, o *system prompt* estático é elegível a *prompt caching* (`US$ 0,03 / 1M` — desconto de 90% na entrada), e a porta `ports.NLUExtractor` permite trocar de modelo/provedor por variável de ambiente (`GEMINI_MODEL`).
6. **Observabilidade FinOps por Transação:** cada evento em `auditoria.audit_events` registra `ia_acionada`, `modelo_ia`, `tokens_entrada`, `tokens_saida` e `custo_estimado_usd`, consolidados ao vivo na aba **Visão Geral & FinOps** do painel React 19.3.
