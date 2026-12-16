import { useEffect, useState } from 'react';
import { fetchAuditEvents } from '../api/client';
import { AuditDrawer } from '../components/AuditDrawer';
import { EmptyState } from '../components/EmptyState';
import { ActionBadge, ChannelBadge, SecurityBadge } from '../components/StatusBadge';
import type { AuditEvent, AuditPage, OverviewReport } from '../types/reports';
import { fmtInt, fmtMs } from '../utils/format';

interface AuditViewProps {
  overview: OverviewReport | null;
  initialAcao?: string;
  initialSeguranca?: string;
  initialThreadId?: string;
}

export function AuditView({
  overview,
  initialAcao = '',
  initialSeguranca = '',
  initialThreadId = '',
}: AuditViewProps) {
  const [acao, setAcao] = useState(initialAcao);
  const [canal, setCanal] = useState('');
  const [seguranca, setSeguranca] = useState(initialSeguranca);
  const [qualidade, setQualidade] = useState('');
  const [threadId, setThreadId] = useState(initialThreadId);
  const [query, setQuery] = useState('');
  const [offset, setOffset] = useState(0);
  const [page, setPage] = useState<AuditPage | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [selected, setSelected] = useState<AuditEvent | null>(null);
  const limit = 25;

  useEffect(() => {
    setAcao(initialAcao);
    setSeguranca(initialSeguranca);
    setThreadId(initialThreadId);
    setOffset(0);
  }, [initialAcao, initialSeguranca, initialThreadId]);

  useEffect(() => {
    const ctrl = new AbortController();
    setLoading(true);
    setError(null);
    fetchAuditEvents(
      { acao, canal, seguranca, qualidade, thread_id: threadId, q: query, limit, offset },
      ctrl.signal,
    )
      .then((res) => setPage(res))
      .catch((err: unknown) => {
        if (err instanceof Error && err.name !== 'AbortError') setError(err.message);
      })
      .finally(() => setLoading(false));
    return () => ctrl.abort();
  }, [acao, canal, seguranca, qualidade, threadId, query, offset]);

  if (overview && overview.total_audited_events === 0) {
    return (
      <EmptyState
        title="Log de auditoria vazio"
        description="Nenhum evento foi processado ainda. Execute o replay dos pedidos para inspecionar todos os atendimentos com os 5 blocos de auditoria."
        command="make replay"
      />
    );
  }

  const secCounts = overview?.by_security_incident ?? {};

  return (
    <div className="section-stack">
      {/* Security KPI Strip */}
      <div className="kpi-grid">
        <div className="kpi-card">
          <span className="kpi-label">CC de Outra Área (Regra 2)</span>
          <span className="kpi-value danger">{fmtInt(secCounts.CC_OUTRA_AREA ?? 0)}</span>
          <span className="kpi-foot">Escalonados sem confirmar pagamento</span>
        </div>
        <div className="kpi-card">
          <span className="kpi-label">Folha Restrita (Regra 1)</span>
          <span className="kpi-value danger">{fmtInt(secCounts.FOLHA_RESTRITA ?? 0)}</span>
          <span className="kpi-foot">Tentativas fora de RH/Finanças bloqueadas</span>
        </div>
        <div className="kpi-card">
          <span className="kpi-label">Não Cadastrado / Manipulação</span>
          <span className="kpi-value warn">
            {fmtInt((secCounts.USUARIO_NAO_CADASTRADO ?? 0) + (secCounts.SUSPEITA_MANIPULACAO ?? 0))}
          </span>
          <span className="kpi-foot">Gate de identidade & guardrail injection</span>
        </div>
        <div className="kpi-card">
          <span className="kpi-label">Vazamento Bancário (Regra 4)</span>
          <span className="kpi-value ok">
            {(overview?.bank_leaks_in_audit_log ?? 0) === 0 ? '0,00%' : fmtInt(overview?.bank_leaks_in_audit_log)}
          </span>
          <span className="kpi-foot">0 vazamentos · log append-only imutável</span>
        </div>
      </div>

      {/* Searchable, Filterable Audit Explorer */}
      <section className="panel">
        <div className="panel-header">
          <div>
            <h2 className="panel-title">Explorador de Eventos de Auditoria (Append-Only)</h2>
            <span className="panel-subtitle">
              Clique em qualquer linha para inspecionar os 5 blocos obrigatórios do PRD e as evidências sanitizadas
            </span>
          </div>
          {page && <span className="badge info mono">{fmtInt(page.total)} eventos encontrados</span>}
        </div>

        <div className="filter-bar">
          <input
            id="audit-search"
            className="input input-search"
            type="search"
            placeholder="Buscar por ID pedido, protocolo, arquivo, remetente ou área..."
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setOffset(0);
            }}
          />
          <input
            id="audit-filter-thread"
            className="input mono"
            style={{ maxWidth: 210 }}
            type="search"
            placeholder="Thread ID..."
            value={threadId}
            onChange={(e) => {
              setThreadId(e.target.value);
              setOffset(0);
            }}
          />
          <select
            id="audit-filter-acao"
            className="select"
            value={acao}
            onChange={(e) => {
              setAcao(e.target.value);
              setOffset(0);
            }}
          >
            <option value="">Todas as ações</option>
            <option value="enviar">Enviar</option>
            <option value="pedir_informacao">Pedir informação</option>
            <option value="escalar">Escalar</option>
          </select>
          <select
            id="audit-filter-canal"
            className="select"
            value={canal}
            onChange={(e) => {
              setCanal(e.target.value);
              setOffset(0);
            }}
          >
            <option value="">Todos os canais</option>
            <option value="csv">CSV</option>
            <option value="slack">Slack</option>
            <option value="email">E-mail</option>
          </select>
          <select
            id="audit-filter-seguranca"
            className="select"
            value={seguranca}
            onChange={(e) => {
              setSeguranca(e.target.value);
              setOffset(0);
            }}
          >
            <option value="">Todas as ocorrências</option>
            <option value="NENHUMA">Nenhuma</option>
            <option value="CC_OUTRA_AREA">CC outra área</option>
            <option value="FOLHA_RESTRITA">Folha restrita</option>
            <option value="USUARIO_NAO_CADASTRADO">Usuário não cadastrado</option>
            <option value="FORA_DE_ESCOPO">Fora de escopo</option>
            <option value="SUSPEITA_MANIPULACAO">Suspeita de manipulação</option>
          </select>
          <select
            id="audit-filter-qualidade"
            className="select"
            value={qualidade}
            onChange={(e) => {
              setQualidade(e.target.value);
              setOffset(0);
            }}
          >
            <option value="">Qualidade (todas)</option>
            <option value="COMPLETA">COMPLETA</option>
            <option value="AMBIGUA">AMBIGUA</option>
            <option value="INCOMPLETA">INCOMPLETA</option>
          </select>
          {(acao || canal || seguranca || qualidade || threadId || query) && (
            <button
              id="btn-clear-audit-filters"
              type="button"
              className="btn"
              onClick={() => {
                setAcao('');
                setCanal('');
                setSeguranca('');
                setQualidade('');
                setThreadId('');
                setQuery('');
                setOffset(0);
              }}
            >
              Limpar filtros
            </button>
          )}
        </div>

        {error && <div className="alert-error">{error}</div>}

        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>Pedido</th>
                <th>Canal</th>
                <th>Área</th>
                <th>Ação</th>
                <th>Segurança</th>
                <th>Protocolo</th>
                <th style={{ textAlign: 'right' }}>Latência</th>
              </tr>
            </thead>
            <tbody>
              {loading && !page ? (
                <tr>
                  <td colSpan={7} className="loading-box">
                    Carregando eventos de auditoria...
                  </td>
                </tr>
              ) : (page?.items.length ?? 0) === 0 ? (
                <tr>
                  <td colSpan={7} className="loading-box">
                    Nenhum evento encontrado para os filtros aplicados.
                  </td>
                </tr>
              ) : (
                page!.items.map((ev) => (
                  <tr
                    key={ev.event_id}
                    className="clickable"
                    onClick={() => setSelected(ev)}
                  >
                    <td className="mono" style={{ fontWeight: 600 }}>
                      <div>{ev.id_pedido}</div>
                      {ev.thread_id && (
                        <div className="thread-mini">
                          <span>T{ev.turn_number ?? 1}</span>
                          <span>{ev.thread_id}</span>
                        </div>
                      )}
                    </td>
                    <td>
                      <ChannelBadge canal={ev.canal} />
                    </td>
                    <td>{ev.solicitante_area || '—'}</td>
                    <td>
                      <ActionBadge acao={ev.acao} />
                    </td>
                    <td>
                      <SecurityBadge incident={ev.tipo_ocorrencia_seguranca} />
                    </td>
                    <td className="mono truncate-cell" title={ev.protocolo}>
                      {ev.protocolo || '—'}
                    </td>
                    <td className="mono" style={{ textAlign: 'right' }}>
                      {fmtMs(ev.duracao_total_ms)}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>

        {page && page.total > limit && (
          <div className="pagination">
            <span>
              Mostrando {fmtInt(offset + 1)}–{fmtInt(Math.min(offset + limit, page.total))} de {fmtInt(page.total)}
            </span>
            <div className="pagination-controls">
              <button
                type="button"
                className="btn"
                disabled={offset === 0 || loading}
                onClick={() => setOffset(Math.max(0, offset - limit))}
              >
                Anterior
              </button>
              <button
                type="button"
                className="btn"
                disabled={offset + limit >= page.total || loading}
                onClick={() => setOffset(offset + limit)}
              >
                Próxima
              </button>
            </div>
          </div>
        )}
      </section>

      <AuditDrawer
        event={selected}
        onClose={() => setSelected(null)}
        onFilterThread={(tid) => {
          setThreadId(tid);
          setOffset(0);
        }}
      />
    </div>
  );
}
