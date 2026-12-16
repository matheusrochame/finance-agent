import { useState } from 'react';
import { fmtInt, fmtPct } from '../utils/format';

export interface DonutSlice {
  key: string;
  label: string;
  value: number;
  color: string;
  description?: string;
}

interface DonutChartProps {
  slices: DonutSlice[];
  centerLabel?: string;
  onSliceClick?: (key: string) => void;
}

const SVG_SIZE = 188;
const CENTER = SVG_SIZE / 2;
const RADIUS = 68;
const STROKE_WIDTH = 22;
const CIRCUMFERENCE = 2 * Math.PI * RADIUS;

export function DonutChart({
  slices,
  centerLabel = 'Atendimentos',
  onSliceClick,
}: DonutChartProps) {
  const [hoveredKey, setHoveredKey] = useState<string | null>(null);

  const total = slices.reduce((sum, s) => sum + s.value, 0);
  const activeSlice = slices.find((s) => s.key === hoveredKey) ?? null;

  let cumulativeLength = 0;
  const segments = slices.map((slice) => {
    const ratio = total > 0 ? slice.value / total : 0;
    const length = ratio * CIRCUMFERENCE;
    const offset = -cumulativeLength;
    cumulativeLength += length;
    return { ...slice, ratio, length, offset };
  });

  return (
    <div className="donut-layout">
      <div className="donut-svg-wrap">
        <svg
          width={SVG_SIZE}
          height={SVG_SIZE}
          viewBox={`0 0 ${SVG_SIZE} ${SVG_SIZE}`}
          role="img"
          aria-label="Distribuição de decisões"
        >
          <circle
            cx={CENTER}
            cy={CENTER}
            r={RADIUS}
            fill="none"
            stroke="var(--bg-subtle)"
            strokeWidth={STROKE_WIDTH}
          />
          <g transform={`rotate(-90 ${CENTER} ${CENTER})`}>
            {segments.map((seg) => {
              if (seg.value <= 0) return null;
              const isHovered = hoveredKey === seg.key;
              return (
                <circle
                  key={seg.key}
                  cx={CENTER}
                  cy={CENTER}
                  r={RADIUS}
                  fill="none"
                  stroke={seg.color}
                  strokeWidth={isHovered ? STROKE_WIDTH + 4 : STROKE_WIDTH}
                  strokeDasharray={`${Math.max(seg.length - 2, 0)} ${CIRCUMFERENCE}`}
                  strokeDashoffset={seg.offset}
                  strokeLinecap="butt"
                  className={onSliceClick ? 'donut-segment clickable' : 'donut-segment'}
                  opacity={hoveredKey && !isHovered ? 0.55 : 1}
                  onMouseEnter={() => setHoveredKey(seg.key)}
                  onMouseLeave={() => setHoveredKey(null)}
                  onClick={() => onSliceClick?.(seg.key)}
                />
              );
            })}
          </g>
        </svg>

        <div className="donut-center">
          <div className="donut-center-value">
            {activeSlice ? fmtPct((activeSlice.value / Math.max(total, 1)) * 100, 1) : fmtInt(total)}
          </div>
          <div className="donut-center-label">
            {activeSlice ? activeSlice.label : centerLabel}
          </div>
        </div>
      </div>

      <div className="donut-legend">
        {segments.map((seg) => {
          const isHovered = hoveredKey === seg.key;
          return (
            <button
              key={seg.key}
              type="button"
              className={`donut-legend-row ${isHovered ? 'active' : ''}`}
              onMouseEnter={() => setHoveredKey(seg.key)}
              onMouseLeave={() => setHoveredKey(null)}
              onClick={() => onSliceClick?.(seg.key)}
              disabled={!onSliceClick}
            >
              <span className="donut-legend-left">
                <span className="legend-swatch" style={{ background: seg.color }} />
                <span>
                  <span className="donut-legend-title">{seg.label}</span>
                  {seg.description && (
                    <span className="donut-legend-desc">{seg.description}</span>
                  )}
                </span>
              </span>
              <span className="donut-legend-right">
                <strong className="num">{fmtInt(seg.value)}</strong>
                <span className="donut-legend-pct">{fmtPct(seg.ratio * 100, 1)}</span>
              </span>
            </button>
          );
        })}
      </div>
    </div>
  );
}
