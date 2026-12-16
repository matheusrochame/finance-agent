import { useCallback, useEffect, useState } from 'react';
import {
  downloadJSON,
  fetchDataQuality,
  fetchEval,
  fetchHealth,
  fetchOverview,
} from './api/client';
import type {
  DataQualityResponse,
  EvalResponse,
  OverviewReport,
} from './types/reports';
import { fmtInt } from './utils/format';
import { AuditView } from './views/AuditView';
import { DataQualityView } from './views/DataQualityView';
import { EvalView } from './views/EvalView';
import { OverviewView } from './views/OverviewView';
import { SimulatorView } from './views/SimulatorView';

type TabKey = 'overview' | 'data-quality' | 'audit' | 'eval' | 'simulator';

export function App() {
  const [tab, setTab] = useState<TabKey>('overview');
  const [apiHealthy, setApiHealthy] = useState<boolean | null>(null);
  const [overview, setOverview] = useState<OverviewReport | null>(null);
  const [dataQuality, setDataQuality] = useState<DataQualityResponse | null>(null);
  const [evalData, setEvalData] = useState<EvalResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [auditPreset, setAuditPreset] = useState<{ acao?: string; seguranca?: string; threadId?: string }>({});

  const loadAll = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    setError(null);
    try {
      const healthy = await fetchHealth(signal);
      setApiHealthy(healthy);
      if (!healthy) {
        throw new Error('API do agente indisponível em /healthz. Verifique se os containers estão ativos (make up).');
      }
      const [ov, dq, ev] = await Promise.all([
        fetchOverview(signal),
        fetchDataQuality(signal),
        fetchEval(signal),
      ]);
      setOverview(ov);
      setDataQuality(dq);
      setEvalData(ev);
    } catch (err: unknown) {
      if (err instanceof Error && err.name !== 'AbortError') {
        setError(err.message);
      }
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    const ctrl = new AbortController();
    void loadAll(ctrl.signal);
    return () => ctrl.abort();
  }, [loadAll]);

  const handleExportCurrent = () => {
    if (tab === 'overview' && overview) {
      downloadJSON('overview_finops_report.json', overview);
    } else if (tab === 'data-quality' && dataQuality?.report) {
      downloadJSON('data_quality_report.json', dataQuality.report);
    } else if (tab === 'eval' && evalData?.report) {
      downloadJSON('eval_report.json', evalData.report);
    } else if (overview) {
      downloadJSON('finance_agent_snapshot.json', { overview, dataQuality, eval: evalData });
    }
  };

  return (
    <div className="app-shell">
      <header className="topbar">
        <div className="topbar-inner">
          <div className="topbar-header">
            <div className="brand">
              <div className="brand-mark" aria-hidden="true">
                FA
              </div>
              <div>
                <h1 className="brand-title">Finance Agent — Relatórios Operacionais</h1>
                <p className="brand-subtitle">
                  Atendimento de Comprovantes · PostgreSQL 19 · Go 1.27 · Python 3.15 · React 19.3
                </p>
              </div>
            </div>

            <div className="topbar-actions">
              <span className="health-chip" id="api-health-status">
                <span
                  className={`health-dot ${apiHealthy === true ? 'ok' : apiHealthy === false ? 'err' : ''}`}
                />
                {apiHealthy === true
                  ? 'API conectada'
                  : apiHealthy === false
                    ? 'API offline'
                    : 'Conectando...'}
              </span>
              <button
                id="btn-export-json"
                type="button"
                className="btn"
                disabled={!overview && !dataQuality && !evalData}
                onClick={handleExportCurrent}
              >
                Exportar JSON
              </button>
              <button
                id="btn-refresh-reports"
                type="button"
                className="btn btn-primary"
                disabled={loading}
                onClick={() => void loadAll()}
              >
                {loading ? 'Atualizando...' : 'Atualizar'}
              </button>
            </div>
          </div>

          <nav className="nav-tabs" aria-label="Relatórios disponíveis">
            <button
              id="tab-overview"
              type="button"
              className={`nav-tab ${tab === 'overview' ? 'active' : ''}`}
              onClick={() => setTab('overview')}
            >
              Visão Geral &amp; FinOps
              {overview && <span className="tab-count">{fmtInt(overview.total_audited_events)}</span>}
            </button>
            <button
              id="tab-data-quality"
              type="button"
              className={`nav-tab ${tab === 'data-quality' ? 'active' : ''}`}
              onClick={() => setTab('data-quality')}
            >
              Qualidade de Dados
              {dataQuality?.snapshot && (
                <span className="tab-count">{fmtInt(dataQuality.snapshot.valid_receipts)}</span>
              )}
            </button>
            <button
              id="tab-audit"
              type="button"
              className={`nav-tab ${tab === 'audit' ? 'active' : ''}`}
              onClick={() => setTab('audit')}
            >
              Auditoria &amp; Segurança
              {overview && overview.unauthorized_attempts > 0 && (
                <span className="tab-count">{fmtInt(overview.unauthorized_attempts)}</span>
              )}
            </button>
            <button
              id="tab-eval"
              type="button"
              className={`nav-tab ${tab === 'eval' ? 'active' : ''}`}
              onClick={() => setTab('eval')}
            >
              Avaliação (Eval)
              {evalData?.available && evalData.report && (
                <span className="tab-count">{evalData.report.action_accuracy_pct}%</span>
              )}
            </button>
            <button
              id="tab-simulator"
              type="button"
              className={`nav-tab ${tab === 'simulator' ? 'active' : ''}`}
              onClick={() => setTab('simulator')}
            >
              Simulador Multi-Turno
            </button>
          </nav>
        </div>
      </header>

      <main className="main-content">
        {error && (
          <div className="alert-error" style={{ marginBottom: 16 }}>
            {error}
          </div>
        )}

        {loading && !overview && !dataQuality ? (
          <div className="loading-box">Carregando relatórios em tempo real...</div>
        ) : (
          <>
            {tab === 'overview' && (
              <OverviewView
                data={overview}
                onNavigateAudit={(preset) => {
                  setAuditPreset(preset ?? {});
                  setTab('audit');
                }}
              />
            )}
            {tab === 'data-quality' && <DataQualityView data={dataQuality} />}
            {tab === 'audit' && (
              <AuditView
                overview={overview}
                initialAcao={auditPreset.acao ?? ''}
                initialSeguranca={auditPreset.seguranca ?? ''}
                initialThreadId={auditPreset.threadId ?? ''}
              />
            )}
            {tab === 'eval' && <EvalView data={evalData} />}
            {tab === 'simulator' && (
              <SimulatorView
                onInspectThreadAudit={(tid) => {
                  setAuditPreset({ threadId: tid });
                  setTab('audit');
                }}
                onSessionActivity={() => {
                  void fetchOverview().then(setOverview).catch(() => {});
                }}
              />
            )}
          </>
        )}
      </main>
    </div>
  );
}

export default App;
