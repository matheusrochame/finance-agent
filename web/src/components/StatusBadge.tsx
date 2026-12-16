import { actionShortLabel, channelLabel, securityLabel } from '../utils/format';

export function ActionBadge({ acao }: { acao: string }) {
  const tone = acao === 'enviar' ? 'ok' : acao === 'pedir_informacao' ? 'warn' : 'danger';
  return (
    <span className={`badge ${tone}`} title={acao}>
      {actionShortLabel(acao)}
    </span>
  );
}

export function SecurityBadge({ incident }: { incident: string }) {
  const tone =
    incident === 'NENHUMA'
      ? 'neutral'
      : incident === 'FORA_DE_ESCOPO'
        ? 'warn'
        : 'danger';
  return (
    <span className={`badge ${tone}`} title={incident}>
      {securityLabel(incident)}
    </span>
  );
}

export function ChannelBadge({ canal }: { canal: string }) {
  return (
    <span className="badge info" title={canal}>
      {channelLabel(canal)}
    </span>
  );
}
