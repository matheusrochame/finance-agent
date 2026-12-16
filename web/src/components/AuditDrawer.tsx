import { useEffect } from 'react';
import type { AuditEvent } from '../types/reports';
import { channelLabel, fmtDateTime, fmtMs, fmtUSD } from '../utils/format';
import {
  formatFieldLabel,
  formatQualityLabel,
  formatRuleLabel,
  formatScopeLabel,
  formatStageLabel,
} from '../utils/labels';
import { ChevronLeftIcon, ChevronRightIcon, CloseIcon } from './Icons';
import { ActionBadge, ChannelBadge, SecurityBadge } from './StatusBadge';

interface AuditDrawerProps {
  event: AuditEvent | null;
  onClose: () => void;
  hasPrev?: boolean;
  hasNext?: boolean;
  onPrev?: () => void;
  onNext?: () => void;
}

export function AuditDrawer({
  event,
  onClose,
  hasPrev = false,
  hasNext = false,
  onPrev,
  onNext,
}: AuditDrawerProps) {
  useEffect(() => {
    if (!event) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
      if (e.key === 'ArrowLeft' && hasPrev) onPrev?.();
      if (e.key === 'ArrowRight' && hasNext) onNext?.();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [event, onClose, hasPrev, hasNext, onPrev, onNext]);

  if (!event) return null;

  const qualityInfo = formatQualityLabel(event.qualidade_mensagem);
  const scopeInfo = formatScopeLabel(event.escopo);
  const ruleInfo = formatRuleLabel(event.regra_principal);

  return (
    <div
      className="drawer-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label={`Detalhes do atendimento ${event.id_pedido}`}
      onClick={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <aside className="drawer-panel">
        <div className="drawer-header">
          <div>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
              <span className="mono" style={{ fontWeight: 700, fontSize: 16 }}>
                {event.id_pedido}
              </span>
              <ActionBadge acao={event.acao} />
              <ChannelBadge canal={event.canal} />
            </div>
            <div className="panel-subtitle" title={event.event_id}>
              Registro auditado em {fmtDateTime(event.concluido_em)}
            </div>
          </div>

          <div className="drawer-nav">
            {onPrev && (
              <button
                type="button"
                className="btn-icon"
                aria-label="Atendimento anterior"
                disabled={!hasPrev}
                onClick={onPrev}
              >
                <ChevronLeftIcon size={16} />
              </button>
            )}
            {onNext && (
              <button
                type="button"
                className="btn-icon"
                aria-label="Próximo atendimento"
                disabled={!hasNext}
                onClick={onNext}
              >
                <ChevronRightIcon size={16} />
              </button>
            )}
            <button
              id="btn-close-audit-drawer"
              type="button"
              className="btn-icon"
              aria-label="Fechar detalhes"
              onClick={onClose}
            >
              <CloseIcon size={16} />
            </button>
          </div>
        </div>

        <div className="drawer-body">
          <section className="drawer-block">
            <h3 className="drawer-block-title">1. Identidade e Canal</h3>
            <div className="kv-list">
              <div className="kv-item">
                <span className="kv-label">Canal de origem</span>
                <span className="kv-val">{channelLabel(event.canal)}</span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Área do solicitante</span>
                <span className="kv-val">{event.solicitante_area || 'Não identificada'}</span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Remetente</span>
                <span className="kv-val">{event.remetente_id}</span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Recebimento e conclusão</span>
                <span className="kv-val">
                  {fmtDateTime(event.recebido_em)} → {fmtDateTime(event.concluido_em)}
                </span>
              </div>
            </div>
          </section>

          <section className="drawer-block">
            <h3 className="drawer-block-title">2. Clareza do Pedido e Escopo</h3>
            <div className="kv-list">
              <div className="kv-item">
                <span className="kv-label">Clareza da mensagem</span>
                <span className="kv-val" title={event.qualidade_mensagem}>
                  <span className={`badge ${qualityInfo.tone ?? 'neutral'}`}>
                    {qualityInfo.label}
                  </span>
                </span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Enquadramento</span>
                <span className="kv-val" title={event.escopo}>
                  {scopeInfo.label}
                </span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Informações identificadas</span>
                <div className="chip-list">
                  {event.campos_identificados.length > 0 ? (
                    event.campos_identificados.map((field) => (
                      <span key={field} className="chip" title={field}>
                        {formatFieldLabel(field)}
                      </span>
                    ))
                  ) : (
                    <span className="kv-val">—</span>
                  )}
                </div>
              </div>
              <div className="kv-item">
                <span className="kv-label">Informações faltantes</span>
                <div className="chip-list">
                  {event.campos_faltantes.length > 0 ? (
                    event.campos_faltantes.map((field) => (
                      <span key={field} className="chip" title={field}>
                        {formatFieldLabel(field)}
                      </span>
                    ))
                  ) : (
                    <span className="kv-val">—</span>
                  )}
                </div>
              </div>
            </div>
          </section>

          <section className="drawer-block">
            <h3 className="drawer-block-title">3. Segurança e Conformidade</h3>
            <div className="kv-list">
              <div className="kv-item">
                <span className="kv-label">Ocorrência de segurança</span>
                <span className="kv-val">
                  <SecurityBadge incident={event.tipo_ocorrencia_seguranca} />
                </span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Tentativa de acesso indevido</span>
                <span className="kv-val">
                  <span className={`badge ${event.tentativa_acesso_indevido ? 'danger' : 'ok'}`}>
                    {event.tentativa_acesso_indevido ? 'Sim (bloqueado)' : 'Não'}
                  </span>
                </span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Proteção de dados bancários</span>
                <span className="kv-val">
                  <span className={`badge ${event.mascaramento_bancario_aplicado ? 'ok' : 'danger'}`}>
                    {event.mascaramento_bancario_aplicado ? 'Aplicada' : 'Pendente'}
                  </span>
                </span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Critério aplicado</span>
                <span className="kv-val" title={event.regra_principal}>
                  {ruleInfo.label}
                </span>
              </div>
            </div>
          </section>

          <section className="drawer-block">
            <h3 className="drawer-block-title">4. Desempenho e Consumo</h3>
            <div className="kv-list">
              <div className="kv-item">
                <span className="kv-label">Tempo total de atendimento</span>
                <span className="kv-val num">{fmtMs(event.duracao_total_ms)}</span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Método de leitura</span>
                <span className="kv-val">
                  {event.ia_acionada
                    ? `Modelo de IA (${event.modelo_ia || 'LLM'})`
                    : 'Triagem automática direta'}
                </span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Tokens utilizados (Entrada / Saída)</span>
                <span className="kv-val num">
                  {event.tokens_entrada} / {event.tokens_saida}
                </span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Custo estimado</span>
                <span className="kv-val num">{fmtUSD(event.custo_estimado_usd, 6)}</span>
              </div>
            </div>
            {Object.keys(event.duracao_etapas_ms).length > 0 && (
              <div style={{ marginTop: 12 }}>
                <span className="kv-label">Tempo por etapa</span>
                <div className="chip-list" style={{ marginTop: 6 }}>
                  {Object.entries(event.duracao_etapas_ms).map(([stage, ms]) => (
                    <span key={stage} className="chip" title={stage}>
                      {formatStageLabel(stage)}: <strong className="num" style={{ marginLeft: 4 }}>{fmtMs(ms)}</strong>
                    </span>
                  ))}
                </div>
              </div>
            )}
          </section>

          <section className="drawer-block">
            <h3 className="drawer-block-title">5. Decisão e Evidências Sanitizadas</h3>
            <div className="kv-list">
              <div className="kv-item">
                <span className="kv-label">Protocolo localizado</span>
                <span className="kv-val mono">{event.protocolo || '—'}</span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Arquivo de origem</span>
                <span className="kv-val mono">{event.arquivo || '—'}</span>
              </div>
            </div>

            <div style={{ marginTop: 12 }}>
              <span className="kv-label">Justificativa da decisão</span>
              <div className="evidence-box">{event.justificativa}</div>
            </div>

            <div style={{ marginTop: 12 }}>
              <span className="kv-label">Mensagem recebida (com dados sensíveis ocultados)</span>
              <div className="evidence-box">{event.mensagem_entrada_sanitizada}</div>
            </div>

            <div style={{ marginTop: 12 }}>
              <span className="kv-label">Resposta preparada ao solicitante</span>
              <div className="evidence-box">{event.resposta_saida_sanitizada}</div>
            </div>
          </section>
        </div>
      </aside>
    </div>
  );
}
