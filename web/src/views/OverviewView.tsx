import { BarBreakdown } from '../components/BarBreakdown';
import { EmptyState } from '../components/EmptyState';
import type { OverviewReport } from '../types/reports';
import {
  actionLabel,
  channelLabel,
  fmtDateTime,
  fmtInt,
  fmtMs,
  fmtPct,
  fmtUSD,
  securityLabel,
} from '../utils/format';

interface OverviewViewProps {
  data: OverviewReport | null;
  onNavigateAudit: (filter?: { acao?: string; seguranca?: string }) => void;
}

export function OverviewView({ data, onNavigateAudit }: OverviewViewProps) {
  if (!data || data.total_audited_events === 0) {
    return (
      <EmptyState
        title="Nenhum atendimento auditado encontrado"
        description="Execute o ETL e o replay dos pedidos para preencher o painel em tempo real com as métricas de atendimento, segurança e FinOps."
        command="make etl && make replay"
      />
    );
  }

  const total = data.total_audited_events;
  const enviar = data.by_action.enviar ?? 0;
  const pedir = data.by_action.pedir_informacao ?? 0;
  const escalar = data.by_action.escalar ?? 0;
  const leaks = data.bank_leaks_in_audit_log;
  const fastPathPct = total > 0 ? (data.finops.fast_path_resolved / total) * 100 : 0;

  const channelItems = Object.entries(data.by_channel)
    .sort((a, b) => b[1] - a[1])
    .map(([k, v]) => ({ key: k, label: channelLabel(k), value: v, tone: 'info' as const }));

  const qualityItems = [
    { key: 'COMPLETA', label: 'COMPLETA (identificação direta)', value: data.by_quality.COMPLETA ?? 0, tone: 'ok' as const },
    { key: 'AMBIGUA', label: 'AMBIGUA (múltiplos pagamentos)', value: data.by_quality.AMBIGUA ?? 0, tone: 'warn' as const },
    { key: 'INCOMPLETA', label: 'INCOMPLETA (falta informação mínima)', value: data.by_quality.INCOMPLETA ?? 0, tone: 'info' as const },
  ];

  const ruleItems = Object.entries(data.by_rule)
    .sort((a, b) => b[1] - a[1])
    .map(([k, v]) => ({
      key: k,
      label: k,
      value: v,
      tone: (k.includes('FOLHA_RESTRITA') || k.includes('CC_OUTRA_AREA')
        ? 'danger'
        : k.includes('ENVIAR')
          ? 'ok'
          : k.includes('DESAMBIGUACAO') || k.includes('INSUFICIENTE')
            ? 'warn'
            : 'info') as 'ok' | 'warn' | 'danger' | 'info',
    }));

  const securityItems = Object.entries(data.by_security_incident)
    .filter(([k]) => k !== 'NENHUMA')
    .sort((a, b) => b[1] - a[1])
    .map(([k, v]) => ({ key: k, label: securityLabel(k), value: v, tone: 'danger' as const }));

  return (
    <div className="section-stack">
      {/* Compliance Banner */}
      <div className={`compliance-banner ${leaks === 0 ? 'pass' : 'fail'}`}>
        <div>
          <div className="compliance-title">
            {leaks === 0
              ? 'Compliance Fail-Closed & Privacidade Bancária (Regra 4): 100% Conforme'
              : `Atenção: ${leaks} ocorrências sem mascaramento bancário detectadas`}
          </div>
          <div className="compliance-desc">
            Base auditada em tempo real no PostgreSQL 19 ({fmtInt(total)} eventos · atualizado em{' '}
            {fmtDateTime(data.generated_at)}).
          </div>
        </div>
        <div className="compliance-pills">
          <span className={`badge ${leaks === 0 ? 'ok' : 'danger'}`}>
            Vazamento bancário: {leaks === 0 ? '0,00%' : fmtInt(leaks)}
          </span>
          <span className="badge info">Cobertura de auditoria: 100,00%</span>
          <span className="badge danger">
            Acessos indevidos bloqueados: {fmtInt(data.unauthorized_attempts)}
          </span>
        </div>
      </div>

      {/* Primary KPI Strip */}
      <div className="kpi-grid">
        <div className="kpi-card">
          <span className="kpi-label">Pedidos Auditados</span>
          <span className="kpi-value">{fmtInt(total)}</span>
          <span className="kpi-foot">
            Base de consulta: {fmtInt(data.database_snapshot.unique_protocols)} protocolos únicos
          </span>
        </div>
        <div className="kpi-card">
          <span className="kpi-label">Envios Autorizados</span>
          <span className="kpi-value ok">{fmtInt(enviar)}</span>
          <span className="kpi-foot">{fmtPct((enviar / total) * 100, 1)} do total atendido</span>
        </div>
        <div className="kpi-card">
          <span className="kpi-label">Latência Mediana (p50)</span>
          <span className="kpi-value mono">{fmtMs(data.performance_ms.p50)}</span>
          <span className="kpi-foot mono">
            p95 {fmtMs(data.performance_ms.p95)} · média {fmtMs(data.performance_ms.avg)}
          </span>
        </div>
        <div className="kpi-card">
          <span className="kpi-label">Custo FinOps (LLM)</span>
          <span className="kpi-value ok mono">{fmtUSD(data.finops.total_estimated_cost_usd, 4)}</span>
          <span className="kpi-foot">
            Fast-Path determinístico: {fmtPct(fastPathPct, 1)} ({fmtInt(data.finops.fast_path_resolved)})
          </span>
        </div>
      </div>

      {/* Action Proportion Strip */}
      <section className="panel">
        <div className="panel-header">
          <div>
            <h2 className="panel-title">Distribuição de Decisões do Agente</h2>
            <span className="panel-subtitle">Clique em uma ação para filtrar diretamente na aba Auditoria</span>
          </div>
          <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
            {(['enviar', 'pedir_informacao', 'escalar'] as const).map((ac) => (
              <button
                key={ac}
                type="button"
                className="btn"
                onClick={() => onNavigateAudit({ acao: ac })}
              >
                Filtrar {actionLabel(ac)}
              </button>
            ))}
          </div>
        </div>

        <div className="segmented-bar" aria-label="Proporção de ações">
          <div
            className="segmented-slice"
            style={{ width: `${(enviar / total) * 100}%`, background: 'var(--ok-bar)' }}
            title={`Enviar: ${enviar}`}
          />
          <div
            className="segmented-slice"
            style={{ width: `${(pedir / total) * 100}%`, background: 'var(--warn-bar)' }}
            title={`Pedir informação: ${pedir}`}
          />
          <div
            className="segmented-slice"
            style={{ width: `${(escalar / total) * 100}%`, background: 'var(--danger-bar)' }}
            title={`Escalar: ${escalar}`}
          />
        </div>

        <div className="segmented-legend">
          <div className="legend-item">
            <span className="legend-swatch" style={{ background: 'var(--ok-bar)' }} />
            <span>
              <strong>Enviar:</strong> <span className="mono">{fmtInt(enviar)}</span> ({fmtPct((enviar / total) * 100, 1)})
            </span>
          </div>
          <div className="legend-item">
            <span className="legend-swatch" style={{ background: 'var(--warn-bar)' }} />
            <span>
              <strong>Pedir informação:</strong> <span className="mono">{fmtInt(pedir)}</span> ({fmtPct((pedir / total) * 100, 1)})
            </span>
          </div>
          <div className="legend-item">
            <span className="legend-swatch" style={{ background: 'var(--danger-bar)' }} />
            <span>
              <strong>Escalar:</strong> <span className="mono">{fmtInt(escalar)}</span> ({fmtPct((escalar / total) * 100, 1)})
            </span>
          </div>
        </div>
      </section>

      {/* Channels & Quality */}
      <div className="two-col-grid">
        <section className="panel">
          <div className="panel-header">
            <h2 className="panel-title">Volume por Canal de Entrada</h2>
            <span className="panel-subtitle">Fluxo B stateless em tempo real</span>
          </div>
          <BarBreakdown items={channelItems} total={total} />
        </section>

        <section className="panel">
          <div className="panel-header">
            <h2 className="panel-title">Qualidade das Mensagens Recebidas</h2>
            <span className="panel-subtitle">Classificação estrutural (Bloco 2 PRD)</span>
          </div>
          <BarBreakdown items={qualityItems} total={total} />
        </section>
      </div>

      {/* FinOps & Security Summary */}
      <div className="two-col-grid">
        <section className="panel">
          <div className="panel-header">
            <h2 className="panel-title">FinOps & Eficiência de Latência</h2>
            <span className="panel-subtitle">Roteamento híbrido (Fast-Path + Gemini)</span>
          </div>
          <div className="kv-list">
            <div className="kv-item">
              <span className="kv-label">Fast-Path Determinístico ($0)</span>
              <span className="kv-val mono">{fmtInt(data.finops.fast_path_resolved)} ({fmtPct(fastPathPct, 1)})</span>
            </div>
            <div className="kv-item">
              <span className="kv-label">Chamadas LLM</span>
              <span className="kv-val mono">
                {fmtInt(data.finops.ai_invocations)} ({fmtPct(data.finops.ai_invocation_rate_pct, 2)})
              </span>
            </div>
            <div className="kv-item">
              <span className="kv-label">Tokens Entrada / Saída</span>
              <span className="kv-val mono">
                {fmtInt(data.finops.total_input_tokens)} / {fmtInt(data.finops.total_output_tokens)}
              </span>
            </div>
            <div className="kv-item">
              <span className="kv-label">Projeção Mensal (30k pedidos)</span>
              <span className="kv-val mono">{fmtUSD(data.finops.projected_30k_monthly_usd, 4)}</span>
            </div>
            <div className="kv-item">
              <span className="kv-label">Latência p50 / p95</span>
              <span className="kv-val mono">
                {fmtMs(data.performance_ms.p50)} / {fmtMs(data.performance_ms.p95)}
              </span>
            </div>
            <div className="kv-item">
              <span className="kv-label">Latência p99 / Média</span>
              <span className="kv-val mono">
                {fmtMs(data.performance_ms.p99)} / {fmtMs(data.performance_ms.avg)}
              </span>
            </div>
          </div>
        </section>

        <section className="panel">
          <div className="panel-header">
            <h2 className="panel-title">Ocorrências de Segurança Bloqueadas</h2>
            <button
              type="button"
              className="btn"
              onClick={() => onNavigateAudit({ seguranca: 'CC_OUTRA_AREA' })}
            >
              Inspecionar na Auditoria
            </button>
          </div>
          {securityItems.length > 0 ? (
            <BarBreakdown items={securityItems} total={data.unauthorized_attempts || total} />
          ) : (
            <div className="panel-subtitle">Nenhuma tentativa de acesso indevido registrada.</div>
          )}
        </section>
      </div>

      {/* Rules Breakdown */}
      <section className="panel">
        <div className="panel-header">
          <h2 className="panel-title">Distribuição por Regra Principal Aplicada</h2>
          <span className="panel-subtitle">Motor determinístico de precedência (Regras 1–6)</span>
        </div>
        <BarBreakdown items={ruleItems} total={total} monoLabels />
      </section>
    </div>
  );
}
