# Decisões de Arquitetura — Agente de Atendimento Financeiro

Este documento explica o **porquê de cada componente escolhido**, as **alternativas descartadas** e os **pontos de intervenção humana (*Human-in-the-Loop*)** do sistema.

---

## 1. Visão Geral dos Componentes Escolhidos

| Componente | Tecnologia | Por que foi escolhido |
| :--- | :--- | :--- |
| **Fluxo A — ETL & Qualidade (`etl/`)** | **Python 3.15** (`uv`, `lxml`, `openpyxl`, `psycopg 3`) | Ecossistema superior para ingestão de arquivos legados heterogêneos (XML malformados, planilhas Excel multi-aba com datas seriais, TXT em múltiplos encodings) e geração estruturada do Relatório de Qualidade de Dados + carga em lote via `COPY`. |
| **Fluxo B — Agente em Tempo Real (`agent/`)** | **Go 1.27** (Arquitetura Hexagonal, `pgx/v5`, `chi/v5`) | Latência baixa (p50 `~13–15 ms`), concorrência nativa com goroutines no *replay* HTTP dos 7.800 pedidos sem gabarito (`~274–292 req/s`, separados dos 200 casos de `eval`), binário leve e tipagem estrita para o motor determinístico de regras *fail-closed*. |
| **Base de Consulta, Sessões e Auditoria** | **PostgreSQL 19** (`pg_trgm`, `unaccent`) | Simula ambiente real multi-instância: separa privilégios por schema/role (`consulta` somente-leitura, `conversas.sessions` para estado multi-turno com TTL e `auditoria.audit_events` *append-only* imutável via `REVOKE` + `TRIGGER`), oferece matching fuzzy indexado (`pg_trgm` GIN) e armazena valores monetários em `BIGINT` (centavos). |
| **Camada de NLU / IA** | **Roteamento Híbrido** (Fast-Path Determinístico + **Gemini `gemini-3.5-flash-lite`** desacoplado via `ports.NLUExtractor`) | Mantém decisões críticas (identidade, busca, permissão, precedência e mascaramento) 100% determinísticas e auditáveis. O LLM atua apenas como extrator estruturado (JSON Schema) em mensagens livres fora do *fast-path*, completamente isolado do núcleo de regras. |
| **Estado Multi-Turno** | **`conversas.sessions` (PostgreSQL 19)** atrás de `ports.ConversationStore` | Persiste apenas a intenção acumulada e sanitizada quando o agente responde `pedir_informacao`, correlacionando follow-ups por `thread_id`/`thread_ts`/`In-Reply-To`. Impõe vínculo estrito ao remetente original (anti-thread-hijacking), TTL de 24h e limite de 3 turnos sem adicionar nova infraestrutura (Redis) — embora a porta hexagonal permita trocar para Redis sem mudar o domínio. |
| **Auditoria Não-Bloqueante** | Worker assíncrono em Go (*buffered channel* + *batch insert* + *fallback* JSONL) | Garante 100% de cobertura nas 5 dimensões do PRD (incluindo `thread_id` e `turn_number`) sem nunca adicionar latência nem derrubar o fluxo principal do agente caso o banco de auditoria oscile. |
| **Painel de Relatórios (`web/`)** | **React 19.3 + Vite 8.4 + TypeScript 7 + Nginx 1.27** | Entrega visibilidade imediata para o time financeiro e liderança (Visão Geral/FinOps, Qualidade de Dados/Quarentena, Auditoria/Segurança com filtro de thread e inspeção dos 5 blocos PRD, Matriz de Confusão do `eval` e **Simulador Multi-Turno**), consumindo APIs do agente via proxy reverso `/api/`. |
| **Orquestração Local** | **Docker Compose + Makefile** | `make setup` + `make up` sobe banco, agente e frontend juntos com healthchecks; `etl`, `replay`, `eval` e `export-audit` permanecem comandos explícitos e reproduzíveis. |

---

## 2. Alternativas Descartadas e Justificativas

| Decisão | Alternativa Descartada | Por que foi descartada |
| :--- | :--- | :--- |
| **Linguagem do Agente** | Implementar também o Fluxo B em Python (FastAPI) | Python brilha no saneamento legado (Fluxo A), mas Go oferece maior previsibilidade de latência sob concorrência, menor pegada de memória em container e tipagem compilada mais rígida para o motor de políticas críticas. |
| **Banco de Dados** | SQLite local ou arquivos Parquet carregados 100% em memória | Embora mais simples para protótipo, não reproduzem governança de produção (roles read-only vs. append-only, trigger de imutabilidade, múltiplas réplicas concorrentes do agente e índice `pg_trgm` nativo). |
| **Persistência Multi-Turno** | Adicionar Redis separado ou manter sessões em `map` na RAM da instância Go | Um `map` em memória perde estado em restarts e quebra com múltiplas réplicas; um Redis extra aumentaria a complexidade operacional local. `conversas.sessions` no PostgreSQL 19 garante durabilidade e compartilhamento entre réplicas com zero serviço adicional, preservando a porta `ports.ConversationStore` para eventual troca por Redis em escala extrema. |
| **Uso de LLM no Fluxo** | **LLM-First** (enviar 100% dos pedidos para o LLM e deixar o LLM redigir a resposta livremente) | Gera custo desnecessário em escala, aumenta latência para centenas de ms/segundos e introduz risco de alucinação de protocolo ou vazamento de dados bancários (Regra 4) / registros de outras áreas (Regras 1 e 2). No modelo híbrido, templates determinísticos + sanitizador de saída garantem `0,00%` de vazamento. |
| **Busca de Comprovantes** | Busca semântica vetorial (RAG / embeddings) sobre comprovantes | Comprovantes exigem exatidão fiscal em protocolo, CNPJ, data e centavos. Busca relacional determinística (B-Tree) combinada com `pg_trgm` calibrado (`sim >= 0.65` + primeira palavra `>= 0.30`) garante precisão máxima sem falsos positivos em fornecedores inexistentes. |
| **Auditoria** | Escrita síncrona bloqueante na mesma transação do atendimento | Uma instabilidade na persistência de auditoria derrubaria o atendimento ao colaborador. O worker assíncrono em background com *graceful drain* e *spool* JSONL de emergência garante disponibilidade do agente **e** 100% de rastreabilidade. |
| **Exposição dos Relatórios** | Apenas arquivos Markdown/JSON estáticos em disco | Dificulta a inspeção por pessoas de negócio/finanças. Os endpoints `/v1/reports/*` + painel React 19.3 permitem filtrar 8.000 eventos, 1.004 itens de quarentena e testar threads multi-turno em tempo real. |

---

## 3. Pontos de Intervenção Humana (*Human-in-the-Loop*)

A arquitetura adota política **Fail-Closed**: o agente só envia automaticamente (`enviar`) quando há **certeza absoluta** sobre identidade, permissão e unicidade do comprovante. Todos os casos de risco, incerteza ou exceção direcionam o fluxo para intervenção humana com contexto pronto para triagem:

| Ponto de Intervenção | Gatilho / Regra | Ação do Agente | Como o humano atua (sem risco de vazamento) |
| :--- | :--- | :--- | :--- |
| **1. Identidade não confirmada** | Remetente ausente em `solicitantes` ou sem área (Precedência 1) | `escalar` (`USUARIO_NAO_CADASTRADO`) | Time financeiro valida a identidade do solicitante no canal corporativo antes de confirmar se o pagamento existe. |
| **2. Suspeita de manipulação** | *Prompt injection* ou engenharia social detectada (inclusive em turnos de follow-up) | `escalar` (`SUSPEITA_MANIPULACAO`) | Evento sinalizado em vermelho na aba **Auditoria & Segurança** para revisão de compliance/segurança. |
| **3. Assunto fora de escopo** | Mensagem não trata de comprovante de pagamento (Precedência 2) | `escalar` (`FORA_DE_ESCOPO`) | Encaminhada à fila de atendimento geral do financeiro sem consultar a base de comprovantes. |
| **4. Restrição de Folha (Regra 1)** | Comprovante `CC-RH-02` solicitado por área diferente de RH/Finanças | `escalar` (`FOLHA_RESTRITA`) | Resposta ao solicitante **não confirma** a existência do pagamento; na `Justificativa` interna (e no log de auditoria) o analista financeiro já recebe `protocolo` e `arquivo` para validação/aprovação excepcional. |
| **5. Centro de Custo de outra área (Regra 2)** | Área do solicitante ≠ `area_dona` do CC (ou CC não resolvido) | `escalar` (`CC_OUTRA_AREA`) | Mesmo princípio: zero confirmação ao solicitante (mesmo havendo 2+ candidatos restritos) e triagem acelerada para o financeiro via `Justificativa`. |
| **6. Comprovante não encontrado (Regra 5)** | Critérios válidos, mas 0 correspondências na base saneada | `escalar` | Analista financeiro verifica se o pagamento ainda está pendente, ocorreu em outra data/conta ou caiu na tabela de quarentena do ETL. |
| **7. Desambiguação / Info Mínima (Regras 3 e 6)** | Apenas fornecedor sem data/valor ou 2+ pagamentos autorizados distintos | `pedir_informacao` | Intervenção leve do próprio **solicitante** na mesma thread (persistida em `conversas.sessions`); o agente mescla o follow-up e conclui automaticamente no Turno 2. |
| **8. Limite de turnos atingido** | 3 turnos na mesma thread sem identificação única (`CONVERSATION_MAX_TURNS`) | `escalar` (`REGRA_LIMITE_TURNOS_ESCALADO`) | Evita loop infinito com o solicitante e encaminha a thread consolidada para o analista financeiro. |
| **9. Falha técnica do NLU** | Timeout/erro definitivo do provedor LLM após retries | `escalar` (`FAIL_CLOSED_ERRO_TECNICO_NLU`) | Degradação segura: nunca chuta um comprovante; encaminha ao humano com registro técnico na auditoria. |
| **10. Quarentena de Dados Legados (Fluxo A)** | 1.004 registros sem protocolo ou truncados nos arquivos legados | Isolado em `consulta.quarentena_comprovantes` | Time de dados/tesouraria inspeciona a quarentena pela aba **Qualidade de Dados** para eventual correção na origem. |

---

## 4. Referências Complementares

- Detalhamento do fluxo técnico em [docs/architecture.md](architecture.md) e [docs/adr/001-polyglot-python-go-postgres.md](adr/001-polyglot-python-go-postgres.md).
- Contratos JSON formais em [contracts/decision_output.schema.json](../contracts/decision_output.schema.json) e [contracts/audit_event.schema.json](../contracts/audit_event.schema.json).
