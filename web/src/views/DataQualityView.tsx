import { useEffect, useState } from 'react';
import { fetchQuarantine } from '../api/client';
import { BarBreakdown } from '../components/BarBreakdown';
import { EmptyState } from '../components/EmptyState';
import {
  ChevronLeftIcon,
  ChevronRightIcon,
  DatabaseIcon,
  SearchIcon,
  ShieldIcon,
} from '../components/Icons';
import type { DataQualityResponse, QuarantinePage } from '../types/reports';
import { fmtDateTime, fmtInt, fmtPct } from '../utils/format';
import {
  formatAnomalyInfo,
  formatQuarantineReason,
  groupQuarantineReasonsForChart,
} from '../utils/labels';

interface DataQualityViewProps {
  data: DataQualityResponse | null;
}

const PAGE_LIMIT = 20;
const DEBOUNCE_MS = 250;

export function DataQualityView({ data }: DataQualityViewProps) {
  const [reason, setReason] = useState('');
  const [format, setFormat] = useState('');
  const [queryInput, setQueryInput] = useState('');
  const [debouncedQuery, setDebouncedQuery] = useState('');
  const [offset, setOffset] = useState(0);
  const [page, setPage] = useState<QuarantinePage | null>(null);
  const [loadingQ, setLoadingQ] = useState(false);
  const [errQ, setErrQ] = useState<string | null>(null);

  useEffect(() => {
    const id = window.setTimeout(() => {
      setDebouncedQuery(queryInput);
      setOffset(0);
    }, DEBOUNCE_MS);
    return () => window.clearTimeout(id);
  }, [queryInput]);

  useEffect(() => {
    if (!data?.available) return;
    const ctrl = new AbortController();
    setLoadingQ(true);
    setErrQ(null);
    fetchQuarantine(
      { reason, format, q: debouncedQuery, limit: PAGE_LIMIT, offset },
      ctrl.signal,
    )
      .then((res) => setPage(res))
      .catch((err: unknown) => {
        if (err instanceof Error && err.name !== 'AbortError') setErrQ(err.message);
      })
      .finally(() => setLoadingQ(false));
    return () => ctrl.abort();
  }, [data?.available, reason, format, debouncedQuery, offset]);

  if (!data || !data.available || !data.report) {
    return (
      <EmptyState
        title="Relatório de qualidade ainda não disponível"
        description="Execute o processamento inicial dos arquivos de comprovantes para visualizar os índices de aproveitamento, tratamentos aplicados e registros em quarentena."
        hint="Aguardando carga inicial dos comprovantes"
      />
    );
  }

  const r = data.report;
  const totalFiles = r.files.xml + r.files.txt + r.files.excel;
  const totalProcessed = r.records.valid_total + r.records.quarantined_total;
  const recoveryPct = totalProcessed > 0 ? (r.records.valid_total / totalProcessed) * 100 : 0;

  const formatItems = [
    {
      key: 'xml',
      label: `Arquivos XML (${fmtInt(r.files.xml)} arquivos)`,
      value: r.records.by_format.xml ?? 0,
      tone: 'info' as const,
    },
    {
      key: 'txt',
      label: `Arquivos de texto TXT (${fmtInt(r.files.txt)} arquivos)`,
      value: r.records.by_format.txt ?? 0,
      tone: 'ok' as const,
    },
    {
      key: 'excel',
      label: `Planilhas Excel (${fmtInt(r.files.excel)} arquivos)`,
      value: r.records.by_format.excel ?? 0,
      tone: 'warn' as const,
    },
  ];

  const anomalyEntries = Object.entries(r.anomalies).sort((a, b) => b[1] - a[1]);

  const groupedQuarantine = groupQuarantineReasonsForChart(r.quarantine_by_reason)
    .slice(0, 8)
    .map((item) => ({
      key: item.key,
      label: item.label,
      value: item.value,
      tone: 'danger' as const,
      hint: item.rawCodeHint,
    }));

  return (
    <div className="section-stack">
      <div className="kpi-grid">
        <div className="kpi-card">
          <div className="kpi-top">
            <span className="kpi-label">Comprovantes Válidos</span>
            <span className="kpi-icon-pill ok">
              <DatabaseIcon size={16} />
            </span>
          </div>
          <span className="kpi-value ok">{fmtInt(r.records.valid_total)}</span>
          <span className="kpi-foot">
            {fmtPct(recoveryPct, 2)} aproveitamento ({fmtInt(totalFiles)} arquivos em{' '}
            {r.duration_seconds.toFixed(1)}s)
          </span>
        </div>

        <div className="kpi-card">
          <div className="kpi-top">
            <span className="kpi-label">Pagamentos Únicos</span>
            <span className="kpi-icon-pill info">
              <DatabaseIcon size={16} />
            </span>
          </div>
          <span className="kpi-value">{fmtInt(r.records.unique_protocols)}</span>
          <span className="kpi-foot">
            {fmtInt(r.records.duplicate_protocol_groups)} duplicidades consolidadas ·{' '}
            {fmtInt(r.records.second_via_winners)} em 2ª via
          </span>
        </div>

        <div className="kpi-card">
          <div className="kpi-top">
            <span className="kpi-label">Isolados em Quarentena</span>
            <span className="kpi-icon-pill danger">
              <ShieldIcon size={16} />
            </span>
          </div>
          <span className="kpi-value danger">{fmtInt(r.records.quarantined_total)}</span>
          <span className="kpi-foot">Registros incompletos descartados com segurança</span>
        </div>

        <div className="kpi-card">
          <div className="kpi-top">
            <span className="kpi-label">Cadastros de Referência</span>
            <span className="kpi-icon-pill info">
              <DatabaseIcon size={16} />
            </span>
          </div>
          <span className="kpi-value">{fmtInt(r.masters.fornecedores)}</span>
          <span className="kpi-foot">
            fornecedores · {fmtInt(r.masters.centros_custo)} centros de custo ·{' '}
            {fmtInt(r.masters.solicitantes)} solicitantes
          </span>
        </div>
      </div>

      <div className="two-col-grid">
        <section className="panel">
          <div className="panel-header">
            <div>
              <h2 className="panel-title">Comprovantes Válidos por Tipo de Arquivo</h2>
              <span className="panel-subtitle">Processado em {fmtDateTime(r.generated_at)}</span>
            </div>
          </div>
          <BarBreakdown items={formatItems} total={r.records.valid_total} />
        </section>

        <section className="panel">
          <div className="panel-header">
            <div>
              <h2 className="panel-title">Principais Motivos de Quarentena</h2>
              <span className="panel-subtitle">
                Causas consolidadas de descarte preventivo durante a carga
              </span>
            </div>
          </div>
          <BarBreakdown items={groupedQuarantine} total={r.records.quarantined_total} />
        </section>
      </div>

      <section className="panel">
        <div className="panel-header">
          <div>
            <h2 className="panel-title">
              Anomalias Identificadas e Correções Automáticas ({anomalyEntries.length})
            </h2>
            <span className="panel-subtitle">
              Ajustes realizados nos arquivos legados antes de disponibilizar os comprovantes para consulta
            </span>
          </div>
        </div>
        <div className="table-wrap" style={{ maxHeight: 360, overflowY: 'auto' }}>
          <table className="data-table">
            <thead>
              <tr>
                <th>Tratamento aplicado</th>
                <th>Categoria</th>
                <th style={{ textAlign: 'right' }}>Ocorrências</th>
              </tr>
            </thead>
            <tbody>
              {anomalyEntries.map(([code, count]) => {
                const info = formatAnomalyInfo(code);
                return (
                  <tr key={code}>
                    <td title={code}>{info.label}</td>
                    <td>
                      <span className="badge neutral">{info.category}</span>
                    </td>
                    <td className="mono" style={{ textAlign: 'right', fontWeight: 600 }}>
                      {fmtInt(count)}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </section>

      <section className="panel">
        <div className="panel-header">
          <div>
            <h2 className="panel-title">Registros Isolados em Quarentena</h2>
            <span className="panel-subtitle">
              Trechos com falha estrutural impedidos de entrar na base oficial, com dados bancários ocultados
            </span>
          </div>
          {page && <span className="badge neutral num">{fmtInt(page.total)} registros</span>}
        </div>

        <div className="filter-bar">
          <div className="search-field">
            <span className="search-field-icon">
              <SearchIcon size={16} />
            </span>
            <input
              id="quarantine-search"
              className="input"
              type="search"
              placeholder="Buscar por nome do arquivo, protocolo ou trecho..."
              value={queryInput}
              onChange={(e) => setQueryInput(e.target.value)}
            />
          </div>
          <select
            id="quarantine-format"
            className="select"
            value={format}
            onChange={(e) => {
              setFormat(e.target.value);
              setOffset(0);
            }}
          >
            <option value="">Todos os formatos</option>
            <option value="xml">XML</option>
            <option value="txt">TXT</option>
            <option value="excel">Excel</option>
          </select>
          <select
            id="quarantine-reason"
            className="select"
            value={reason}
            onChange={(e) => {
              setReason(e.target.value);
              setOffset(0);
            }}
          >
            <option value="">Todos os motivos</option>
            {(page?.available_reasons ?? []).map((m) => (
              <option key={m} value={m} title={m}>
                {formatQuarantineReason(m)}
              </option>
            ))}
          </select>
        </div>

        {errQ && <div className="alert-error">{errQ}</div>}

        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>Arquivo de origem</th>
                <th>Formato</th>
                <th>Referência</th>
                <th>Motivo do isolamento</th>
                <th>Trecho sanitizado</th>
              </tr>
            </thead>
            <tbody>
              {loadingQ && !page ? (
                <tr>
                  <td colSpan={5} style={{ textAlign: 'center', padding: 32 }}>
                    Carregando registros em quarentena...
                  </td>
                </tr>
              ) : (page?.items.length ?? 0) === 0 ? (
                <tr>
                  <td colSpan={5} style={{ textAlign: 'center', padding: 32, color: 'var(--ink-muted)' }}>
                    Nenhum registro encontrado para os filtros selecionados.
                  </td>
                </tr>
              ) : (
                page!.items.map((item) => (
                  <tr key={item.id}>
                    <td className="mono">{item.arquivo}</td>
                    <td>
                      <span className="badge info">{item.origem_formato.toUpperCase()}</span>
                    </td>
                    <td className="mono">{item.linha_ou_ref}</td>
                    <td>
                      <span className="badge danger" title={item.motivo}>
                        {formatQuarantineReason(item.motivo)}
                      </span>
                    </td>
                    <td className="mono truncate-cell" title={item.snippet_sanitizado}>
                      {item.snippet_sanitizado || '—'}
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
                disabled={offset === 0 || loadingQ}
                onClick={() => setOffset(Math.max(0, offset - PAGE_LIMIT))}
              >
                <ChevronLeftIcon size={15} />
                <span>Anterior</span>
              </button>
              <button
                type="button"
                className="btn"
                disabled={offset + PAGE_LIMIT >= page.total || loadingQ}
                onClick={() => setOffset(offset + PAGE_LIMIT)}
              >
                <span>Próxima</span>
                <ChevronRightIcon size={15} />
              </button>
            </div>
          </div>
        )}
      </section>
    </div>
  );
}
