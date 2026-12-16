# Registro do Uso de Inteligência Artificial

Este documento registra com transparência as ferramentas de IA utilizadas na concepção, desenvolvimento e operação do projeto, os principais prompts e o julgamento crítico aplicado sobre cada sugestão (o que foi **aceito**, **ajustado** ou **rejeitado**).

---

## 1. Ferramentas de IA Utilizadas

| Etapa | Ferramenta / Modelo | Papel desempenhado |
| :--- | :--- | :--- |
| **Criação e estruturação do PRD** | **Chat do Google Gemini (modelo Neon)** *(em sessão anterior)* | Elaboração inicial do PRD — contextualização do problema de negócio, premissas inegociáveis (*fail-closed*, tempo real), ordem de precedência das 6 regras e requisitos de auditoria/FinOps. |
| **Análise do PRD, arquitetura e codificação assistida** | **Google Antigravity** (assistente de engenharia agêntico) | Entrevista estruturada de requisitos (`/grill-me`), análise exploratória da base, geração assistida de código (Python 3.15, Go 1.27, SQL PostgreSQL 19, React 19.3), implementação de conversação multi-turno, execução de testes e validação visual no navegador. |
| **Runtime do Agente (módulo NLU desacoplado)** | **Google Gemini (`gemini-3.5-flash-lite`)** via `ports.NLUExtractor` | Extrator estruturado (JSON Schema) plugável para mensagens livres complexas que não sejam resolvidas pelo *fast-path* determinístico. |

---

## 2. Principais Prompts e Fluxo de Trabalho Conduzido

1. **Alinhamento arquitetural estruturado (`/grill-me`):**
   - *Prompt:* `"/grill-me faça uma análise do PRD vamos planejar o desenvolvimento"` + especificação completa do PRD.
   - *Resultado:* mapeamento sistemático de todas as dependências antes de escrever código (fonte de dados, stack poliglota, banco de dados, estratégia híbrida de IA, modo *replay* via HTTP real, auditoria assíncrona e divisão 70/30 de validação).
2. **Direcionamento de stack moderna e performance:**
   - *Prompt:* `"A normalização de dados pode ser em Python. Para o agente em si, focado em performance, utilize Go"` e `"utilize as versões mais recentes do postgres, go e python"`.
   - *Resultado:* arquitetura poliglota usando **PostgreSQL 19.0**, **Go 1.27.5** e **Python 3.15.2**.
3. **Resiliência e desacoplamento:**
   - *Prompt:* `"a arquitetura do código precisa ser desacoplada, de forma que a substituição de um modelo não impacte no core da regra de negócio"` e `"A auditoria nunca pode impedir o fluxo de ser executado... coloque os registros de auditoria em background para ser processado"`.
   - *Resultado:* arquitetura Hexagonal (`ports.NLUExtractor`) e worker assíncrono em Go (*buffered channel* + *batch insert* + *fallback* JSONL local + *graceful drain*).
4. **Ergonomia operacional e containerização:**
   - *Prompt:* `"O docker compose precisa subir tanto o banco como o agente. O etl e eval pode continuar como comando separado... pasta de input e outra de output ignoradas pelo git... make setup"`.
   - *Resultado:* `agent/Dockerfile`, `docker-compose.yml` completo, `input/` + `output/` ignorados com `.gitkeep` e target `make setup`.
5. **Visualização executiva e operacional (`/plan`):**
   - *Prompt:* `"/plan Precisamos de um frontend em React na última versão para mostrar os relatórios de forma fácil"`.
   - *Resultado:* plano aprovado e implementado em **React 19.3.1 + Vite 8.4.4 + Nginx 1.27** conectado a 5 endpoints read-only `/v1/reports/*` no agente Go.

---

## 3. Julgamento Crítico — O que foi Aceito, Ajustado e Rejeitado

| Sugestão / Ponto avaliado | Decisão | Justificativa técnica / evidência |
| :--- | :---: | :--- |
| **Stack monolítica em Python (FastAPI + CLI)** | **Rejeitado** | Substituído por **Python 3.15 no ETL** + **Go 1.27 no agente em tempo real**, otimizando throughput (274–292 req/s via HTTP real) e rigidez de tipos no motor de políticas. |
| **SQLite como banco ponte entre ETL e Agente** | **Rejeitado** | Substituído por **PostgreSQL 19** em Docker Compose com `pg_trgm`, separação de roles (`consulta` read-only vs. `auditoria` append-only) e trigger de imutabilidade, mais fiel a produção multi-instância. |
| **Replay rodando in-process sem passar pela pilha HTTP** | **Rejeitado** | Exigido que o `replay` dispare requisições HTTP reais contra os endpoints `/v1/ingest/{csv,slack,email}` do servidor `serve`, validando serialização, concorrência e rede de ponta a ponta. |
| **Auditoria síncrona no caminho crítico do atendimento** | **Rejeitado** | Movida para worker assíncrono em background com canal com buffer e *fallback* JSONL sanitizado, garantindo que auditoria nunca derrube nem atrase o atendimento principal. |
| **Roteamento híbrido (Fast-Path + LLM só no fallback) + templates determinísticos** | **Aceito** | Eliminou risco de alucinação/vazamento na resposta, zerou custo de API nos 8.000 pedidos e manteve porta `NLUExtractor` pronta para texto livre fora do padrão. |
| **Split estratificado 70/30 nos 200 casos de treino (`140` calibração / `60` validação cega)** | **Aceito** | Evitou overfitting: após calibrar em `train_140` (100%), a avaliação cega única em `holdout_60` atingiu **60/60 (100,00%)** e **0,00%** de violação. |
| **Threshold inicial `pg_trgm >= 0.48` na busca de fornecedores** | **Ajustado** | Na 1ª calibração em `train_140`, causou 1 falso positivo (`PED-3231`: fornecedor inexistente `"Gaivota Construções"` casou com `"Rota Construções Ltda"` em `0.50`). Recalibrado com evidência estatística para `sim >= 0.65` + primeira palavra `>= 0.30` (separação limpa entre `0.50` e `0.75–0.85` dos erros reais de grafia). |
| **Regex inicial de extração de fornecedor e sufixo `S.A.`** | **Ajustado** | Revisão dos 13 erros iniciais em `train_140` mostrou captura da finalidade `"para a prestação de contas"` e corte no ponto de `"S.A."` (`PED-1858`). Ajustado com testes unitários dedicados, elevando `train_140` de 90% para **100% (140/140)**. |
| **Cache de solicitantes travado no startup do container Go** | **Ajustado** | Identificado risco ao subir `agent` no Docker Compose antes de rodar `make etl`: o cache ficaria vazio até reiniciar o container. Corrigido com *fallback* ao PostgreSQL e aquecimento automático sob demanda. |
| **Rótulo "Integridade do Log (Regra 4): 0,00%" na aba Auditoria do React** | **Ajustado** | Detectado durante validação visual no navegador: o texto sugeria integridade `0%` quando o valor representava a taxa de vazamento bancário (`0,00%`). Renomeado para **`Vazamento Bancário (Regra 4): 0,00%`**. |
| **Dados em diretório externo fora da raiz do projeto** | **Ajustado** | Movido para `input/` e `output/` dentro da raiz do projeto (ambas ignoradas pelo Git com `.gitkeep`), simplificando o onboarding local com `make setup`. |
