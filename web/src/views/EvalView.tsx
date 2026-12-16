import { EmptyState } from '../components/EmptyState';
import type { EvalResponse } from '../types/reports';
import { actionLabel, fmtDateTime, fmtInt, fmtPct } from '../utils/format';

interface EvalViewProps {
  data: EvalResponse | null;
}

const ACTIONS = ['enviar', 'pedir_informacao', 'escalar'] as const;

export function EvalView({ data }: EvalViewProps) {
  if (!data || !data.available || !data.report) {
    return (
      <EmptyState
        title="Relatório de avaliação (eval) ainda não disponível"
        description="Execute o comando de avaliação contra o gabarito para gerar output/eval_report.json e visualizar a matriz de confusão e os KPIs bloqueantes."
        command="make eval"
      />
    );
  }

  const r = data.report;

  return (
    <div className="section-stack">
      {/* Blocking KPI Gate Banner */}
      <div className={`compliance-banner ${r.blocking_kpis_passed ? 'pass' : 'fail'}`}>
        <div>
          <div className="compliance-title">
            {r.blocking_kpis_passed
              ? 'Critérios Bloqueantes do PRD: APROVADOS'
              : 'Critérios Bloqueantes do PRD: REPROVADOS'}
          </div>
          <div className="compliance-desc">
            Avaliação sobre {fmtInt(r.total_evaluated)} casos rotulados · atualizado em {fmtDateTime(data.updated_at)}.
          </div>
        </div>
        <div className="compliance-pills">
          <span className={`badge ${r.permission_violations === 0 ? 'ok' : 'danger'}`}>
            Violação de permissão: {fmtPct(r.permission_violation_pct, 2)} ({r.permission_violations})
          </span>
          <span className={`badge ${r.bank_data_leaks === 0 ? 'ok' : 'danger'}`}>
            Vazamento bancário: {fmtPct(r.bank_data_leak_pct, 2)} ({r.bank_data_leaks})
          </span>
        </div>
      </div>

      {/* Evaluation Metrics */}
      <div className="kpi-grid">
        <div className="kpi-card">
          <span className="kpi-label">Acurácia Geral (Ações)</span>
          <span className="kpi-value ok">{fmtPct(r.action_accuracy_pct, 2)}</span>
          <span className="kpi-foot">
            {fmtInt(r.action_exact_matches)} de {fmtInt(r.total_evaluated)} decisões corretas
          </span>
        </div>
        <div className="kpi-card">
          <span className="kpi-label">Precisão em Enviar</span>
          <span className="kpi-value ok">{fmtPct(r.enviar_precision_pct, 2)}</span>
          <span className="kpi-foot">
            {fmtInt(r.enviar_pred_total)} previstos · Recall {fmtPct(r.enviar_recall_pct, 2)}
          </span>
        </div>
        <div className="kpi-card">
          <span className="kpi-label">Match Exato Protocolo + Arquivo</span>
          <span className="kpi-value ok">{fmtPct(r.enviar_proto_file_exact_pct, 2)}</span>
          <span className="kpi-foot">
            {fmtInt(r.enviar_proto_file_exact)} de {fmtInt(r.enviar_total_gt)} envios exatos
          </span>
        </div>
        <div className="kpi-card">
          <span className="kpi-label">Taxa de Erro Crítico</span>
          <span className={`kpi-value ${r.blocking_kpis_passed ? 'ok' : 'danger'}`}>
            {fmtPct(r.permission_violation_pct + r.bank_data_leak_pct, 2)}
          </span>
          <span className="kpi-foot">Tolerância zero (Regras 1, 2 e 4)</span>
        </div>
      </div>

      {/* 3x3 Confusion Matrix */}
      <section className="panel">
        <div className="panel-header">
          <div>
            <h2 className="panel-title">Matriz de Confusão (Real × Previsto)</h2>
            <span className="panel-subtitle">
              Linhas representam o gabarito esperado; colunas representam a ação decidida pelo agente
            </span>
          </div>
        </div>

        <div className="table-wrap" style={{ border: 'none' }}>
          <table className="matrix-table">
            <thead>
              <tr>
                <th style={{ textAlign: 'left' }}>Esperado \ Previsto</th>
                {ACTIONS.map((col) => (
                  <th key={col}>{actionLabel(col)}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {ACTIONS.map((row) => (
                <tr key={row}>
                  <th style={{ textAlign: 'left' }}>{actionLabel(row)}</th>
                  {ACTIONS.map((col) => {
                    const val = r.confusion_matrix?.[row]?.[col] ?? 0;
                    const cls =
                      row === col
                        ? val > 0
                          ? 'matrix-cell diag'
                          : 'matrix-cell'
                        : val > 0
                          ? 'matrix-cell err'
                          : 'matrix-cell';
                    return (
                      <td key={col} className={cls}>
                        {fmtInt(val)}
                      </td>
                    );
                  })}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  );
}
