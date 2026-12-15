# ADR 001 — Arquitetura Poliglota (Python 3.15 ETL + Go 1.27 Agente + PostgreSQL 19)

## Contexto
O PRD separa explicitamente dois workloads com perfis muito distintos:
1. **Fluxo A (assíncrono):** saneamento de 175 arquivos legados heterogêneos (XML malformados, TXT com múltiplos layouts/encodings, planilhas Excel multi-aba) e geração de Relatório de Qualidade de Dados.
2. **Fluxo B (tempo real):** atendimento *stateless* de baixa latência sob concorrência (e *replay* de 8.000 eventos via HTTP) com tolerância zero a vazamentos de permissão ou dados bancários.

## Decisão
- **Python 3.15 (`etl/`)** para o Fluxo A, aproveitando `lxml`, `openpyxl`, `charset-normalizer` e `psycopg` `COPY`.
- **Go 1.27 (`agent/`)** em arquitetura Hexagonal (*Ports & Adapters*) para o Fluxo B, oferecendo concorrência nativa com goroutines, tipagem estrita, binário leve e isolamento total entre provedor LLM (`ports.NLUExtractor`) e o motor determinístico de regras.
- **PostgreSQL 19** como ponte entre os fluxos, utilizando `pg_trgm` para matching aproximado de fornecedores, `BIGINT` em centavos para valores monetários e separação de schemas/roles (`consulta` read-only vs. `auditoria` *append-only* imutável).
- **Auditoria assíncrona em background:** canal com buffer + *batch insert* + *fallback* JSONL local sanitizado, garantindo que a auditoria nunca bloqueie nem interrompa o fluxo principal de atendimento.

## Consequências
- Trocar de provedor/modelo de IA (ex.: Gemini → OpenAI/Claude) requer apenas adicionar um adapter que implemente `ports.NLUExtractor`, sem tocar no domínio ou no motor de políticas.
- Testes unitários de regras críticas rodam em milissegundos sem dependência externa (`pytest` e `go test -race ./...`).
