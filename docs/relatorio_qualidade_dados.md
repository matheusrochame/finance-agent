# Relatório de Qualidade de Dados — Fluxo A (ETL)

Este documento consolida o diagnóstico de qualidade realizado pelo pipeline **Fluxo A** (`etl/`, Python 3.15) sobre os **175 arquivos legados** de comprovantes de pagamento e os **cadastros mestres** (`centros_de_custo.xlsx`), detalhando todos os defeitos encontrados, o tratamento aplicado a cada caso e os critérios objetivos de quarentena/descarte.

> **Nota de reprodutibilidade:** ao executar `make etl`, a versão atualizada em tempo real deste relatório também é gerada em `output/data_quality_report.md` / `.json` e exibida na aba **Qualidade de Dados** do painel React 19.3 (incluindo o explorador paginado da tabela `consulta.quarentena_comprovantes`).

---

## 1. Resumo Quantitativo da Ingestão

| Métrica | Quantidade | Observação |
| :--- | ---: | :--- |
| Arquivos XML processados | **100** | Layouts `v1` (`<pagamento>`) e `v2` (`<Registro>`), às vezes mistos no mesmo arquivo |
| Arquivos TXT processados | **50** | 3 layouts: delimitado por `;` (20), delimitado por `\|` (15) e largura fixa 103 chars (15) |
| Arquivos Excel processados | **25** | Múltiplas abas com 3 variações de cabeçalho e ordem de colunas |
| **Total de registros válidos carregados** | **149.009** | **99,33%** de aproveitamento seguro (XML: 49.678 · TXT: 49.620 · Excel: 49.711) |
| **Protocolos únicos (canônicos)** | **147.170** | Chave normalizada `PAG-2026-NNNNNN` |
| Grupos com duplicidade / múltiplas vias | **1.839** | Mesmo protocolo presente em mais de um arquivo/registro |
| Pagamentos resolvidos para 2ª via | **499** | Regra 3: prevalece a 2ª via mais recente com *backfill* de campos faltantes da 1ª via |
| **Registros colocados em quarentena** | **1.004** | **0,67%** — irrecuperáveis com segurança, isolados em `consulta.quarentena_comprovantes` |
| Comprovantes de Folha (`CC-RH-02`) | **4** | Restritos exclusivamente a RH e Finanças (Regra 1) |
| Cadastros Mestres carregados | **1.883** | 54 Centros de Custo · 1.805 Fornecedores · 24 Solicitantes |
| Tempo total de processamento (ETL + COPY) | **~27 s** | Carga atômica via `psycopg` `COPY` no PostgreSQL 19 |

---

## 2. Mapeamento de Defeitos Encontrados e Tratamentos Aplicados

### 2.1. Arquivos XML (100 arquivos)
| Defeito encontrado | Ocorrências | Como foi tratado |
| :--- | ---: | :--- |
| `&` sem escape em razões sociais (ex.: `A & B Ltda` causando `xmlParseEntityRef`) | **3 arquivos** | Pré-sanitização determinística com regex negativa (`&(?!amp;\|lt;\|gt;\|quot;\|apos;\|#\d+;\|#x[0-9a-fA-F]+;)` → `&amp;`) antes do parse (`XML_REPAIRED_UNESCAPED_AMP`). |
| Tags `<CC>` ou `<tipo>` abertas sem tag de fechamento na linha | **3 arquivos** | Fechamento sintático cirúrgico antes da próxima tag (`XML_REPAIRED_UNCLOSED_TAG`). |
| `</pagamento>` ausente causando aninhamento indevido de ~278 registros consecutivos | **5 arquivos** | Parse com `lxml.etree.XMLParser(recover=True)` combinado com iteração recursiva `root.iter("pagamento", "Registro")`, recuperando 100% dos nós válidos (`XML_RECOVERED_SYNTAX_ERROR`). |
| Truncamento no fim do arquivo (EOF) quebrando o último registro | **3 arquivos** | Registros anteriores preservados integralmente; o último nó truncado sem protocolo/campos válidos é enviado para quarentena. |

### 2.2. Arquivos TXT (50 arquivos)
| Defeito encontrado | Ocorrências | Como foi tratado |
| :--- | ---: | :--- |
| Codificação diferente de UTF-8 (Windows-1252 / ISO-8859-1 corrompendo acentos) | **8 arquivos** | Decodificação UTF-8 estrita com *fallback* automático para `cp1252` (`TXT_NON_UTF8_ENCODING`). |
| Linhas de rodapé/totalizador (`TOTAL\|1000\|...`) misturadas aos registros | **12 linhas** | Detectadas pelo prefixo `TOTAL\|`/`TOTAL;` e ignoradas com contabilização explícita (`TXT_IGNORED_FOOTER_ROW`). |
| Delimitador `\|` duplicado após a data (`data\|\|favorecido\|...`, 10 colunas) | **68 linhas** | Remoção segura da coluna vazia redundante após validação estrutural (`TXT_RECOVERED_EXTRA_PIPE_DELIMITER`). |
| Delimitador `;` ausente colando colunas adjacentes (`data+valor`, `valor+favorecido`, `favorecido+cnpj`) | **56 linhas** | Separação determinística por regex de fronteira estrita (`TXT_RECOVERED_MISSING_SEMI_DATE_VAL`: 23, `VAL_FAV`: 25, `FAV_CNPJ`: 8). Linhas ambíguas (37) foram colocadas em quarentena. |
| Protocolo sem hífens na largura fixa (`PAG2026139293`) | **14.858 registros** | Normalizado para o formato canônico `PAG-2026-NNNNNN` (`NORMALIZED_PROTOCOL_FORMAT`). |
| Razão social em caixa alta sem acentos e espaços duplos na largura fixa | **~15.000 registros** | Padronização via `fornecedores.razao_social` quando há match exato por CNPJ, além de coluna `favorecido_normalizado` (NFKD sem acentos) para busca exata e `pg_trgm`. |
| Linhas de largura fixa truncadas (`len < 103`, sem protocolo/via) | **68 linhas** | Irrecuperáveis — isoladas em quarentena (`TXT_QUARANTINED_TRUNCATED_FIXED`). |

### 2.3. Arquivos Excel (25 planilhas)
| Defeito encontrado | Ocorrências | Como foi tratado |
| :--- | ---: | :--- |
| Abas auxiliares de lookup (`aux`) sem comprovantes | **9 abas** | Detecção dinâmica da linha de cabeçalho; abas sem cabeçalho compatível são ignoradas com segurança (`EXCEL_SKIPPED_AUX_SHEET`). |
| Linhas de título, linhas em branco e cabeçalhos em posições/nomes variados | **49 abas** | Mapeamento dinâmico dos 3 esquemas encontrados (`ID`/`Protocolo`, `Dt. Pagamento`/`Data`/`data_pgto`, `Valor (R$)`/`Valor`/`vlr`, etc.). |
| Linhas de rodapé (`Total`) ao final das abas | **32 linhas** | Filtradas pelo prefixo `total` na primeira célula não vazia (`EXCEL_IGNORED_FOOTER_ROW`). |
| Datas armazenadas como inteiros seriais do Excel (ex.: `46133`) | **15.136 registros** | Convertidas pela época oficial do Excel (`1899-12-30 + serial`, `NORMALIZED_EXCEL_SERIAL_DATE`). |
| Valores mistos (`float`, `int`, `"R$ 13.978,52"`, `None`) | **~50.000 registros** | Conversor determinístico com `Decimal` armazenando **sempre `BIGINT` em centavos** (elimina erro de ponto flutuante). |

### 2.4. Normalização de Campos, Enriquecimento Cadastral e Deduplicação
| Defeito / Condição | Ocorrências | Como foi tratado |
| :--- | ---: | :--- |
| Datas com ano de 2 dígitos (`06/02/26`) ou mês por extenso (`07-jan-2026`) | **23.804 registros** | Normalizados para `DATE` ISO (`YYYY-MM-DD`, `NORMALIZED_TWO_DIGIT_YEAR`). |
| Ano divergente na data vs. ano do protocolo (ex.: `2027-10-14` com `PAG-2026-139307`) | **161 registros** | Corrigido de forma determinística usando o ano do protocolo (`RECOVERED_DATE_YEAR_FROM_PROTOCOL`). |
| Mês e dia invertidos (`MM/DD/YYYY` com mês > 12) | **37 registros** | Recuperado por inversão segura quando a data BR direta é inválida (`RECOVERED_SWAPPED_MONTH_DAY`). |
| CNPJ sem pontuação (14 dígitos) ou ausente no comprovante | **15.237 / 3.011** | Formatado para `XX.XXX.XXX/XXXX-XX` (`NORMALIZED_CNPJ_FORMAT`) e recuperado do cadastro de fornecedores quando há match exato pelo nome (`RECOVERED_CNPJ_FROM_MASTER`). |
| Centro de Custo ausente (`1.555`) ou inválido/inexistente (`2.454`) | **3.962 recuperados / 47 sem resolução** | Aplicada a **Regra 2**: *fallback* para `fornecedores.centro_custo_padrao` (`centro_custo_inferido = TRUE`). Os **47** registros sem CC nem fornecedor mapeado permanecem com `area_dona = NULL` e caem em **fail-closed (`escalar`)** caso sejam solicitados. |
| Datas ausentes (`1.196`), inválidas (`533`) ou valores ausentes/não-positivos (`1.911`) | **~3.640 campos** | Mantidos como `NULL` sem invenção de dados (Regra 5); quando há 2ª via/cópia do mesmo protocolo com o campo preenchido, realiza-se *backfill* seguro entre vias do mesmo pagamento. |
| Múltiplas vias / cópias do mesmo protocolo | **1.839 grupos (499 2ª via)** | **Regra 3:** todos os registros são mantidos para linhagem, mas exatamente um registro por protocolo recebe `is_canonical = TRUE` priorizando `(via DESC, emitido_em DESC, completude DESC, arquivo ASC)`. |
| Exposição de contas bancárias e códigos de barras nos legados | **149.009 registros** | **Regra 4 aplicada já na ingestão:** códigos de barras viram `[BOLETO_OMITIDO]` e contas preservam no máximo os 4 últimos dígitos (`****5072`). |

---

## 3. O que foi Sinalizado e Colocado em Quarentena (1.004 registros)

Nenhum registro com defeito irrecuperável foi descartado silenciosamente: todos os **1.004 registros** estão auditáveis em `consulta.quarentena_comprovantes` (com `arquivo`, `origem_formato`, `linha_ou_ref`, `motivo`, `protocolo_bruto` e `snippet_sanitizado`):

| Motivo de Quarentena | Registros | Justificativa de Negócio |
| :--- | ---: | :--- |
| `MISSING_PROTOCOL` | **887** | Sem identificador `PAG-YYYY-NNNNNN` não é possível garantir rastreabilidade nem deduplicação segura entre vias. |
| `FIXED_TRUNCATED_LEN_*` (linhas truncadas `< 103` chars) | **68** | Linhas cortadas antes do campo protocolo/via no layout CNAB fixo. |
| `SEMICOLON_COLS_8` (ambiguidade de delimitador `;`) | **37** | Separação não determinística; quarentenado para evitar corrupção silenciosa de valor/fornecedor. |
| `INVALID_PROTOCOL_FORMAT` | **9** | Identificador corrompido fora do padrão `PAG-YYYY-NNNNNN`. |
| `MISSING_FAVORECIDO` | **3** | Registro sem beneficiário identificável. |
| **Total em Quarentena** | **1.004** | **0,67% da base bruta — 100% auditável.** |
