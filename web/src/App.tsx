import { useCallback, useEffect, useState } from 'react';
import {
  downloadJSON,
  fetchDataQuality,
  fetchEval,
  fetchHealth,
  fetchOverview,
} from './api/client';
import {
  CheckTargetIcon,
  CloseIcon,
  DashboardIcon,
  DatabaseIcon,
  DownloadIcon,
  InboxIcon,
  MenuIcon,
  PanelLeftIcon,
  RefreshIcon,
  ShieldIcon,
} from './components/Icons';
import type {
  DataQualityResponse,
  EvalResponse,
  OverviewReport,
} from './types/reports';
import { fmtDateTime, fmtInt } from './utils/format';
import { AuditView } from './views/AuditView';
import { DataQualityView } from './views/DataQualityView';
import { EscalatedView } from './views/EscalatedView';
import { EvalView } from './views/EvalView';
import { OverviewView } from './views/OverviewView';

type TabKey = 'escalated' | 'overview' | 'data-quality' | 'audit' | 'eval';

interface NavMeta {
  key: TabKey;
  label: string;
  subtitle: string;
}

interface NavSection {
  id: string;
  title: string;
  items: NavMeta[];
}

const NAV_SECTIONS: NavSection[] = [
  {
    id: 'daily',
    title: 'Dia-a-dia',
    items: [
      {
        key: 'escalated',
        label: 'Atendimentos Escalados',
        subtitle: 'Fila de solicitações encaminhadas para verificação do time financeiro',
      },
    ],
  },
  {
    id: 'reports',
    title: 'Relatórios',
    items: [
      {
        key: 'overview',
        label: 'Visão Geral',
        subtitle: 'Indicadores de atendimento, velocidade e eficiência',
      },
      {
        key: 'data-quality',
        label: 'Qualidade de Dados',
        subtitle: 'Higienização dos arquivos e registros em quarentena',
      },
      {
        key: 'audit',
        label: 'Auditoria & Segurança',
        subtitle: 'Histórico completo de decisões e bloqueios de acesso',
      },
      {
        key: 'eval',
        label: 'Avaliação de Qualidade',
        subtitle: 'Acurácia frente ao gabarito e metas obrigatórias',
      },
    ],
  },
];

const ALL_NAV_ITEMS: NavMeta[] = NAV_SECTIONS.flatMap((section) => section.items);

export function App() {
  const [tab, setTab] = useState<TabKey>('overview');
  const [mobileNavOpen, setMobileNavOpen] = useState(false);
  const [sidebarCollapsed, setSidebarCollapsed] = useState(false);
  const [apiHealthy, setApiHealthy] = useState<boolean | null>(null);
  const [overview, setOverview] = useState<OverviewReport | null>(null);
  const [dataQuality, setDataQuality] = useState<DataQualityResponse | null>(null);
  const [evalData, setEvalData] = useState<EvalResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [auditPreset, setAuditPreset] = useState<{ acao?: string; seguranca?: string }>({});

  const loadAll = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    setError(null);
    try {
      const healthy = await fetchHealth(signal);
      setApiHealthy(healthy);
      if (!healthy) {
        throw new Error('Serviço de atendimento indisponível no momento. Verifique se a aplicação está ativa.');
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
      downloadJSON('visao_geral_atendimento.json', overview);
      return;
    }
    if (tab === 'data-quality' && dataQuality?.report) {
      downloadJSON('qualidade_dados.json', dataQuality.report);
      return;
    }
    if (tab === 'eval' && evalData?.report) {
      downloadJSON('avaliacao_qualidade.json', evalData.report);
      return;
    }
    if (tab === 'escalated' && overview) {
      downloadJSON('resumo_escalados.json', {
        generated_at: overview.generated_at,
        total_escalados: overview.by_action.escalar ?? 0,
        por_ocorrencia: overview.by_security_incident,
        por_regra: overview.by_rule,
      });
      return;
    }
    if (overview) {
      downloadJSON('painel_finance_agent.json', { overview, dataQuality, eval: evalData });
    }
  };

  const handleSelectTab = (next: TabKey) => {
    setTab(next);
    setMobileNavOpen(false);
  };

  const activeNav = ALL_NAV_ITEMS.find((item) => item.key === tab) ?? ALL_NAV_ITEMS[0];

  const renderNavIcon = (key: TabKey) => {
    switch (key) {
      case 'escalated':
        return <InboxIcon />;
      case 'overview':
        return <DashboardIcon />;
      case 'data-quality':
        return <DatabaseIcon />;
      case 'audit':
        return <ShieldIcon />;
      case 'eval':
        return <CheckTargetIcon />;
    }
  };

  const renderNavBadge = (key: TabKey): string | null => {
    if (key === 'escalated' && overview) {
      const totalEscalated = overview.by_action.escalar ?? 0;
      return totalEscalated > 0 ? fmtInt(totalEscalated) : null;
    }
    if (key === 'overview' && overview) {
      return fmtInt(overview.total_audited_events);
    }
    if (key === 'data-quality' && dataQuality?.snapshot) {
      return fmtInt(dataQuality.snapshot.valid_receipts);
    }
    if (key === 'audit' && overview && overview.unauthorized_attempts > 0) {
      return fmtInt(overview.unauthorized_attempts);
    }
    if (key === 'eval' && evalData?.available && evalData.report) {
      return `${evalData.report.action_accuracy_pct}%`;
    }
    return null;
  };

  return (
    <div className="layout-root">
      {mobileNavOpen && (
        <div
          className="sidebar-backdrop"
          onClick={() => setMobileNavOpen(false)}
          aria-hidden="true"
        />
      )}

      <aside
        className={`sidebar ${mobileNavOpen ? 'open' : ''} ${sidebarCollapsed ? 'collapsed' : ''}`}
        aria-label="Navegação principal"
      >
        <div className="sidebar-brand">
          <div
            className="brand-mark"
            aria-hidden="true"
            title={sidebarCollapsed ? 'Finance Agent' : undefined}
          >
            FA
          </div>
          <div className="brand-copy">
            <span className="brand-name">Finance Agent</span>
            <span className="brand-tagline">Central de Comprovantes</span>
          </div>
          <button
            id="btn-toggle-sidebar"
            type="button"
            className="btn-icon sidebar-collapse-btn"
            aria-label={sidebarCollapsed ? 'Expandir barra lateral' : 'Recolher barra lateral'}
            title={sidebarCollapsed ? 'Expandir barra lateral' : 'Recolher barra lateral'}
            onClick={() => setSidebarCollapsed((prev) => !prev)}
          >
            <PanelLeftIcon size={16} />
          </button>
          <button
            type="button"
            className="btn-icon sidebar-close"
            aria-label="Fechar menu"
            onClick={() => setMobileNavOpen(false)}
          >
            <CloseIcon />
          </button>
        </div>

        <div className="sidebar-sections">
          {NAV_SECTIONS.map((section, idx) => (
            <div
              key={section.id}
              className={`sidebar-group ${idx > 0 ? 'has-divider' : ''}`}
            >
              <div className="sidebar-section-label">{section.title}</div>
              <nav className="sidebar-nav" aria-label={section.title}>
                {section.items.map((item) => {
                  const badge = renderNavBadge(item.key);
                  const active = tab === item.key;
                  return (
                    <button
                      key={item.key}
                      id={`tab-${item.key}`}
                      type="button"
                      className={`sidebar-link ${active ? 'active' : ''}`}
                      title={sidebarCollapsed ? item.label : undefined}
                      onClick={() => handleSelectTab(item.key)}
                    >
                      <span className="sidebar-link-main">
                        <span className="sidebar-link-icon">{renderNavIcon(item.key)}</span>
                        <span className="sidebar-link-label">{item.label}</span>
                      </span>
                      {badge && (
                        <span
                          className={`sidebar-badge ${item.key === 'escalated' ? 'danger' : ''}`}
                        >
                          {badge}
                        </span>
                      )}
                    </button>
                  );
                })}
              </nav>
            </div>
          ))}
        </div>

        <div className="sidebar-footer">
          <div
            className="status-card"
            title={
              apiHealthy === true
                ? 'Serviço operacional'
                : apiHealthy === false
                  ? 'Serviço indisponível'
                  : 'Verificando status...'
            }
          >
            <div className="status-row">
              <span
                className={`health-dot ${apiHealthy === true ? 'ok' : apiHealthy === false ? 'err' : ''}`}
              />
              <span className="status-title">
                {apiHealthy === true
                  ? 'Serviço operacional'
                  : apiHealthy === false
                    ? 'Serviço indisponível'
                    : 'Verificando status...'}
              </span>
            </div>
            {overview?.generated_at && (
              <div className="status-meta">Atualizado em {fmtDateTime(overview.generated_at)}</div>
            )}
          </div>
        </div>
      </aside>

      <div className="workspace">
        <header className="page-header">
          <div className="page-header-left">
            <button
              type="button"
              className="btn-icon mobile-menu-btn"
              aria-label="Abrir menu"
              onClick={() => setMobileNavOpen(true)}
            >
              <MenuIcon />
            </button>
            <div>
              <h1 className="page-title">{activeNav.label}</h1>
              <p className="page-subtitle">{activeNav.subtitle}</p>
            </div>
          </div>

          <div className="page-header-actions">
            <button
              id="btn-export-json"
              type="button"
              className="btn"
              disabled={!overview && !dataQuality && !evalData}
              onClick={handleExportCurrent}
            >
              <DownloadIcon size={15} />
              <span>Exportar dados</span>
            </button>
            <button
              id="btn-refresh-reports"
              type="button"
              className="btn btn-primary"
              disabled={loading}
              onClick={() => void loadAll()}
            >
              <RefreshIcon size={15} className={loading ? 'spin' : undefined} />
              <span>{loading ? 'Atualizando...' : 'Atualizar'}</span>
            </button>
          </div>
        </header>

        <main className="main-content">
          {error && (
            <div className="alert-error" role="alert">
              {error}
            </div>
          )}

          {loading && !overview && !dataQuality ? (
            <div className="loading-card">
              <div className="loading-spinner" aria-hidden="true" />
              <span>Carregando relatórios do atendimento...</span>
            </div>
          ) : (
            <>
              {tab === 'escalated' && <EscalatedView overview={overview} />}
              {tab === 'overview' && (
                <OverviewView
                  data={overview}
                  onNavigateAudit={(preset) => {
                    if (preset?.acao === 'escalar' && !preset.seguranca) {
                      setTab('escalated');
                      return;
                    }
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
                />
              )}
              {tab === 'eval' && <EvalView data={evalData} />}
            </>
          )}
        </main>
      </div>
    </div>
  );
}

export default App;
