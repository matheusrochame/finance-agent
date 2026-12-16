import { BarBreakdown } from '../components/BarBreakdown';
import { DonutChart } from '../components/DonutChart';
import { EmptyState } from '../components/EmptyState';
import {
  BoltIcon,
  CheckTargetIcon,
  ClockIcon,
  LockIcon,
} from '../components/Icons';
import type { OverviewReport } from '../types/reports';
import {
  channelLabel,
  fmtInt,
  fmtMs,
  fmtPct,
  fmtUSD,
  securityLabel,
} from '../utils/format';
import { formatQualityLabel, formatRuleLabel } from '../utils/labels';

interface OverviewViewProps {
  data: OverviewReport | null;
  onNavigateAudit: (filter?: { acao?: string; seguranca?: string }) => void;
}

const QUALITY_ORDER = ['COMPLETA', 'AMBIGUA', 'INCOMPLETA'] as const;

export function OverviewView({ data, onNavigateAudit }: OverviewViewProps) {
  if (!data || data.total_audited_events === 0) {
    return (
      <EmptyState
        title="Nenhum atendimento registrado ainda"
        description="Assim que os pedidos forem processados pelo agente, os indicadores de atendimento, segurança e eficiência aparecerão aqui."
        hint="Aguardando processamento inicial dos atendimentos"
      />
    );
  }

  const total = data.total_audited_events;
  const enviar = data.by_action.enviar ?? 0;
  const pedir = data.by_action.pedir_informacao ?? 0;
  const escalar = data.by_action.escalar ?? 0;
  const fastPathPct = total > 0 ? (data.finops.fast_path_resolved / total) * 100 : 0;

  const decisionSlices = [
    {
      key: 'enviar',
      label: 'Enviar comprovante',
      description: 'Atendimentos autorizados e concluídos',
      value: enviar,
      color: 'var(--ok-bar)',
    },
    {
      key: 'pedir_informacao',
      label: 'Pedir informação',
      description: 'Falta data, valor ou confirmação',
      value: pedir,
      color: 'var(--warn-bar)',
    },
    {
      key: 'escalar',
      label: 'Escalar para financeiro',
      description: 'Sem permissão, não localizado ou preventivo',
      value: escalar,
      color: 'var(--danger-bar)',
    },
  ];

  const channelItems = Object.entries(data.by_channel)
    .sort((a, b) => b[1] - a[1])
    .map(([k, v]) => ({
      key: k,
      label: channelLabel(k),
      value: v,
      tone: 'info' as const,
      hint: k,
    }));

  const qualityItems = QUALITY_ORDER.map((code) => {
    const meta = formatQualityLabel(code);
    return {
      key: code,
      label: meta.description ? `${meta.label} — ${meta.description}` : meta.label,
      value: data.by_quality[code] ?? 0,
      tone: meta.tone ?? 'info',
      hint: code,
    };
  });

  const ruleItems = Object.entries(data.by_rule)
    .sort((a, b) => b[1] - a[1])
    .map(([code, count]) => {
      const meta = formatRuleLabel(code);
      return {
        key: code,
        label: meta.label,
        value: count,
        tone: meta.tone ?? 'info',
        hint: code,
      };
    });

  const securityItems = Object.entries(data.by_security_incident)
    .filter(([k]) => k !== 'NENHUMA')
    .sort((a, b) => b[1] - a[1])
    .map(([k, v]) => ({
      key: k,
      label: securityLabel(k),
      value: v,
      tone: 'danger' as const,
      hint: k,
    }));

  return (
    <div className="section-stack">
      <div className="kpi-grid">
        <div className="kpi-card">
          <div className="kpi-top">
            <span className="kpi-label">Atendimentos Auditados</span>
            <span className="kpi-icon-pill info">
              <CheckTargetIcon size={16} />
            </span>
          </div>
          <span className="kpi-value">{fmtInt(total)}</span>
          <span className="kpi-foot">
            Base com {fmtInt(data.database_snapshot.unique_protocols)} pagamentos únicos
          </span>
        </div>

        <div className="kpi-card">
          <div className="kpi-top">
            <span className="kpi-label">Envios Autorizados</span>
            <span className="kpi-icon-pill ok">
              <LockIcon size={16} />
            </span>
          </div>
          <span className="kpi-value ok">{fmtInt(enviar)}</span>
          <span className="kpi-foot">{fmtPct((enviar / total) * 100, 1)} do total atendido</span>
        </div>

        <div className="kpi-card">
          <div className="kpi-top">
            <span className="kpi-label">Tempo Típico de Resposta</span>
            <span className="kpi-icon-pill info">
              <ClockIcon size={16} />
            </span>
          </div>
          <span className="kpi-value">{fmtMs(data.performance_ms.p50)}</span>
          <span className="kpi-foot">
            95% respondidos até {fmtMs(data.performance_ms.p95)} · média {fmtMs(data.performance_ms.avg)}
          </span>
        </div>

        <div className="kpi-card">
          <div className="kpi-top">
            <span className="kpi-label">Custo com IA Generativa</span>
            <span className="kpi-icon-pill ok">
              <BoltIcon size={16} />
            </span>
          </div>
          <span className="kpi-value ok">{fmtUSD(data.finops.total_estimated_cost_usd, 4)}</span>
          <span className="kpi-foot">
            Triagem direta sem custo: {fmtPct(fastPathPct, 1)} ({fmtInt(data.finops.fast_path_resolved)})
          </span>
        </div>
      </div>

      <div className="bento-asymmetric">
        <section className="panel">
          <div className="panel-header">
            <div>
              <h2 className="panel-title">Decisões do Agente</h2>
              <span className="panel-subtitle">
                Clique em qualquer fatia ou item da legenda para ver os atendimentos correspondentes
              </span>
            </div>
          </div>
          <DonutChart
            slices={decisionSlices}
            centerLabel="Total de pedidos"
            onSliceClick={(acao) => onNavigateAudit({ acao })}
          />
        </section>

        <section className="panel">
          <div className="panel-header">
            <div>
              <h2 className="panel-title">Eficiência e Velocidade</h2>
              <span className="panel-subtitle">
                Combinação entre leitura automática determinística e modelo de linguagem
              </span>
            </div>
          </div>
          <div className="metric-tiles">
            <div className="metric-tile">
              <div className="metric-tile-label">Triagem direta (custo $0)</div>
              <div className="metric-tile-value">{fmtInt(data.finops.fast_path_resolved)}</div>
              <div className="metric-tile-foot">{fmtPct(fastPathPct, 1)} resolvidos localmente</div>
            </div>

            <div className="metric-tile">
              <div className="metric-tile-label">Chamadas ao modelo de IA</div>
              <div className="metric-tile-value">{fmtInt(data.finops.ai_invocations)}</div>
              <div className="metric-tile-foot">
                {fmtPct(data.finops.ai_invocation_rate_pct, 2)} ·{' '}
                {fmtInt(data.finops.total_input_tokens + data.finops.total_output_tokens)} tokens
              </div>
            </div>

            <div className="metric-tile">
              <div className="metric-tile-label">Latência de pico (99%)</div>
              <div className="metric-tile-value">{fmtMs(data.performance_ms.p99)}</div>
              <div className="metric-tile-foot">Mediana de {fmtMs(data.performance_ms.p50)}</div>
            </div>

            <div className="metric-tile">
              <div className="metric-tile-label">Projeção mensal (30 mil)</div>
              <div className="metric-tile-value">
                {fmtUSD(data.finops.projected_30k_monthly_usd, 4)}
              </div>
              <div className="metric-tile-foot">Estimativa proporcional de uso de IA</div>
            </div>
          </div>
        </section>
      </div>

      <div className="two-col-grid">
        <section className="panel">
          <div className="panel-header">
            <div>
              <h2 className="panel-title">Volume por Canal de Entrada</h2>
              <span className="panel-subtitle">Origem das solicitações recebidas pelo financeiro</span>
            </div>
          </div>
          <BarBreakdown items={channelItems} total={total} />
        </section>

        <section className="panel">
          <div className="panel-header">
            <div>
              <h2 className="panel-title">Clareza dos Pedidos Recebidos</h2>
              <span className="panel-subtitle">Nível de informação fornecida pelos solicitantes</span>
            </div>
          </div>
          <BarBreakdown items={qualityItems} total={total} />
        </section>
      </div>

      <div className="two-col-grid">
        <section className="panel">
          <div className="panel-header">
            <div>
              <h2 className="panel-title">Critérios Aplicados nas Decisões</h2>
              <span className="panel-subtitle">Motivos predominantes em cada atendimento</span>
            </div>
          </div>
          <BarBreakdown items={ruleItems} total={total} />
        </section>

        <section className="panel">
          <div className="panel-header">
            <div>
              <h2 className="panel-title">Bloqueios e Ocorrências de Segurança</h2>
              <span className="panel-subtitle">
                Solicitações barradas antes da confirmação ou envio de dados
              </span>
            </div>
            <button
              type="button"
              className="btn"
              onClick={() => onNavigateAudit({ seguranca: 'CC_OUTRA_AREA' })}
            >
              Ver na auditoria
            </button>
          </div>
          {securityItems.length > 0 ? (
            <BarBreakdown
              items={securityItems}
              total={data.unauthorized_attempts || total}
              onItemClick={(seguranca) => onNavigateAudit({ seguranca })}
            />
          ) : (
            <div className="panel-subtitle">Nenhuma tentativa de acesso indevido registrada.</div>
          )}
        </section>
      </div>
    </div>
  );
}
