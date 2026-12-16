import { useEffect, useState } from 'react';
import { fetchQuarantine } from '../api/client';
import { BarBreakdown } from '../components/BarBreakdown';
import { EmptyState } from '../components/EmptyState';
import type { DataQualityResponse, QuarantinePage } from '../types/reports';
import { fmtDateTime, fmtInt, fmtPct } from '../utils/format';

interface DataQualityViewProps {
  data: DataQualityResponse | null;
}

export function DataQualityView({ data }: DataQualityViewProps) {
  const [reason, setReason] = useState('');
  const [format, setFormat] = useState('');
  const [query, setQuery] = useState('');
  const [offset, setOffset] = useState(0);
  const [page, setPage] = useState<QuarantinePage | null>(null);
  const [loadingQ, setLoadingQ] = useState(false);
  const [errQ, setErrQ] = useState<string | null>(null);
  const limit = 20;

  useEffect(() => {
    if (!data?.available) return;
    const ctrl = new AbortController();
    setLoadingQ(true);
    setErrQ(null);
    fetchQuarantine({ reason, format, q: query, limit, offset }, ctrl.signal)
      .then((res) => setPage(res))
      .catch((err: unknown) => {
        if (err instanceof Error && err.name !== 'AbortError') setErrQ(err.message);
      })
      .finally(() => setLoadingQ(false));
    return () => ctrl.abort();
  }, [data?.available, reason, format, query, offset]);

  if (!data || !data.available || !data.report) {
    return (
      <EmptyState
        title="Relatório de Qualidade de Dados ainda não gerado"
        description="Execute o Fluxo A (ETL em Python 3.15) para processar os 175 arquivos legados, gerar o relatório de anomalias e popular a tabela de quarentena."
        command="make etl"
      />
    );
  }

  const r = data.report;
  const totalFiles = r.files.xml + r.files.txt + r.files.excel;
  const totalProcessed = r.records.valid_total + r.records.quarantined_total;
  const recoveryPct = totalProcessed > 0 ? (r.records.valid_total / totalProcessed) * 100 : 0;

  const formatItems = [
    { key: 'xml', label: `XML (${r.files.xml} arquivos)`, value: r.records.by_format.xml ?? 0, tone: 'info' as const },
    { key: 'txt', label: `TXT (${r.files.txt} arquivos)`, value: r.records.by_format.txt ?? 0, tone: 'ok' as const },
    { key: 'excel', label: `Excel (${r.files.excel} arquivos)`, value: r.records.by_format.excel ?? 0, tone: 'warn' as const },
  ];

  const anomalyEntries = Object.entries(r.anomalies).sort((a, b) => b[1] - a[1]);
  const topQuarantineReasons = Object.entries(r.quarantine_by_reason)
    .sort((a, b) => b[1] - a[1])
    .slice(0, 8)
    .map(([k, v]) => ({ key: k, label: k, value: v, tone: 'danger' as const }));

  return (
    <div className="section-stack">
      {/* ETL Summary KPIs */}
      <div className="kpi-grid">
        <div className="kpi-card">
          <span className="kpi-label">Registros Válidos</span>
          <span className="kpi-value ok">{fmtInt(r.records.valid_total)}</span>
          <span className="kpi-foot">
            {fmtPct(recoveryPct, 2)} aproveitamento ({fmtInt(totalFiles)} arquivos em {r.duration_seconds.toFixed(1)}s)
          </span>
        </div>
        <div className="kpi-card">
          <span className="kpi-label">Protocolos Únicos</span>
          <span className="kpi-value">{fmtInt(r.records.unique_protocols)}</span>
          <span className="kpi-foot">
            {fmtInt(r.records.duplicate_protocol_groups)} grupos duplicados · {fmtInt(r.records.second_via_winners)} resolvidos p/ 2ª via
          </span>
        </div>
        <div className="kpi-card">
          <span className="kpi-label">Em Quarentena</span>
          <span className="kpi-value danger">{fmtInt(r.records.quarantined_total)}</span>
          <span className="kpi-foot">Irrecuperáveis isolados em consulta.quarentena_comprovantes</span>
        </div>
        <div className="kpi-card">
          <span className="kpi-label">Cadastros Mestres</span>
          <span className="kpi-value">{fmtInt(r.masters.fornecedores)}</span>
          <span className="kpi-foot">
            fornecedores · {fmtInt(r.masters.centros_custo)} CCs · {fmtInt(r.masters.solicitantes)} solicitantes · {fmtInt(r.records.payroll_canonical)} folha
          </span>
        </div>
      </div>

      {/* Format Breakdown + Top Quarantine Reasons */}
      <div className="two-col-grid">
        <section className="panel">
          <div className="panel-header">
            <h2 className="panel-title">Registros Válidos por Formato Legado</h2>
            <span className="panel-subtitle">Gerado em {fmtDateTime(r.generated_at)}</span>
          </div>
          <BarBreakdown items={formatItems} total={r.records.valid_total} />
        </section>

        <section className="panel">
          <div className="panel-header">
            <h2 className="panel-title">Principais Motivos de Quarentena</h2>
            <span className="panel-subtitle">Top 8 causas de descarte seguro</span>
          </div>
          <BarBreakdown items={topQuarantineReasons} total={r.records.quarantined_total} monoLabels />
        </section>
      </div>

      {/* Full Anomalies Table */}
      <section className="panel">
        <div className="panel-header">
          <h2 className="panel-title">Anomalias Detectadas e Tratamentos Aplicados ({anomalyEntries.length})</h2>
          <span className="panel-subtitle">Rastreabilidade completa do Fluxo A (Python 3.15)</span>
        </div>
        <div className="table-wrap" style={{ maxHeight: 340, overflowY: 'auto' }}>
          <table className="data-table">
            <thead>
              <tr>
                <th>Código da Anomalia / Tratamento</th>
                <th style={{ textAlign: 'right' }}>Ocorrências</th>
              </tr>
            </thead>
            <tbody>
              {anomalyEntries.map(([code, count]) => (
                <tr key={code}>
                  <td className="mono">{code}</td>
                  <td className="mono" style={{ textAlign: 'right', fontWeight: 600 }}>
                    {fmtInt(count)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      {/* Interactive Quarantine Explorer */}
      <section className="panel">
        <div className="panel-header">
          <div>
            <h2 className="panel-title">Explorador da Tabela de Quarentena</h2>
            <span className="panel-subtitle">
              Consulta ao vivo em <code className="mono">consulta.quarentena_comprovantes</code> com snippets sanitizados (Regra 4)
            </span>
          </div>
          {page && <span className="badge neutral mono">{fmtInt(page.total)} registros</span>}
        </div>

        <div className="filter-bar">
          <input
            id="quarantine-search"
            className="input input-search"
            type="search"
            placeholder="Buscar por arquivo, protocolo bruto ou trecho..."
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setOffset(0);
            }}
          />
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
              <option key={m} value={m}>
                {m}
              </option>
            ))}
          </select>
        </div>

        {errQ && <div className="alert-error">{errQ}</div>}

        <div className="table-wrap">
          <table className="data-table">
            <thead>
              <tr>
                <th>Arquivo</th>
                <th>Formato</th>
                <th>Ref</th>
                <th>Motivo</th>
                <th>Snippet Sanitizado</th>
              </tr>
            </thead>
            <tbody>
              {loadingQ && !page ? (
                <tr>
                  <td colSpan={5} className="loading-box">
                    Carregando quarentena...
                  </td>
                </tr>
              ) : (page?.items.length ?? 0) === 0 ? (
                <tr>
                  <td colSpan={5} className="loading-box">
                    Nenhum registro encontrado para os filtros selecionados.
                  </td>
                </tr>
              ) : (
                page!.items.map((item) => (
                  <tr key={item.id}>
                    <td className="mono">{item.arquivo}</td>
                    <td>
                      <span className="badge info mono">{item.origem_formato.toUpperCase()}</span>
                    </td>
                    <td className="mono">{item.linha_ou_ref}</td>
                    <td>
                      <span className="badge danger mono">{item.motivo}</span>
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

        {page && page.total > limit && (
          <div className="pagination">
            <span>
              Mostrando {fmtInt(offset + 1)}–{fmtInt(Math.min(offset + limit, page.total))} de {fmtInt(page.total)}
            </span>
            <div className="pagination-controls">
              <button
                type="button"
                className="btn"
                disabled={offset === 0 || loadingQ}
                onClick={() => setOffset(Math.max(0, offset - limit))}
              >
                Anterior
              </button>
              <button
                type="button"
                className="btn"
                disabled={offset + limit >= page.total || loadingQ}
                onClick={() => setOffset(offset + limit)}
              >
                Próxima
              </button>
            </div>
          </div>
        )}
      </section>
    </div>
  );
}
