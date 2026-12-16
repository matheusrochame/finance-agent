import { fmtInt, fmtPct } from '../utils/format';

export interface BarItem {
  key: string;
  label: string;
  value: number;
  tone?: 'info' | 'ok' | 'warn' | 'danger';
}

interface BarBreakdownProps {
  items: BarItem[];
  total?: number;
  monoLabels?: boolean;
}

export function BarBreakdown({ items, total, monoLabels = false }: BarBreakdownProps) {
  const denom = total ?? items.reduce((acc, it) => acc + it.value, 0);
  const maxVal = Math.max(1, ...items.map((it) => it.value));

  if (items.length === 0) {
    return <div className="panel-subtitle">Sem registros para exibir.</div>;
  }

  return (
    <div className="bar-list">
      {items.map((item) => {
        const pct = denom > 0 ? (item.value / denom) * 100 : 0;
        const widthPct = (item.value / maxVal) * 100;
        return (
          <div className="bar-row" key={item.key}>
            <div className="bar-meta">
              <span className={monoLabels ? 'bar-label mono' : 'bar-label'} title={item.label}>
                {item.label}
              </span>
              <span className="bar-numbers">
                {fmtInt(item.value)} ({fmtPct(pct, 1)})
              </span>
            </div>
            <div className="bar-track">
              <div
                className={`bar-fill ${item.tone ?? 'info'}`}
                style={{ width: `${Math.max(widthPct, item.value > 0 ? 1.5 : 0)}%` }}
              />
            </div>
          </div>
        );
      })}
    </div>
  );
}
