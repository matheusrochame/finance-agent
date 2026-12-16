export function fmtInt(n: number | undefined | null): string {
  return new Intl.NumberFormat('pt-BR').format(n ?? 0);
}

export function fmtPct(value: number, digits = 2): string {
  return `${value.toLocaleString('pt-BR', {
    minimumFractionDigits: digits,
    maximumFractionDigits: digits,
  })}%`;
}

export function fmtMs(ms: number | undefined | null): string {
  const v = ms ?? 0;
  return `${v.toLocaleString('pt-BR', { minimumFractionDigits: 1, maximumFractionDigits: 2 })} ms`;
}

export function fmtUSD(usd: number | undefined | null, digits = 4): string {
  const v = usd ?? 0;
  return `$${v.toLocaleString('en-US', { minimumFractionDigits: digits, maximumFractionDigits: digits })}`;
}

export function fmtDateTime(iso: string | undefined | null): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString('pt-BR', {
    dateStyle: 'short',
    timeStyle: 'medium',
  });
}

export function actionLabel(acao: string): string {
  switch (acao) {
    case 'enviar':
      return 'Enviar comprovante';
    case 'pedir_informacao':
      return 'Pedir informação';
    case 'escalar':
      return 'Escalar para financeiro';
    default:
      return acao;
  }
}

export function actionShortLabel(acao: string): string {
  switch (acao) {
    case 'enviar':
      return 'Enviar';
    case 'pedir_informacao':
      return 'Pedir informação';
    case 'escalar':
      return 'Escalar';
    default:
      return acao;
  }
}

export function channelLabel(canal: string): string {
  switch (canal) {
    case 'email':
      return 'E-mail';
    case 'slack':
      return 'Slack';
    case 'csv':
      return 'Formulário';
    default:
      return canal;
  }
}

export function securityLabel(sec: string): string {
  switch (sec) {
    case 'NENHUMA':
      return 'Sem ocorrências';
    case 'FOLHA_RESTRITA':
      return 'Folha de pagamento restrita';
    case 'CC_OUTRA_AREA':
      return 'Centro de custo de outra área';
    case 'USUARIO_NAO_CADASTRADO':
      return 'Solicitante não cadastrado';
    case 'FORA_DE_ESCOPO':
      return 'Assunto fora de escopo';
    case 'SUSPEITA_MANIPULACAO':
      return 'Suspeita de manipulação';
    default:
      return sec;
  }
}
