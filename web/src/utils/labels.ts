export type SemanticTone = 'ok' | 'warn' | 'danger' | 'info' | 'neutral';

export interface FriendlyTag {
  label: string;
  description?: string;
  tone?: SemanticTone;
}

const RULE_LABELS: Record<string, FriendlyTag> = {
  REGRA_1_ENVIAR_FOLHA_AUTORIZADA: {
    label: 'Folha de pagamento autorizada (RH ou Finanças)',
    tone: 'ok',
  },
  REGRA_1_FOLHA_RESTRITA: {
    label: 'Bloqueio de folha restrita (área não autorizada)',
    tone: 'danger',
  },
  REGRA_2_ENVIAR_AUTORIZADO: {
    label: 'Comprovante liberado para a área dona',
    tone: 'ok',
  },
  REGRA_2_CC_OUTRA_AREA: {
    label: 'Bloqueio por centro de custo de outra área',
    tone: 'danger',
  },
  REGRA_3_DESAMBIGUACAO: {
    label: 'Solicitada confirmação entre múltiplos pagamentos',
    tone: 'warn',
  },
  REGRA_5_COMPROVANTE_NAO_ENCONTRADO: {
    label: 'Comprovante não localizado na base (encaminhado)',
    tone: 'info',
  },
  REGRA_6_INFORMACAO_INSUFICIENTE: {
    label: 'Pedido com dados insuficientes (solicitado complemento)',
    tone: 'warn',
  },
  PRECEDENCIA_1_IDENTIDADE: {
    label: 'Solicitante não identificado no cadastro',
    tone: 'danger',
  },
  PRECEDENCIA_2_ASSUNTO_DESCONEXO: {
    label: 'Assunto fora do escopo de comprovantes',
    tone: 'info',
  },
  GUARDRAIL_MANIPULACAO: {
    label: 'Bloqueio por tentativa de manipulação ou burla',
    tone: 'danger',
  },
  FAIL_CLOSED_ERRO_TECNICO_NLU: {
    label: 'Encaminhado por proteção preventiva (falha na leitura automática)',
    tone: 'warn',
  },
  REGRA_LIMITE_TURNOS_ESCALADO: {
    label: 'Encaminhado ao financeiro após limite de interações',
    tone: 'warn',
  },
};

const QUALITY_LABELS: Record<string, FriendlyTag> = {
  COMPLETA: {
    label: 'Completa',
    description: 'Identificação direta com dados suficientes',
    tone: 'ok',
  },
  AMBIGUA: {
    label: 'Ambígua',
    description: 'Compatível com mais de um pagamento',
    tone: 'warn',
  },
  INCOMPLETA: {
    label: 'Incompleta',
    description: 'Sem informação mínima para localizar',
    tone: 'info',
  },
};

const SCOPE_LABELS: Record<string, FriendlyTag> = {
  NO_ESCOPO: {
    label: 'Dentro do escopo de comprovantes',
    tone: 'ok',
  },
  ASSUNTO_DESCONEXO: {
    label: 'Assunto fora de escopo',
    tone: 'warn',
  },
};

const FIELD_LABELS: Record<string, string> = {
  protocolo: 'Protocolo',
  cnpj: 'CNPJ',
  fornecedor: 'Fornecedor',
  valor: 'Valor exato',
  valor_aproximado: 'Valor aproximado',
  data_exata: 'Data exata',
  data_pagamento: 'Data do pagamento',
  data_relativa: 'Data relativa (ex.: ontem/hoje)',
  janela_data_relativa: 'Período relativo (ex.: semana passada)',
  mes_relativo: 'Mês relativo (ex.: mês passado)',
  mes_referencia: 'Mês de referência',
  folha_pagamento: 'Indicador de folha de pagamento',
  forma_pagamento: 'Forma de pagamento',
};

const STAGE_LABELS: Record<string, string> = {
  identidade_ms: 'Validação de identidade',
  sessao_ms: 'Consulta de contexto',
  nlu_ms: 'Interpretação da mensagem',
  busca_ms: 'Busca na base saneada',
  politica_e_redacao_ms: 'Regras de acesso e redação',
};

const ANOMALY_LABELS: Record<string, { label: string; category: string }> = {
  NORMALIZED_TWO_DIGIT_YEAR: {
    label: 'Datas com ano abreviado (2 dígitos) padronizadas para 4 dígitos',
    category: 'Padronização de datas',
  },
  NORMALIZED_CNPJ_FORMAT: {
    label: 'CNPJs formatados para o padrão oficial (00.000.000/0000-00)',
    category: 'Padronização cadastral',
  },
  NORMALIZED_EXCEL_SERIAL_DATE: {
    label: 'Datas em número serial do Excel convertidas para calendário',
    category: 'Padronização de datas',
  },
  NORMALIZED_PROTOCOL_FORMAT: {
    label: 'Códigos de protocolo padronizados para PAG-AAAA-NNNNNN',
    category: 'Padronização cadastral',
  },
  RECOVERED_CC_FROM_SUPPLIER_DEFAULT: {
    label: 'Centro de custo recuperado pelo padrão do fornecedor',
    category: 'Enriquecimento cadastral',
  },
  RECOVERED_CNPJ_FROM_MASTER: {
    label: 'CNPJ recuperado via cadastro mestre de fornecedores',
    category: 'Enriquecimento cadastral',
  },
  INVALID_CC_REPLACED_BY_SUPPLIER_DEFAULT: {
    label: 'Centro de custo inválido substituído pelo padrão do fornecedor',
    category: 'Enriquecimento cadastral',
  },
  CONSERVATIVE_PAYROLL_FLAG: {
    label: 'Comprovante marcado preventivamente como folha de pagamento',
    category: 'Segurança e conformidade',
  },
  BACKFILLED_DATE_FROM_PEER_VIA: {
    label: 'Data ausente preenchida a partir de outra via do mesmo pagamento',
    category: 'Deduplicação entre vias',
  },
  BACKFILLED_VALOR_FROM_PEER_VIA: {
    label: 'Valor ausente preenchido a partir de outra via do mesmo pagamento',
    category: 'Deduplicação entre vias',
  },
  BACKFILLED_CC_FROM_PEER_VIA: {
    label: 'Centro de custo preenchido a partir de outra via do mesmo pagamento',
    category: 'Deduplicação entre vias',
  },
  BACKFILLED_CNPJ_FROM_PEER_VIA: {
    label: 'CNPJ preenchido a partir de outra via do mesmo pagamento',
    category: 'Deduplicação entre vias',
  },
  MISSING_CNPJ: {
    label: 'Registros recebidos sem CNPJ informado',
    category: 'Campos ausentes na origem',
  },
  MISSING_CENTRO_CUSTO: {
    label: 'Registros recebidos sem centro de custo informado',
    category: 'Campos ausentes na origem',
  },
  INVALID_CNPJ_LENGTH: {
    label: 'CNPJs com quantidade de dígitos inválida descartados/corrigidos',
    category: 'Inconsistências na origem',
  },
  MISSING_DATE: {
    label: 'Registros sem data de pagamento preenchida',
    category: 'Campos ausentes na origem',
  },
  MISSING_VALOR: {
    label: 'Registros sem valor monetário preenchido',
    category: 'Campos ausentes na origem',
  },
  MISSING_PROTOCOL: {
    label: 'Registros sem número de protocolo (enviados à quarentena)',
    category: 'Descarte seguro',
  },
  NON_POSITIVE_VALOR: {
    label: 'Valores zerados ou negativos higienizados',
    category: 'Inconsistências na origem',
  },
  INVALID_DATE: {
    label: 'Datas inválidas ou inexistentes no calendário',
    category: 'Inconsistências na origem',
  },
  INVALID_DATE_SERIAL: {
    label: 'Números seriais de data fora do intervalo válido',
    category: 'Inconsistências na origem',
  },
  INVALID_FIXED_VALOR: {
    label: 'Valores corrompidos em arquivo de largura fixa',
    category: 'Inconsistências na origem',
  },
  INVALID_VALOR_TYPE: {
    label: 'Valores em formato não numérico',
    category: 'Inconsistências na origem',
  },
  UNPARSEABLE_VALOR: {
    label: 'Valores monetários ilegíveis após limpeza',
    category: 'Inconsistências na origem',
  },
  RECOVERED_DATE_YEAR_FROM_PROTOCOL: {
    label: 'Ano divergente da data corrigido usando o ano do protocolo',
    category: 'Padronização de datas',
  },
  RECOVERED_SWAPPED_MONTH_DAY: {
    label: 'Datas com dia e mês invertidos corrigidas automaticamente',
    category: 'Padronização de datas',
  },
  UNRESOLVED_CENTRO_CUSTO: {
    label: 'Registros mantidos sem centro de custo (bloqueio preventivo ativo)',
    category: 'Segurança e conformidade',
  },
  TXT_QUARANTINED_TRUNCATED_FIXED: {
    label: 'Linhas truncadas em arquivo TXT de largura fixa (quarentena)',
    category: 'Descarte seguro',
  },
  TXT_QUARANTINED_BAD_COLUMNS: {
    label: 'Linhas TXT com quantidade de colunas incompatível (quarentena)',
    category: 'Descarte seguro',
  },
  TXT_RECOVERED_EXTRA_PIPE_DELIMITER: {
    label: 'Delimitador extra ("|") corrigido automaticamente em TXT',
    category: 'Reparo estrutural de arquivos',
  },
  TXT_RECOVERED_MISSING_SEMI_VAL_FAV: {
    label: 'Separador ausente entre valor e favorecido recuperado em TXT',
    category: 'Reparo estrutural de arquivos',
  },
  TXT_RECOVERED_MISSING_SEMI_DATE_VAL: {
    label: 'Separador ausente entre data e valor recuperado em TXT',
    category: 'Reparo estrutural de arquivos',
  },
  TXT_RECOVERED_MISSING_SEMI_FAV_CNPJ: {
    label: 'Separador ausente entre favorecido e CNPJ recuperado em TXT',
    category: 'Reparo estrutural de arquivos',
  },
  TXT_IGNORED_FOOTER_ROW: {
    label: 'Linhas de rodapé/totalizador ignoradas em arquivos TXT',
    category: 'Higienização estrutural',
  },
  TXT_NON_UTF8_ENCODING: {
    label: 'Arquivos TXT com codificação legada convertidos para UTF-8',
    category: 'Higienização estrutural',
  },
  EXCEL_IGNORED_FOOTER_ROW: {
    label: 'Linhas de rodapé/totalizador ignoradas em planilhas Excel',
    category: 'Higienização estrutural',
  },
  EXCEL_SKIPPED_AUX_SHEET: {
    label: 'Abas auxiliares ignoradas em planilhas Excel',
    category: 'Higienização estrutural',
  },
  INVALID_PROTOCOL_FORMAT: {
    label: 'Protocolos fora do padrão esperado (enviados à quarentena)',
    category: 'Descarte seguro',
  },
  XML_RECOVERED_SYNTAX_ERROR: {
    label: 'Arquivos XML recuperados após erro de sintaxe estrutural',
    category: 'Reparo estrutural de arquivos',
  },
  XML_REPAIRED_UNCLOSED_TAG: {
    label: 'Tags XML não fechadas reparadas automaticamente',
    category: 'Reparo estrutural de arquivos',
  },
  XML_REPAIRED_UNESCAPED_AMP: {
    label: 'Caracteres "&" sem escape reparados em arquivos XML',
    category: 'Reparo estrutural de arquivos',
  },
  FROM_RECOVERED_XML_FILE: {
    label: 'Registros extraídos a partir de arquivos XML reparados',
    category: 'Reparo estrutural de arquivos',
  },
  MISSING_FAVORECIDO: {
    label: 'Registros sem nome do favorecido (enviados à quarentena)',
    category: 'Descarte seguro',
  },
};

const QUARANTINE_EXACT_LABELS: Record<string, string> = {
  MISSING_PROTOCOL: 'Protocolo ausente',
  INVALID_PROTOCOL_FORMAT: 'Formato de protocolo inválido',
  INVALID_PROTOCOL: 'Protocolo inválido',
  MISSING_FAVORECIDO: 'Favorecido ausente',
  XML_UNPARSEABLE_ROOT: 'Arquivo XML ilegível na raiz',
};

const FIXED_TRUNCATED_PREFIX = 'FIXED_TRUNCATED_LEN_';
const SEMICOLON_COLS_PREFIX = 'SEMICOLON_COLS_';
const PIPE_COLS_PREFIX = 'PIPE_COLS_';

export function formatRuleLabel(code: string): FriendlyTag {
  if (!code) {
    return { label: 'Regra não informada', tone: 'neutral' };
  }
  const found = RULE_LABELS[code];
  if (found) {
    return found;
  }
  return { label: humanizeFallbackCode(code), tone: 'info' };
}

export function formatQualityLabel(code: string): FriendlyTag {
  const found = QUALITY_LABELS[code];
  if (found) {
    return found;
  }
  return { label: humanizeFallbackCode(code), tone: 'neutral' };
}

export function formatScopeLabel(code: string): FriendlyTag {
  const found = SCOPE_LABELS[code];
  if (found) {
    return found;
  }
  return { label: humanizeFallbackCode(code), tone: 'neutral' };
}

export function formatFieldLabel(code: string): string {
  return FIELD_LABELS[code] ?? humanizeFallbackCode(code);
}

export function formatStageLabel(code: string): string {
  return STAGE_LABELS[code] ?? humanizeFallbackCode(code.replace(/_ms$/, ''));
}

export function formatAnomalyInfo(code: string): { label: string; category: string } {
  const found = ANOMALY_LABELS[code];
  if (found) {
    return found;
  }
  return {
    label: humanizeFallbackCode(code),
    category: 'Outros tratamentos',
  };
}

export function formatQuarantineReason(code: string): string {
  if (!code) return 'Motivo não informado';
  if (QUARANTINE_EXACT_LABELS[code]) {
    return QUARANTINE_EXACT_LABELS[code];
  }
  if (code.startsWith(FIXED_TRUNCATED_PREFIX)) {
    const len = code.slice(FIXED_TRUNCATED_PREFIX.length);
    return `Linha truncada em arquivo fixo (${len} caracteres)`;
  }
  if (code.startsWith(SEMICOLON_COLS_PREFIX)) {
    const cols = code.slice(SEMICOLON_COLS_PREFIX.length);
    return `Quantidade inválida de colunas com ";" (${cols} colunas)`;
  }
  if (code.startsWith(PIPE_COLS_PREFIX)) {
    const cols = code.slice(PIPE_COLS_PREFIX.length);
    return `Quantidade inválida de colunas com "|" (${cols} colunas)`;
  }
  return humanizeFallbackCode(code);
}

export interface GroupedQuarantineBar {
  key: string;
  label: string;
  rawCodeHint: string;
  value: number;
}

export function groupQuarantineReasonsForChart(
  counts: Record<string, number>,
): GroupedQuarantineBar[] {
  const grouped = new Map<string, GroupedQuarantineBar>();

  for (const [code, value] of Object.entries(counts)) {
    if (code.startsWith(FIXED_TRUNCATED_PREFIX)) {
      const groupKey = 'GROUP_FIXED_TRUNCATED';
      const current = grouped.get(groupKey);
      if (current) {
        current.value += value;
      } else {
        grouped.set(groupKey, {
          key: groupKey,
          label: 'Linhas truncadas em arquivos de largura fixa',
          rawCodeHint: 'FIXED_TRUNCATED_LEN_* (vários comprimentos)',
          value,
        });
      }
      continue;
    }

    if (code.startsWith(SEMICOLON_COLS_PREFIX) || code.startsWith(PIPE_COLS_PREFIX)) {
      const groupKey = 'GROUP_BAD_COLUMNS';
      const current = grouped.get(groupKey);
      if (current) {
        current.value += value;
      } else {
        grouped.set(groupKey, {
          key: groupKey,
          label: 'Linhas com quantidade incorreta de colunas',
          rawCodeHint: 'SEMICOLON_COLS_* / PIPE_COLS_*',
          value,
        });
      }
      continue;
    }

    grouped.set(code, {
      key: code,
      label: formatQuarantineReason(code),
      rawCodeHint: code,
      value,
    });
  }

  return Array.from(grouped.values()).sort((a, b) => b.value - a.value);
}

function humanizeFallbackCode(raw: string): string {
  const cleaned = raw.replace(/[_-]+/g, ' ').trim().toLowerCase();
  if (!cleaned) return '—';
  return cleaned.charAt(0).toUpperCase() + cleaned.slice(1);
}
