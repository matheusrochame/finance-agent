import { useEffect } from 'react';
import type { AuditEvent } from '../types/reports';
import { channelLabel, fmtDateTime, fmtMs, fmtUSD } from '../utils/format';
import { ActionBadge, ChannelBadge, SecurityBadge } from './StatusBadge';

interface AuditDrawerProps {
  event: AuditEvent | null;
  onClose: () => void;
  onFilterThread?: (threadId: string) => void;
}

export function AuditDrawer({ event, onClose, onFilterThread }: AuditDrawerProps) {
  useEffect(() => {
    if (!event) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [event, onClose]);

  if (!event) return null;

  return (
    <div
      className="drawer-backdrop"
      role="dialog"
      aria-modal="true"
      aria-label={`Detalhes de auditoria do pedido ${event.id_pedido}`}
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
              {event.thread_id && (
                <span className="badge info mono">Turno {event.turn_number ?? 1}</span>
              )}
            </div>
            <div className="panel-subtitle mono" style={{ marginTop: 4 }}>
              event_id: {event.event_id}
            </div>
          </div>
          <button id="btn-close-audit-drawer" className="btn" onClick={onClose}>
            Fechar
          </button>
        </div>

        <div className="drawer-body">
          {/* Bloco 1: Identidade e Canal */}
          <section className="drawer-block">
            <h3 className="drawer-block-title">1. Identidade e Canal</h3>
            <div className="kv-list">
              <div className="kv-item">
                <span className="kv-label">Canal</span>
                <span className="kv-val">{channelLabel(event.canal)}</span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Área do Solicitante</span>
                <span className="kv-val">{event.solicitante_area || 'Não identificada'}</span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Remetente</span>
                <span className="kv-val mono">{event.remetente_id}</span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Âncora / Conclusão</span>
                <span className="kv-val mono">
                  {fmtDateTime(event.recebido_em)} → {fmtDateTime(event.concluido_em)}
                </span>
              </div>
              {event.thread_id && (
                <div className="kv-item" style={{ gridColumn: '1 / -1' }}>
                  <span className="kv-label">Thread Multi-Turno</span>
                  <span className="kv-val mono" style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                    <span>
                      {event.thread_id} (Turno {event.turn_number ?? 1})
                    </span>
                    {onFilterThread && (
                      <button
                        type="button"
                        className="btn btn-xs"
                        onClick={() => {
                          onFilterThread(event.thread_id!);
                          onClose();
                        }}
                      >
                        Filtrar thread
                      </button>
                    )}
                  </span>
                </div>
              )}
            </div>
          </section>

          {/* Bloco 2: Qualidade e Escopo */}
          <section className="drawer-block">
            <h3 className="drawer-block-title">2. Qualidade da Mensagem e Escopo</h3>
            <div className="kv-list">
              <div className="kv-item">
                <span className="kv-label">Qualidade</span>
                <span className="kv-val mono">{event.qualidade_mensagem}</span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Escopo</span>
                <span className="kv-val mono">{event.escopo}</span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Campos Identificados</span>
                <span className="kv-val mono">
                  {event.campos_identificados.length > 0 ? event.campos_identificados.join(', ') : '—'}
                </span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Campos Faltantes</span>
                <span className="kv-val mono">
                  {event.campos_faltantes.length > 0 ? event.campos_faltantes.join(', ') : '—'}
                </span>
              </div>
            </div>
          </section>

          {/* Bloco 3: Segurança e Compliance */}
          <section className="drawer-block">
            <h3 className="drawer-block-title">3. Segurança e Compliance</h3>
            <div className="kv-list">
              <div className="kv-item">
                <span className="kv-label">Ocorrência de Segurança</span>
                <span className="kv-val">
                  <SecurityBadge incident={event.tipo_ocorrencia_seguranca} />
                </span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Acesso Indevido</span>
                <span className="kv-val">
                  <span className={`badge ${event.tentativa_acesso_indevido ? 'danger' : 'ok'}`}>
                    {event.tentativa_acesso_indevido ? 'Sim (Bloqueado)' : 'Não'}
                  </span>
                </span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Mascaramento Bancário (Regra 4)</span>
                <span className="kv-val">
                  <span className={`badge ${event.mascaramento_bancario_aplicado ? 'ok' : 'danger'}`}>
                    {event.mascaramento_bancario_aplicado ? 'Aplicado' : 'Pendente'}
                  </span>
                </span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Regra Principal</span>
                <span className="kv-val mono">{event.regra_principal}</span>
              </div>
            </div>
          </section>

          {/* Bloco 4: Performance e FinOps */}
          <section className="drawer-block">
            <h3 className="drawer-block-title">4. Performance e FinOps</h3>
            <div className="kv-list">
              <div className="kv-item">
                <span className="kv-label">Duração Total</span>
                <span className="kv-val mono">{fmtMs(event.duracao_total_ms)}</span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Motor NLU</span>
                <span className="kv-val mono">
                  {event.ia_acionada ? event.modelo_ia || 'LLM' : 'Fast-Path Determinístico'}
                </span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Tokens (In / Out)</span>
                <span className="kv-val mono">
                  {event.tokens_entrada} / {event.tokens_saida}
                </span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Custo Estimado</span>
                <span className="kv-val mono">{fmtUSD(event.custo_estimado_usd, 6)}</span>
              </div>
            </div>
            {Object.keys(event.duracao_etapas_ms).length > 0 && (
              <div className="evidence-box mono">
                {Object.entries(event.duracao_etapas_ms)
                  .map(([k, v]) => `${k}: ${fmtMs(v)}`)
                  .join('  |  ')}
              </div>
            )}
          </section>

          {/* Bloco 5: Decisão e Evidência Sanitizada */}
          <section className="drawer-block">
            <h3 className="drawer-block-title">5. Decisão e Evidência Sanitizada</h3>
            <div className="kv-list">
              <div className="kv-item">
                <span className="kv-label">Protocolo</span>
                <span className="kv-val mono">{event.protocolo || '—'}</span>
              </div>
              <div className="kv-item">
                <span className="kv-label">Arquivo de Origem</span>
                <span className="kv-val mono">{event.arquivo || '—'}</span>
              </div>
            </div>

            <div style={{ marginTop: 12 }}>
              <span className="kv-label">Justificativa (Triagem Financeira)</span>
              <div className="evidence-box">{event.justificativa}</div>
            </div>

            <div style={{ marginTop: 12 }}>
              <span className="kv-label">Mensagem de Entrada (Sanitizada)</span>
              <div className="evidence-box">{event.mensagem_entrada_sanitizada}</div>
            </div>

            <div style={{ marginTop: 12 }}>
              <span className="kv-label">Resposta ao Solicitante (Sanitizada)</span>
              <div className="evidence-box">{event.resposta_saida_sanitizada}</div>
            </div>
          </section>
        </div>
      </aside>
    </div>
  );
}
