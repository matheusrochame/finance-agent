import { fmtInt, fmtPct } from '../utils/format';
import type { SemanticTone } from '../utils/labels';

export interface BarItem {
  key: string;
  label: string;
  value: number;
  tone?: SemanticTone;
  hint?: string;
}

interface BarBreakdownProps {
  items: BarItem[];
  total?: number;
  onItemClick?: (key: string) => void;
}

export function BarBreakdown({ items, total, onItemClick }: BarBreakdownProps) {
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
        const interactive = Boolean(onItemClick);
        return (
          <div
            className={`bar-row ${interactive ? 'interactive' : ''}`}
            key={item.key}
            title={item.hint}
            onClick={interactive ? () => onItemClick?.(item.key) : undefined}
            role={interactive ? 'button' : undefined}
            tabIndex={interactive ? 0 : undefined}
            onKeyDown={
              interactive
                ? (e) => {
                    if (e.key === 'Enter' || e.key === ' ') {
                      e.preventDefault();
                      onItemClick?.(item.key);
                    }
                  }
                : undefined
            }
          >
            <div className="bar-meta">
              <span className="bar-label">{item.label}</span>
              <span className="bar-numbers">
                {fmtInt(item.value)} <span className="bar-pct">({fmtPct(pct, 1)})</span>
              </span>
            </div>
            <div className="bar-track">
              <div
                className={`bar-fill ${item.tone ?? 'info'}`}
                style={{ width: `${Math.max(widthPct, item.value > 0 ? 1.8 : 0)}%` }}
              />
            </div>
          </div>
        );
      })}
    </div>
  );
}
