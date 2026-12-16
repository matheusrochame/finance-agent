import { useEffect, useState } from 'react';
import {
  fetchConversation,
  fetchRequesters,
  sendSimulatedTurn,
} from '../api/client';
import { ActionBadge, ChannelBadge } from '../components/StatusBadge';
import type {
  ConversationSession,
  DecisionOutput,
  Requester,
} from '../types/reports';
import { fmtDateTime } from '../utils/format';

interface SimulatorViewProps {
  onInspectThreadAudit: (threadId: string) => void;
  onSessionActivity?: () => void;
}

interface ChatTurn {
  id_pedido: string;
  turn_number: number;
  canal: 'slack' | 'csv' | 'email';
  sender_label: string;
  user_message: string;
  decision: DecisionOutput;
  session_status: string;
  sent_at: string;
}

function makeThreadId(): string {
  const rand = Math.random().toString(36).slice(2, 7);
  return `sim-${Date.now().toString(36)}-${rand}`;
}

function fmtCentavos(cents: number | null | undefined): string {
  if (cents == null) return '—';
  return (cents / 100).toLocaleString('pt-BR', { style: 'currency', currency: 'BRL' });
}

function sessionStatusClass(status: string): string {
  if (status === 'RESOLVED') return 'ok';
  if (status === 'AWAITING_INFO') return 'warn';
  if (status === 'ESCALATED' || status === 'EXPIRED') return 'danger';
  return 'neutral';
}

export function SimulatorView({ onInspectThreadAudit, onSessionActivity }: SimulatorViewProps) {
  const [requesters, setRequesters] = useState<Requester[]>([]);
  const [selectedIdx, setSelectedIdx] = useState<string>('0');
  const [canal, setCanal] = useState<'slack' | 'csv' | 'email'>('slack');
  const [threadId, setThreadId] = useState<string>(() => makeThreadId());
  const [message, setMessage] = useState('');
  const [turns, setTurns] = useState<ChatTurn[]>([]);
  const [session, setSession] = useState<ConversationSession | null>(null);
  const [sending, setSending] = useState(false);
  const [loadingReq, setLoadingReq] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const ctrl = new AbortController();
    setLoadingReq(true);
    fetchRequesters(ctrl.signal)
      .then((list) => {
        setRequesters(list);
        setSelectedIdx(list.length > 0 ? '0' : 'unknown');
      })
      .catch((err: unknown) => {
        if (err instanceof Error && err.name !== 'AbortError') setError(err.message);
      })
      .finally(() => setLoadingReq(false));
    return () => ctrl.abort();
  }, []);

  const currentRequester =
    selectedIdx === 'unknown'
      ? {
          nome: 'Visitante Externo',
          area: '',
          email: 'externo@nao-cadastrado.local',
          id_slack: 'U_UNREGISTERED',
        }
      : requesters[Number(selectedIdx)] ?? {
          nome: 'Solicitante',
          area: '',
          email: 'desconhecido@local',
          id_slack: 'U_UNKNOWN',
        };

  const handleNewThread = () => {
    setThreadId(makeThreadId());
    setTurns([]);
    setSession(null);
    setError(null);
  };

  const handleSend = async (e: React.FormEvent) => {
    e.preventDefault();
    const trimmed = message.trim();
    if (!trimmed || sending) return;

    setSending(true);
    setError(null);
    const idPedido = `SIM-${String(turns.length + 1).padStart(3, '0')}-${Date.now().toString().slice(-4)}`;
    try {
      const result = await sendSimulatedTurn({
        canal,
        id_pedido: idPedido,
        thread_id: threadId,
        requester: currentRequester,
        message: trimmed,
      });

      const nextTurn: ChatTurn = {
        id_pedido: result.decision.id_pedido || idPedido,
        turn_number: result.turn_number,
        canal,
        sender_label: currentRequester.area
          ? `${currentRequester.nome} (${currentRequester.area})`
          : `${currentRequester.nome} (Sem cadastro)`,
        user_message: trimmed,
        decision: result.decision,
        session_status: result.session_status,
        sent_at: new Date().toISOString(),
      };
      setTurns((prev) => [...prev, nextTurn]);
      setMessage('');

      // Load live persisted state from PostgreSQL (conversas.sessions)
      const persisted = await fetchConversation(result.thread_id).catch(() => null);
      setSession(persisted);
      onSessionActivity?.();
    } catch (err: unknown) {
      if (err instanceof Error) setError(err.message);
    } finally {
      setSending(false);
    }
  };

  return (
    <div className="section-stack">
      {/* Control Bar */}
      <section className="panel">
        <div className="panel-header">
          <div>
            <h2 className="panel-title">Simulador Multi-Turno em Tempo Real</h2>
            <span className="panel-subtitle">
              Teste o ciclo completo <span className="mono">pedir_informacao → follow-up → enviar/escalar</span> com
              estado persistido em <span className="mono">conversas.sessions</span> (TTL 24h · máx. 3 turnos ·
              anti-thread-hijacking)
            </span>
          </div>
          <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
            <button id="btn-new-thread" type="button" className="btn" onClick={handleNewThread}>
              Nova Thread
            </button>
            {turns.length > 0 && (
              <button
                id="btn-view-thread-audit"
                type="button"
                className="btn btn-primary"
                onClick={() => onInspectThreadAudit(threadId)}
              >
                Ver thread na Auditoria
              </button>
            )}
          </div>
        </div>

        <div className="sim-controls">
          <label className="sim-field">
            <span className="kv-label">Solicitante (Cadastro Mestre)</span>
            <select
              id="sim-requester"
              className="select"
              disabled={loadingReq}
              value={selectedIdx}
              onChange={(e) => setSelectedIdx(e.target.value)}
            >
              {requesters.map((r, idx) => (
                <option key={`${r.email}-${idx}`} value={String(idx)}>
                  {r.nome} — {r.area} ({r.id_slack || r.email})
                </option>
              ))}
              <option value="unknown">Remetente não cadastrado (teste Gate de Identidade)</option>
            </select>
          </label>

          <label className="sim-field" style={{ maxWidth: 180 }}>
            <span className="kv-label">Canal de Entrada</span>
            <select
              id="sim-channel"
              className="select"
              value={canal}
              onChange={(e) => setCanal(e.target.value as 'slack' | 'csv' | 'email')}
            >
              <option value="slack">Slack (JSON)</option>
              <option value="csv">Formulário (CSV)</option>
              <option value="email">E-mail (EML)</option>
            </select>
          </label>

          <label className="sim-field" style={{ maxWidth: 260 }}>
            <span className="kv-label">Thread ID (Correlação)</span>
            <input
              id="sim-thread-id"
              className="input mono"
              value={threadId}
              onChange={(e) => setThreadId(e.target.value)}
            />
          </label>
        </div>

        {error && (
          <div className="alert-error" style={{ marginTop: 12 }}>
            {error}
          </div>
        )}
      </section>

      {/* Main Split: Live Chat + Persisted Session State */}
      <div className="simulator-grid">
        {/* Conversation Feed & Composer */}
        <section className="panel sim-chat-panel">
          <div className="panel-header">
            <div>
              <h3 className="panel-title">Conversa na Thread</h3>
              <span className="panel-subtitle mono">{threadId}</span>
            </div>
            <span className="badge info mono">{turns.length} turno(s)</span>
          </div>

          <div className="chat-feed" id="sim-chat-feed">
            {turns.length === 0 ? (
              <div className="chat-empty">
                <p style={{ margin: '0 0 8px', fontWeight: 600, color: 'var(--ink-primary)' }}>
                  Envie o Turno 1 para iniciar a thread
                </p>
                <p style={{ margin: 0, fontSize: 13 }}>
                  Ex.: envie um pedido apenas com o fornecedor (Regra 6) ou fornecedor + mês com múltiplos pagamentos
                  (Regra 3). Quando o agente responder <span className="mono">pedir_informacao</span>, responda na mesma
                  thread apenas com a data ou valor para desempatar e concluir.
                </p>
              </div>
            ) : (
              turns.map((t) => (
                <div key={t.id_pedido} className="chat-turn-group">
                  {/* User Bubble */}
                  <div className="chat-bubble user">
                    <div className="chat-meta">
                      <span>{t.sender_label}</span>
                      <span className="mono">
                        {t.id_pedido} · Turno {t.turn_number}
                      </span>
                    </div>
                    <div className="chat-text">{t.user_message}</div>
                  </div>

                  {/* Agent Decision Bubble */}
                  <div className="chat-bubble agent">
                    <div className="chat-meta">
                      <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
                        <ActionBadge acao={t.decision.acao} />
                        <ChannelBadge canal={t.canal} />
                        {t.session_status && (
                          <span className={`badge ${sessionStatusClass(t.session_status)} mono`}>
                            {t.session_status}
                          </span>
                        )}
                      </div>
                      <span className="mono">Turno {t.turn_number}</span>
                    </div>

                    <div className="chat-text">{t.decision.resposta_rascunho}</div>

                    {(t.decision.protocolo || t.decision.arquivo) && (
                      <div className="sim-receipt-chip mono">
                        {t.decision.protocolo && (
                          <span>
                            <strong>Protocolo:</strong> {t.decision.protocolo}
                          </span>
                        )}
                        {t.decision.arquivo && (
                          <span>
                            <strong>Arquivo:</strong> {t.decision.arquivo}
                          </span>
                        )}
                      </div>
                    )}

                    <div className="chat-justificativa">
                      <strong>Justificativa (Auditoria):</strong> {t.decision.justificativa}
                    </div>
                  </div>
                </div>
              ))
            )}
          </div>

          <form className="sim-composer" onSubmit={handleSend}>
            <input
              id="sim-message-input"
              className="input"
              style={{ flex: 1 }}
              type="text"
              placeholder={
                session?.status === 'AWAITING_INFO'
                  ? 'Responda com o dado complementar (ex.: 14/05 ou R$ 1.500,00 ou protocolo)...'
                  : 'Digite a solicitação de comprovante do usuário...'
              }
              value={message}
              disabled={sending}
              onChange={(e) => setMessage(e.target.value)}
            />
            <button
              id="sim-send-btn"
              type="submit"
              className="btn btn-primary"
              disabled={sending || !message.trim()}
            >
              {sending ? 'Enviando...' : 'Enviar Turno'}
            </button>
          </form>
        </section>

        {/* Live Session Inspector */}
        <section className="panel">
          <div className="panel-header">
            <div>
              <h3 className="panel-title">Estado Persistido da Sessão</h3>
              <span className="panel-subtitle mono">GET /v1/conversations/{threadId}</span>
            </div>
            {session && (
              <span className={`badge ${sessionStatusClass(session.status)} mono`} id="sim-session-status">
                {session.status}
              </span>
            )}
          </div>

          {!session ? (
            <div className="chat-empty" style={{ minHeight: 220 }}>
              <p style={{ margin: 0, fontSize: 13 }}>
                Nenhuma sessão persistida para esta thread ainda. Assim que o primeiro turno for processado por um
                solicitante autenticado, o estado salvo em <span className="mono">conversas.sessions</span> aparecerá
                aqui em tempo real.
              </p>
            </div>
          ) : (
            <div className="section-stack" style={{ gap: 14 }}>
              <div className="kv-list">
                <div className="kv-item">
                  <span className="kv-label">Status</span>
                  <span className="kv-val mono">{session.status}</span>
                </div>
                <div className="kv-item">
                  <span className="kv-label">Turnos</span>
                  <span className="kv-val mono">{session.turn_count} / 3</span>
                </div>
                <div className="kv-item">
                  <span className="kv-label">Remetente Vinculado</span>
                  <span className="kv-val mono">{session.remetente_id}</span>
                </div>
                <div className="kv-item">
                  <span className="kv-label">Área Autorizada</span>
                  <span className="kv-val">{session.solicitante_area}</span>
                </div>
                <div className="kv-item">
                  <span className="kv-label">Último Pedido</span>
                  <span className="kv-val mono">{session.last_id_pedido}</span>
                </div>
                <div className="kv-item">
                  <span className="kv-label">Expira em (TTL)</span>
                  <span className="kv-val mono">{fmtDateTime(session.expires_at)}</span>
                </div>
              </div>

              <div>
                <h4 className="drawer-block-title" style={{ marginBottom: 8 }}>
                  Intenção Acumulada (Merge Determinístico)
                </h4>
                <div className="kv-list">
                  <div className="kv-item">
                    <span className="kv-label">Fornecedor</span>
                    <span className="kv-val">{session.accumulated_intent.fornecedor || '—'}</span>
                  </div>
                  <div className="kv-item">
                    <span className="kv-label">Protocolo</span>
                    <span className="kv-val mono">{session.accumulated_intent.protocolo || '—'}</span>
                  </div>
                  <div className="kv-item">
                    <span className="kv-label">Valor</span>
                    <span className="kv-val mono">
                      {fmtCentavos(session.accumulated_intent.valor_centavos)}
                    </span>
                  </div>
                  <div className="kv-item">
                    <span className="kv-label">Data / Período</span>
                    <span className="kv-val mono">
                      {session.accumulated_intent.data_exata
                        ? session.accumulated_intent.data_exata.slice(0, 10)
                        : session.accumulated_intent.data_inicio && session.accumulated_intent.data_fim
                          ? `${session.accumulated_intent.data_inicio.slice(0, 10)} .. ${session.accumulated_intent.data_fim.slice(0, 10)}`
                          : '—'}
                    </span>
                  </div>
                  <div className="kv-item" style={{ gridColumn: '1 / -1' }}>
                    <span className="kv-label">Campos Acumulados</span>
                    <span className="kv-val mono">
                      {session.accumulated_intent.campos_identificados?.length
                        ? session.accumulated_intent.campos_identificados.join(', ')
                        : '—'}
                    </span>
                  </div>
                </div>
              </div>

              {session.candidate_protocols && session.candidate_protocols.length > 0 && (
                <div>
                  <h4 className="drawer-block-title" style={{ marginBottom: 6 }}>
                    Protocolos Candidatos Autorizados
                  </h4>
                  <div className="evidence-box mono">{session.candidate_protocols.join(' · ')}</div>
                </div>
              )}
            </div>
          )}
        </section>
      </div>
    </div>
  );
}
