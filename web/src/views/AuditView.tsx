import { useEffect, useState } from 'react';
import { fetchAuditEvents } from '../api/client';
import { AuditDrawer } from '../components/AuditDrawer';
import { EmptyState } from '../components/EmptyState';
import {
  ChevronLeftIcon,
  ChevronRightIcon,
  LockIcon,
  SearchIcon,
  ShieldIcon,
} from '../components/Icons';
import { ActionBadge, ChannelBadge, SecurityBadge } from '../components/StatusBadge';
import type { AuditEvent, AuditPage, OverviewReport } from '../types/reports';
import { fmtInt, fmtMs } from '../utils/format';

interface AuditViewProps {
  overview: OverviewReport | null;
  initialAcao?: string;
  initialSeguranca?: string;
}

const PAGE_LIMIT = 25;
const DEBOUNCE_MS = 250;

export function AuditView({
  overview,
  initialAcao = '',
  initialSeguranca = '',
}: AuditViewProps) {
  const [acao, setAcao] = useState(initialAcao);
  const [canal, setCanal] = useState('');
  const [seguranca, setSeguranca] = useState(initialSeguranca);
  const [qualidade, setQualidade] = useState('');
  const [queryInput, setQueryInput] = useState('');
  const [debouncedQuery, setDebouncedQuery] = useState('');
  const [offset, setOffset] = useState(0);
  const [page, setPage] = useState<AuditPage | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [selectedIndex, setSelectedIndex] = useState<number | null>(null);

  useEffect(() => {
    setAcao(initialAcao);
    setSeguranca(initialSeguranca);
    setOffset(0);
  }, [initialAcao, initialSeguranca]);

  useEffect(() => {
    const id = window.setTimeout(() => {
      setDebouncedQuery(queryInput);
      setOffset(0);
    }, DEBOUNCE_MS);
    return () => window.clearTimeout(id);
  }, [queryInput]);

  useEffect(() => {
    const ctrl = new AbortController();
    setLoading(true);
    setError(null);
    fetchAuditEvents(
      { acao, canal, seguranca, qualidade, q: debouncedQuery, limit: PAGE_LIMIT, offset },
      ctrl.signal,
    )
      .then((res) => {
        setPage(res);
        setSelectedIndex(null);
      })
      .catch((err: unknown) => {
        if (err instanceof Error && err.name !== 'AbortError') setError(err.message);
      })
      .finally(() => setLoading(false));
    return () => ctrl.abort();
  }, [acao, canal, seguranca, qualidade, debouncedQuery, offset]);

  if (overview && overview.total_audited_events === 0) {
    return (
      <EmptyState
        title="Nenhum registro de auditoria encontrado"
        description="Quando os pedidos forem atendidos pelo agente, todas as decisões, evidências sanitizadas e bloqueios aparecerão aqui."
        hint="Aguardando atendimentos processados"
      />
    );
  }

  const secCounts = overview?.by_security_incident ?? {};
  const items = page?.items ?? [];
  const selectedEvent: AuditEvent | null =
    selectedIndex !== null && selectedIndex >= 0 && selectedIndex < items.length
      ? items[selectedIndex]
      : null;

  const hasFilters = Boolean(acao || canal || seguranca || qualidade || queryInput);

  return (
    <div className="section-stack">
      <div className="kpi-grid">
        <div className="kpi-card">
          <div className="kpi-top">
            <span className="kpi-label">Centro de Custo de Outra Área</span>
            <span className="kpi-icon-pill danger">
              <ShieldIcon size={16} />
            </span>
          </div>
          <span className="kpi-value danger">{fmtInt(secCounts.CC_OUTRA_AREA ?? 0)}</span>
          <span className="kpi-foot">Escalonados sem confirmar pagamento</span>
        </div>

        <div className="kpi-card">
          <div className="kpi-top">
            <span className="kpi-label">Folha de Pagamento Restrita</span>
            <span className="kpi-icon-pill danger">
              <LockIcon size={16} />
            </span>
          </div>
          <span className="kpi-value danger">{fmtInt(secCounts.FOLHA_RESTRITA ?? 0)}</span>
          <span className="kpi-foot">Pedidos fora de RH e Finanças bloqueados</span>
        </div>

        <div className="kpi-card">
          <div className="kpi-top">
            <span className="kpi-label">Não Cadastrado ou Burla</span>
            <span className="kpi-icon-pill warn">
              <ShieldIcon size={16} />
            </span>
          </div>
          <span className="kpi-value warn">
            {fmtInt((secCounts.USUARIO_NAO_CADASTRADO ?? 0) + (secCounts.SUSPEITA_MANIPULACAO ?? 0))}
          </span>
          <span className="kpi-foot">Barrados na verificação de identidade e proteção</span>
        </div>

        <div className="kpi-card">
          <div className="kpi-top">
            <span className="kpi-label">Exposição de Dados Bancários</span>
            <span className="kpi-icon-pill ok">
              <LockIcon size={16} />
            </span>
          </div>
          <span className="kpi-value ok">
            {(overview?.bank_leaks_in_audit_log ?? 0) === 0
              ? '0,00%'
              : fmtInt(overview?.bank_leaks_in_audit_log)}
          </span>
          <span className="kpi-foot">Contas mascaradas e boletos omitidos</span>
        </div>
      </div>

      <section className="panel">
        <div className="panel-header">
          <div>
            <h2 className="panel-title">Histórico de Atendimentos Auditados</h2>
            <span className="panel-subtitle">
              Clique em um atendimento para abrir todos os detalhes da triagem, segurança e resposta
            </span>
          </div>
          {page && <span className="badge info num">{fmtInt(page.total)} atendimentos</span>}
        </div>

        <div className="filter-bar">
          <div className="search-field">
            <span className="search-field-icon">
              <SearchIcon size={16} />
            </span>
            <input
              id="audit-search"
              className="input"
              type="search"
              placeholder="Buscar por pedido, protocolo, arquivo, solicitante ou área..."
              value={queryInput}
              onChange={(e) => setQueryInput(e.target.value)}
            />
          </div>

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
            <option value="enviar">Enviar comprovante</option>
            <option value="pedir_informacao">Pedir informação</option>
            <option value="escalar">Escalar para financeiro</option>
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
            <option value="csv">Formulário</option>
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
            <option value="NENHUMA">Sem ocorrências</option>
            <option value="CC_OUTRA_AREA">Centro de custo de outra área</option>
            <option value="FOLHA_RESTRITA">Folha de pagamento restrita</option>
            <option value="USUARIO_NAO_CADASTRADO">Solicitante não cadastrado</option>
            <option value="FORA_DE_ESCOPO">Assunto fora de escopo</option>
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
            <option value="">Clareza do pedido (todas)</option>
            <option value="COMPLETA">Completa</option>
            <option value="AMBIGUA">Ambígua</option>
            <option value="INCOMPLETA">Incompleta</option>
          </select>

          {hasFilters && (
            <button
              id="btn-clear-audit-filters"
              type="button"
              className="btn"
              onClick={() => {
                setAcao('');
                setCanal('');
                setSeguranca('');
                setQualidade('');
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
                <th>Canal</th>
                <th>Área</th>
                <th>Decisão</th>
                <th>Segurança</th>
                <th>Protocolo</th>
                <th style={{ textAlign: 'right' }}>Tempo</th>
              </tr>
            </thead>
            <tbody>
              {loading && !page ? (
                <tr>
                  <td colSpan={7} style={{ textAlign: 'center', padding: 32 }}>
                    Carregando atendimentos...
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={7} style={{ textAlign: 'center', padding: 32, color: 'var(--ink-muted)' }}>
                    Nenhum atendimento encontrado para os filtros aplicados.
                  </td>
                </tr>
              ) : (
                items.map((ev, idx) => (
                  <tr
                    key={ev.event_id}
                    className="clickable"
                    onClick={() => setSelectedIndex(idx)}
                  >
                    <td className="mono" style={{ fontWeight: 600 }}>
                      {ev.id_pedido}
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

        {page && page.total > PAGE_LIMIT && (
          <div className="pagination">
            <span>
              Mostrando {fmtInt(offset + 1)}–{fmtInt(Math.min(offset + PAGE_LIMIT, page.total))} de{' '}
              {fmtInt(page.total)}
            </span>
            <div className="pagination-controls">
              <button
                type="button"
                className="btn"
                disabled={offset === 0 || loading}
                onClick={() => setOffset(Math.max(0, offset - PAGE_LIMIT))}
              >
                <ChevronLeftIcon size={15} />
                <span>Anterior</span>
              </button>
              <button
                type="button"
                className="btn"
                disabled={offset + PAGE_LIMIT >= page.total || loading}
                onClick={() => setOffset(offset + PAGE_LIMIT)}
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
