import { EmptyState } from '../components/EmptyState';
import { CheckTargetIcon, LockIcon, ShieldIcon } from '../components/Icons';
import type { EvalResponse } from '../types/reports';
import { actionShortLabel, fmtDateTime, fmtInt, fmtPct } from '../utils/format';

interface EvalViewProps {
  data: EvalResponse | null;
}

const ACTIONS = ['enviar', 'pedir_informacao', 'escalar'] as const;

export function EvalView({ data }: EvalViewProps) {
  if (!data || !data.available || !data.report) {
    return (
      <EmptyState
        title="Relatório de avaliação ainda não disponível"
        description="Execute a avaliação comparativa contra a base de referência para conferir a acurácia das decisões, a matriz de confusão e o cumprimento das metas obrigatórias."
        hint="Aguardando execução da avaliação"
      />
    );
  }

  const r = data.report;

  return (
    <div className="section-stack">
      <div className={`compliance-banner ${r.blocking_kpis_passed ? 'pass' : 'fail'}`}>
        <div className="compliance-heading">
          <div className="compliance-icon">
            <ShieldIcon size={20} />
          </div>
          <div>
            <div className="compliance-title">
              {r.blocking_kpis_passed
                ? 'Metas Obrigatórias de Segurança e Política: Aprovadas'
                : 'Metas Obrigatórias de Segurança e Política: Atenção Requerida'}
            </div>
            <div className="compliance-desc">
              Avaliação realizada em {fmtInt(r.total_evaluated)} pedidos com gabarito oficial · atualizado em{' '}
              {fmtDateTime(data.updated_at)}
            </div>
          </div>
        </div>
        <div className="compliance-pills">
          <span className={`badge ${r.permission_violations === 0 ? 'ok' : 'danger'}`}>
            Violação de acesso: {fmtPct(r.permission_violation_pct, 2)} ({fmtInt(r.permission_violations)})
          </span>
          <span className={`badge ${r.bank_data_leaks === 0 ? 'ok' : 'danger'}`}>
            Exposição bancária: {fmtPct(r.bank_data_leak_pct, 2)} ({fmtInt(r.bank_data_leaks)})
          </span>
        </div>
      </div>

      <div className="kpi-grid">
        <div className="kpi-card">
          <div className="kpi-top">
            <span className="kpi-label">Acurácia Geral das Decisões</span>
            <span className="kpi-icon-pill ok">
              <CheckTargetIcon size={16} />
            </span>
          </div>
          <span className="kpi-value ok">{fmtPct(r.action_accuracy_pct, 2)}</span>
          <span className="kpi-foot">
            {fmtInt(r.action_exact_matches)} de {fmtInt(r.total_evaluated)} decisões corretas
          </span>
        </div>

        <div className="kpi-card">
          <div className="kpi-top">
            <span className="kpi-label">Assertividade nos Envios</span>
            <span className="kpi-icon-pill ok">
              <CheckTargetIcon size={16} />
            </span>
          </div>
          <span className="kpi-value ok">{fmtPct(r.enviar_precision_pct, 2)}</span>
          <span className="kpi-foot">
            {fmtInt(r.enviar_pred_total)} envios realizados · cobertura de {fmtPct(r.enviar_recall_pct, 2)}
          </span>
        </div>

        <div className="kpi-card">
          <div className="kpi-top">
            <span className="kpi-label">Comprovante Exato Localizado</span>
            <span className="kpi-icon-pill ok">
              <CheckTargetIcon size={16} />
            </span>
          </div>
          <span className="kpi-value ok">{fmtPct(r.enviar_proto_file_exact_pct, 2)}</span>
          <span className="kpi-foot">
            {fmtInt(r.enviar_proto_file_exact)} de {fmtInt(r.enviar_total_gt)} com protocolo e arquivo exatos
          </span>
        </div>

        <div className="kpi-card">
          <div className="kpi-top">
            <span className="kpi-label">Erros Críticos de Segurança</span>
            <span className={`kpi-icon-pill ${r.blocking_kpis_passed ? 'ok' : 'danger'}`}>
              <LockIcon size={16} />
            </span>
          </div>
          <span className={`kpi-value ${r.blocking_kpis_passed ? 'ok' : 'danger'}`}>
            {fmtPct(r.permission_violation_pct + r.bank_data_leak_pct, 2)}
          </span>
          <span className="kpi-foot">Meta obrigatória: tolerância zero</span>
        </div>
      </div>

      <section className="panel">
        <div className="panel-header">
          <div>
            <h2 className="panel-title">Comparativo: Esperado × Decisão do Agente</h2>
            <span className="panel-subtitle">
              Linhas mostram a ação esperada no gabarito; colunas mostram a decisão tomada pelo agente
            </span>
          </div>
        </div>

        <div className="table-wrap" style={{ border: 'none' }}>
          <table className="matrix-table">
            <thead>
              <tr>
                <th style={{ textAlign: 'left' }}>Esperado \ Decidido</th>
                {ACTIONS.map((col) => (
                  <th key={col}>{actionShortLabel(col)}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {ACTIONS.map((row) => {
                const rowTotal = ACTIONS.reduce(
                  (acc, col) => acc + (r.confusion_matrix?.[row]?.[col] ?? 0),
                  0,
                );
                return (
                  <tr key={row}>
                    <th style={{ textAlign: 'left' }}>{actionShortLabel(row)}</th>
                    {ACTIONS.map((col) => {
                      const val = r.confusion_matrix?.[row]?.[col] ?? 0;
                      const pct = rowTotal > 0 ? (val / rowTotal) * 100 : 0;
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
                          <span className="matrix-cell-val">{fmtInt(val)}</span>
                          <span className="matrix-cell-pct">{fmtPct(pct, 1)}</span>
                        </td>
                      );
                    })}
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  );
}
