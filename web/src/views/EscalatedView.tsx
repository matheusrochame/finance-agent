import { useEffect, useState } from 'react';
import { fetchAuditEvents } from '../api/client';
import { AuditDrawer } from '../components/AuditDrawer';
import { EmptyState } from '../components/EmptyState';
import {
  AlertCircleIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  InboxIcon,
  LockIcon,
  SearchIcon,
  ShieldIcon,
} from '../components/Icons';
import { ChannelBadge } from '../components/StatusBadge';
import type { AuditEvent, AuditPage, OverviewReport } from '../types/reports';
import { fmtDateTime, fmtInt } from '../utils/format';
import { formatRuleLabel } from '../utils/labels';

interface EscalatedViewProps {
  overview: OverviewReport | null;
}

interface ReasonFilterOption {
  value: string;
  label: string;
}

const ESCALATED_ACTION = 'escalar';
const ESCALATED_PAGE_LIMIT = 25;
const SEARCH_DEBOUNCE_MS = 250;

const REASON_FILTERS: ReasonFilterOption[] = [
  { value: '', label: 'Todos os escalados' },
  { value: 'NENHUMA', label: 'Não localizado na base' },
  { value: 'CC_OUTRA_AREA', label: 'Centro de custo de outra área' },
  { value: 'FOLHA_RESTRITA', label: 'Folha de pagamento restrita' },
  { value: 'USUARIO_NAO_CADASTRADO', label: 'Solicitante não cadastrado' },
  { value: 'FORA_DE_ESCOPO', label: 'Assunto fora de escopo' },
  { value: 'SUSPEITA_MANIPULACAO', label: 'Suspeita de manipulação' },
];

export function EscalatedView({ overview }: EscalatedViewProps) {
  const [seguranca, setSeguranca] = useState('');
  const [canal, setCanal] = useState('');
  const [queryInput, setQueryInput] = useState('');
  const [debouncedQuery, setDebouncedQuery] = useState('');
  const [offset, setOffset] = useState(0);
  const [page, setPage] = useState<AuditPage | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [selectedIndex, setSelectedIndex] = useState<number | null>(null);

  useEffect(() => {
    const timer = window.setTimeout(() => {
      setDebouncedQuery(queryInput);
      setOffset(0);
    }, SEARCH_DEBOUNCE_MS);
    return () => window.clearTimeout(timer);
  }, [queryInput]);

  useEffect(() => {
    const ctrl = new AbortController();
    setLoading(true);
    setError(null);
    fetchAuditEvents(
      {
        acao: ESCALATED_ACTION,
        canal,
        seguranca,
        q: debouncedQuery,
        limit: ESCALATED_PAGE_LIMIT,
        offset,
      },
      ctrl.signal,
    )
      .then((res) => {
        setPage(res);
        setSelectedIndex(null);
      })
      .catch((err: unknown) => {
        if (err instanceof Error && err.name !== 'AbortError') {
          setError(err.message);
        }
      })
      .finally(() => setLoading(false));
    return () => ctrl.abort();
  }, [canal, seguranca, debouncedQuery, offset]);

  const totalEscalated = overview?.by_action.escalar ?? 0;

  if (overview && totalEscalated === 0) {
    return (
      <EmptyState
        title="Nenhum atendimento escalado no momento"
        description="Todas as solicitações recebidas até agora foram resolvidas automaticamente pelo agente ou aguardam apenas informações do solicitante."
        hint="Fila de atendimento humano zerada"
      />
    );
  }

  const secCounts = overview?.by_security_incident ?? {};
  const ruleCounts = overview?.by_rule ?? {};
  const notFoundCount = ruleCounts.REGRA_5_COMPROVANTE_NAO_ENCONTRADO ?? 0;
  const wrongAreaCount = secCounts.CC_OUTRA_AREA ?? 0;
  const restrictedCount =
    (secCounts.FOLHA_RESTRITA ?? 0) +
    (secCounts.USUARIO_NAO_CADASTRADO ?? 0) +
    (secCounts.SUSPEITA_MANIPULACAO ?? 0);

  const items = page?.items ?? [];
  const selectedEvent: AuditEvent | null =
    selectedIndex !== null && selectedIndex >= 0 && selectedIndex < items.length
      ? items[selectedIndex]
      : null;

  const hasFilters = Boolean(seguranca || canal || queryInput);

  const selectReasonFilter = (value: string) => {
    setSeguranca(value);
    setOffset(0);
  };

  return (
    <div className="section-stack">
      <div className="kpi-grid">
        <button
          type="button"
          className={`kpi-card interactive ${seguranca === '' ? 'selected' : ''}`}
          onClick={() => selectReasonFilter('')}
        >
          <div className="kpi-top">
            <span className="kpi-label">Total na Fila de Escalados</span>
            <span className="kpi-icon-pill danger">
              <InboxIcon size={16} />
            </span>
          </div>
          <span className="kpi-value danger">{fmtInt(totalEscalated)}</span>
          <span className="kpi-foot">Pedidos encaminhados para tratativa do financeiro</span>
        </button>

        <button
          type="button"
          className={`kpi-card interactive ${seguranca === 'NENHUMA' ? 'selected' : ''}`}
          onClick={() => selectReasonFilter('NENHUMA')}
        >
          <div className="kpi-top">
            <span className="kpi-label">Não Localizados na Base</span>
            <span className="kpi-icon-pill info">
              <AlertCircleIcon size={16} />
            </span>
          </div>
          <span className="kpi-value">{fmtInt(notFoundCount)}</span>
          <span className="kpi-foot">Requerem busca manual de comprovante</span>
        </button>

        <button
          type="button"
          className={`kpi-card interactive ${seguranca === 'CC_OUTRA_AREA' ? 'selected' : ''}`}
          onClick={() => selectReasonFilter('CC_OUTRA_AREA')}
        >
          <div className="kpi-top">
            <span className="kpi-label">Centro de Custo de Outra Área</span>
            <span className="kpi-icon-pill warn">
              <ShieldIcon size={16} />
            </span>
          </div>
          <span className="kpi-value warn">{fmtInt(wrongAreaCount)}</span>
          <span className="kpi-foot">Dependem de validação de acesso pelo financeiro</span>
        </button>

        <button
          type="button"
          className={`kpi-card interactive ${seguranca === 'FOLHA_RESTRITA' ? 'selected' : ''}`}
          onClick={() => selectReasonFilter('FOLHA_RESTRITA')}
        >
          <div className="kpi-top">
            <span className="kpi-label">Folha Restrita e Proteção</span>
            <span className="kpi-icon-pill danger">
              <LockIcon size={16} />
            </span>
          </div>
          <span className="kpi-value danger">{fmtInt(restrictedCount)}</span>
          <span className="kpi-foot">Folha, solicitante não cadastrado ou tentativa de burla</span>
        </button>
      </div>

      <section className="panel">
        <div className="panel-header">
          <div>
            <h2 className="panel-title">Fila de Atendimentos Escalados</h2>
            <span className="panel-subtitle">
              Clique em um atendimento para ler a mensagem original, o motivo do encaminhamento e a resposta enviada
            </span>
          </div>
          {page && <span className="badge danger num">{fmtInt(page.total)} na fila</span>}
        </div>

        <div className="filter-pills" role="group" aria-label="Filtrar por motivo do escalonamento">
          {REASON_FILTERS.map((opt) => (
            <button
              key={opt.value || 'all'}
              type="button"
              className={`filter-pill ${seguranca === opt.value ? 'active' : ''}`}
              onClick={() => selectReasonFilter(opt.value)}
            >
              {opt.label}
            </button>
          ))}
        </div>

        <div className="filter-bar">
          <div className="search-field">
            <span className="search-field-icon">
              <SearchIcon size={16} />
            </span>
            <input
              id="escalated-search"
              className="input"
              type="search"
              placeholder="Buscar por pedido, solicitante, área, justificativa ou protocolo..."
              value={queryInput}
              onChange={(e) => setQueryInput(e.target.value)}
            />
          </div>

          <select
            id="escalated-filter-canal"
            className="select"
            value={canal}
            onChange={(e) => {
              setCanal(e.target.value);
              setOffset(0);
            }}
          >
            <option value="">Todos os canais</option>
            <option value="email">E-mail</option>
            <option value="slack">Slack</option>
            <option value="csv">Formulário</option>
          </select>

          {hasFilters && (
            <button
              id="btn-clear-escalated-filters"
              type="button"
              className="btn"
              onClick={() => {
                setSeguranca('');
                setCanal('');
                setQueryInput('');
                setDebouncedQuery('');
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
                <th>Solicitante</th>
                <th>Canal</th>
                <th>Motivo do escalonamento</th>
                <th>Resumo da triagem</th>
                <th>Protocolo</th>
              </tr>
            </thead>
            <tbody>
              {loading && !page ? (
                <tr>
                  <td colSpan={6} style={{ textAlign: 'center', padding: 32 }}>
                    Carregando atendimentos escalados...
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={6} style={{ textAlign: 'center', padding: 32, color: 'var(--ink-muted)' }}>
                    Nenhum atendimento escalado encontrado para os filtros aplicados.
                  </td>
                </tr>
              ) : (
                items.map((ev, idx) => {
                  const ruleInfo = formatRuleLabel(ev.regra_principal);
                  return (
                    <tr
                      key={ev.event_id}
                      className="clickable"
                      onClick={() => setSelectedIndex(idx)}
                    >
                      <td>
                        <div className="mono" style={{ fontWeight: 600 }}>
                          {ev.id_pedido}
                        </div>
                        <div className="cell-subtext">{fmtDateTime(ev.recebido_em)}</div>
                      </td>
                      <td>
                        <div style={{ fontWeight: 500 }}>{ev.solicitante_area || 'Área não identificada'}</div>
                        <div className="cell-subtext">{ev.remetente_id}</div>
                      </td>
                      <td>
                        <ChannelBadge canal={ev.canal} />
                      </td>
                      <td>
                        <span
                          className={`badge ${ruleInfo.tone ?? 'danger'}`}
                          title={ev.regra_principal}
                        >
                          {ruleInfo.label}
                        </span>
                      </td>
                      <td className="truncate-cell" title={ev.justificativa}>
                        {ev.justificativa}
                      </td>
                      <td className="mono" title={ev.protocolo}>
                        {ev.protocolo || '—'}
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>

        {page && page.total > ESCALATED_PAGE_LIMIT && (
          <div className="pagination">
            <span>
              Mostrando {fmtInt(offset + 1)}–{fmtInt(Math.min(offset + ESCALATED_PAGE_LIMIT, page.total))}{' '}
              de {fmtInt(page.total)}
            </span>
            <div className="pagination-controls">
              <button
                type="button"
                className="btn"
                disabled={offset === 0 || loading}
                onClick={() => setOffset(Math.max(0, offset - ESCALATED_PAGE_LIMIT))}
              >
                <ChevronLeftIcon size={15} />
                <span>Anterior</span>
              </button>
              <button
                type="button"
                className="btn"
                disabled={offset + ESCALATED_PAGE_LIMIT >= page.total || loading}
                onClick={() => setOffset(offset + ESCALATED_PAGE_LIMIT)}
              >
                <span>Próxima</span>
                <ChevronRightIcon size={15} />
              </button>
            </div>
          </div>
        )}
      </section>

      <AuditDrawer
        event={selectedEvent}
        onClose={() => setSelectedIndex(null)}
        hasPrev={selectedIndex !== null && selectedIndex > 0}
        hasNext={selectedIndex !== null && selectedIndex < items.length - 1}
        onPrev={() => setSelectedIndex((idx) => (idx !== null && idx > 0 ? idx - 1 : idx))}
        onNext={() =>
          setSelectedIndex((idx) => (idx !== null && idx < items.length - 1 ? idx + 1 : idx))
        }
      />
    </div>
  );
}
