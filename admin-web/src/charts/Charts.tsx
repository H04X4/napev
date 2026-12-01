import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { IconArrowDown, IconArrowUp } from "../components/Icons";
import { delta, formatCompact, formatPct } from "../lib/format";

/* ---------------------------------------------------------------------------
   Hand-rolled SVG charts following the data-viz rules: thin marks, hairline grid,
   one axis, a legend for 2+ series, hover readouts, and a table twin for every chart.
--------------------------------------------------------------------------- */

export interface Series {
  key: string;
  label: string;
  color: string; // CSS var reference, e.g. var(--series-1)
}

function useWidth<T extends HTMLElement>() {
  const ref = useRef<T>(null);
  const [width, setWidth] = useState(600);
  useLayoutEffect(() => {
    if (!ref.current) return;
    const ro = new ResizeObserver(([entry]) => setWidth(Math.max(240, Math.floor(entry.contentRect.width))));
    ro.observe(ref.current);
    return () => ro.disconnect();
  }, []);
  return [ref, width] as const;
}

function niceTicks(max: number, count = 4): number[] {
  if (max <= 0) return [0, 1];
  const raw = max / count;
  const mag = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 2.5, 5, 10].map((m) => m * mag).find((s) => s >= raw) ?? raw;
  const top = Math.ceil(max / step) * step;
  const ticks: number[] = [];
  for (let v = 0; v <= top + step / 2; v += step) ticks.push(Math.round(v * 100) / 100);
  return ticks;
}

/* ---------- Card with chart/table switch ---------- */

export function ChartCard({
  title,
  subtitle,
  legend,
  table,
  children,
  loading,
}: {
  title: string;
  subtitle?: string;
  legend?: Series[];
  table: { columns: string[]; rows: (string | number)[][] };
  children: ReactNode;
  loading?: boolean;
}) {
  const [view, setView] = useState<"chart" | "table">("chart");
  return (
    <section className={`card ${loading ? "loading" : ""}`} aria-busy={loading}>
      <div className="card-head">
        <div>
          <h2 className="card-title">{title}</h2>
          {subtitle && <div className="card-sub">{subtitle}</div>}
        </div>
        <div className="segmented" role="group" aria-label={`${title}: вид`}>
          <button type="button" aria-pressed={view === "chart"} onClick={() => setView("chart")}>
            График
          </button>
          <button type="button" aria-pressed={view === "table"} onClick={() => setView("table")}>
            Таблица
          </button>
        </div>
      </div>
      {legend && legend.length > 1 && view === "chart" && (
        <div className="legend">
          {legend.map((s) => (
            <span key={s.key} className="legend-item">
              <span className="legend-swatch" style={{ background: s.color }} />
              {s.label}
            </span>
          ))}
        </div>
      )}
      {view === "chart" ? (
        children
      ) : (
        <div className="table-wrap" style={{ maxHeight: 320, overflowY: "auto" }}>
          <table className="data">
            <thead>
              <tr>
                {table.columns.map((c, i) => (
                  <th key={c} className={i > 0 ? "num" : undefined}>
                    {c}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {table.rows.map((row, r) => (
                <tr key={r}>
                  {row.map((cell, i) => (
                    <td key={i} className={i > 0 ? "num" : undefined}>
                      {cell}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

/* ---------- Stat tile ---------- */

export function StatTile({
  label,
  value,
  current,
  previous,
  upIsGood = true,
  hint,
}: {
  label: string;
  value: string;
  current: number;
  previous: number;
  upIsGood?: boolean;
  hint?: string;
}) {
  const d = delta(current, previous);
  const good = d === null ? null : d === 0 ? null : (d > 0) === upIsGood;
  return (
    <div className="card stat">
      <div className="stat-label">{label}</div>
      <div className="stat-value">{value}</div>
      <div className="stat-foot">
        {d === null ? (
          <span className="muted">{hint ?? "нет данных за прошлый период"}</span>
        ) : (
          <span className={`delta ${good === null ? "" : good ? "delta-good" : "delta-bad"}`}>
            {d > 0 ? <IconArrowUp /> : d < 0 ? <IconArrowDown /> : null}
            {d > 0 ? "+" : ""}
            {formatPct(d)}
            <span className="muted"> к прошлому периоду</span>
          </span>
        )}
      </div>
    </div>
  );
}

/* ---------- Column chart (optionally stacked) ---------- */

export function ColumnChart({
  labels,
  series,
  values,
  height = 220,
  format = formatCompact,
  ariaLabel,
}: {
  labels: string[];
  series: Series[];
  values: number[][]; // values[seriesIndex][pointIndex]
  height?: number;
  format?: (n: number) => string;
  ariaLabel: string;
}) {
  const [ref, width] = useWidth<HTMLDivElement>();
  const [hover, setHover] = useState<number | null>(null);
  const pad = { top: 12, right: 8, bottom: 26, left: 44 };
  const plotW = width - pad.left - pad.right;
  const plotH = height - pad.top - pad.bottom;

  const totals = labels.map((_, i) => values.reduce((sum, s) => sum + (s[i] ?? 0), 0));
  const ticks = niceTicks(Math.max(...totals, 1));
  const yMax = ticks[ticks.length - 1];
  const band = plotW / Math.max(labels.length, 1);
  const barW = Math.max(2, Math.min(24, band - 2));
  const y = (v: number) => pad.top + plotH - (v / yMax) * plotH;
  const labelEvery = Math.ceil(labels.length / Math.max(1, Math.floor(plotW / 64)));

  return (
    <div ref={ref} className="chart" onPointerLeave={() => setHover(null)}>
      <svg width={width} height={height} role="img" aria-label={ariaLabel}>
        {ticks.map((t) => (
          <g key={t}>
            <line x1={pad.left} x2={width - pad.right} y1={y(t)} y2={y(t)} className={t === 0 ? "axis" : "gridline"} />
            <text x={pad.left - 8} y={y(t)} className="tick" textAnchor="end" dominantBaseline="middle">
              {format(t)}
            </text>
          </g>
        ))}
        {labels.map((label, i) => {
          const cx = pad.left + band * i + band / 2;
          let acc = 0;
          const top = series.length - 1 - [...values].reverse().findIndex((s) => (s[i] ?? 0) > 0);
          return (
            <g key={label} opacity={hover === null || hover === i ? 1 : 0.55}>
              {series.map((s, si) => {
                const v = values[si][i] ?? 0;
                if (v <= 0) return null;
                const y0 = y(acc);
                acc += v;
                const y1 = y(acc);
                // 2px surface gap between stacked segments; only the top segment gets the rounded end.
                const gap = si > 0 ? 2 : 0;
                const h = Math.max(0, y0 - y1 - gap);
                return (
                  <path key={s.key} d={roundedTop(cx - barW / 2, y1, barW, h, si === top ? Math.min(4, barW / 2, h) : 0)} fill={s.color} />
                );
              })}
              <rect
                x={pad.left + band * i}
                y={pad.top}
                width={band}
                height={plotH}
                fill="transparent"
                onPointerEnter={() => setHover(i)}
              />
              {i % labelEvery === 0 && (
                <text x={cx} y={height - 8} className="tick" textAnchor="middle">
                  {label}
                </text>
              )}
            </g>
          );
        })}
      </svg>
      {hover !== null && (
        <Tooltip x={pad.left + band * hover + band / 2} width={width} title={labels[hover]}>
          {series.map((s, si) => (
            <TooltipRow key={s.key} color={s.color} label={s.label} value={format(values[si][hover] ?? 0)} />
          ))}
          {series.length > 1 && <TooltipRow label="Всего" value={format(totals[hover])} />}
        </Tooltip>
      )}
    </div>
  );
}

function roundedTop(x: number, y: number, w: number, h: number, r: number) {
  if (h <= 0) return "";
  r = Math.min(r, h);
  return `M${x},${y + h} V${y + r} Q${x},${y} ${x + r},${y} H${x + w - r} Q${x + w},${y} ${x + w},${y + r} V${y + h} Z`;
}

/* ---------- Line chart with crosshair ---------- */

export function LineChart({
  labels,
  series,
  values,
  height = 220,
  format = formatCompact,
  ariaLabel,
}: {
  labels: string[];
  series: Series[];
  values: number[][];
  height?: number;
  format?: (n: number) => string;
  ariaLabel: string;
}) {
  const [ref, width] = useWidth<HTMLDivElement>();
  const [hover, setHover] = useState<number | null>(null);
  const pad = { top: 14, right: 48, bottom: 26, left: 44 };
  const plotW = width - pad.left - pad.right;
  const plotH = height - pad.top - pad.bottom;
  const ticks = niceTicks(Math.max(...values.flat(), 1));
  const yMax = ticks[ticks.length - 1];
  const n = labels.length;
  const x = (i: number) => pad.left + (n <= 1 ? plotW / 2 : (plotW * i) / (n - 1));
  const y = (v: number) => pad.top + plotH - (v / yMax) * plotH;
  const labelEvery = Math.ceil(n / Math.max(1, Math.floor(plotW / 64)));

  const paths = values.map((s) => s.map((v, i) => `${i ? "L" : "M"}${x(i).toFixed(1)},${y(v).toFixed(1)}`).join(" "));

  const onMove = (e: React.PointerEvent<SVGRectElement>) => {
    const box = e.currentTarget.getBoundingClientRect();
    const rel = (e.clientX - box.left) / box.width;
    setHover(Math.max(0, Math.min(n - 1, Math.round(rel * (n - 1)))));
  };

  const last = n - 1;
  return (
    <div ref={ref} className="chart" onPointerLeave={() => setHover(null)}>
      <svg width={width} height={height} role="img" aria-label={ariaLabel}>
        {ticks.map((t) => (
          <g key={t}>
            <line x1={pad.left} x2={width - pad.right} y1={y(t)} y2={y(t)} className={t === 0 ? "axis" : "gridline"} />
            <text x={pad.left - 8} y={y(t)} className="tick" textAnchor="end" dominantBaseline="middle">
              {format(t)}
            </text>
          </g>
        ))}
        {labels.map((label, i) =>
          i % labelEvery === 0 ? (
            <text key={label} x={x(i)} y={height - 8} className="tick" textAnchor="middle">
              {label}
            </text>
          ) : null,
        )}
        {series.length === 1 && n > 1 && (
          <path d={`${paths[0]} L${x(last)},${y(0)} L${x(0)},${y(0)} Z`} fill={series[0].color} opacity={0.1} />
        )}
        {series.map((s, si) => (
          <path key={s.key} d={paths[si]} fill="none" stroke={s.color} strokeWidth={2} strokeLinejoin="round" strokeLinecap="round" />
        ))}
        {hover !== null && <line x1={x(hover)} x2={x(hover)} y1={pad.top} y2={pad.top + plotH} className="crosshair" />}
        {series.map((s, si) => {
          const i = hover ?? last;
          if (n === 0) return null;
          return (
            <g key={s.key}>
              <circle cx={x(i)} cy={y(values[si][i])} r={4} fill={s.color} className="dot-ring" />
              {hover === null && (
                <text x={x(last) + 8} y={y(values[si][last])} className="end-label" dominantBaseline="middle">
                  {format(values[si][last])}
                </text>
              )}
            </g>
          );
        })}
        <rect x={pad.left} y={pad.top} width={plotW} height={plotH} fill="transparent" onPointerMove={onMove} />
      </svg>
      {hover !== null && (
        <Tooltip x={x(hover)} width={width} title={labels[hover]}>
          {series.map((s, si) => (
            <TooltipRow key={s.key} color={s.color} label={s.label} value={format(values[si][hover])} />
          ))}
        </Tooltip>
      )}
    </div>
  );
}

function Tooltip({ x, width, title, children }: { x: number; width: number; title: string; children: ReactNode }) {
  const left = Math.min(Math.max(x + 12, 8), width - 188);
  return (
    <div className="chart-tooltip" style={{ left }} role="status">
      <div className="chart-tooltip-title">{title}</div>
      {children}
    </div>
  );
}

function TooltipRow({ color, label, value }: { color?: string; label: string; value: string }) {
  return (
    <div className="chart-tooltip-row">
      <span className="chart-tooltip-value">{value}</span>
      <span className="chart-tooltip-label">
        {color && <span className="line-key" style={{ background: color }} />}
        {label}
      </span>
    </div>
  );
}

/* ---------- Horizontal bars (categories) ---------- */

export function BarList({
  items,
  color = "var(--series-1)",
  format = formatCompact,
  total,
}: {
  items: { key: string; label: string; value: number; emoji?: string }[];
  color?: string;
  format?: (n: number) => string;
  total?: number;
}) {
  const max = Math.max(...items.map((i) => i.value), 1);
  const sum = total ?? items.reduce((s, i) => s + i.value, 0);
  return (
    <ul className="barlist">
      {items.map((item) => (
        <li key={item.key} className="barlist-row" title={`${item.label}: ${format(item.value)}`}>
          <span className="barlist-label">
            {item.emoji && <span aria-hidden="true">{item.emoji} </span>}
            {item.label}
          </span>
          <span className="barlist-track">
            <span className="barlist-bar" style={{ width: `${(item.value / max) * 100}%`, background: color }} />
          </span>
          <span className="barlist-value tabular">
            {format(item.value)}
            <span className="muted"> · {sum ? formatPct(item.value / sum) : "0 %"}</span>
          </span>
        </li>
      ))}
    </ul>
  );
}

/* ---------- Part-to-whole split (2–3 parts) ---------- */

export function SplitBar({ parts }: { parts: { key: string; label: string; value: number; color: string }[] }) {
  const sum = parts.reduce((s, p) => s + p.value, 0);
  return (
    <div className="split">
      <div className="split-track" role="img" aria-label={parts.map((p) => `${p.label}: ${p.value}`).join(", ")}>
        {parts
          .filter((p) => p.value > 0)
          .map((p) => (
            <span key={p.key} className="split-seg" style={{ flexGrow: p.value, background: p.color }} title={`${p.label}: ${p.value}`} />
          ))}
      </div>
      <div className="legend">
        {parts.map((p) => (
          <span key={p.key} className="legend-item">
            <span className="legend-swatch" style={{ background: p.color }} />
            {p.label}
            <strong className="tabular">{formatCompact(p.value)}</strong>
            <span className="muted">{sum ? formatPct(p.value / sum) : "—"}</span>
          </span>
        ))}
      </div>
    </div>
  );
}

/* ---------- Funnel ---------- */

export function Funnel({ steps }: { steps: { key: string; label: string; count: number }[] }) {
  const first = Math.max(steps[0]?.count ?? 0, ...steps.map((s) => s.count), 1);
  return (
    <ol className="funnel">
      {steps.map((step, i) => {
        const prev = i > 0 ? steps[i - 1].count : 0;
        return (
          <li key={step.key} className="funnel-row">
            <div className="funnel-head">
              <span>{step.label}</span>
              <span className="tabular">
                <strong>{formatCompact(step.count)}</strong>
                {i > 0 && <span className="muted"> · {prev ? formatPct(step.count / prev) : "—"} от шага выше</span>}
              </span>
            </div>
            <span className="barlist-track funnel-track">
              <span className="barlist-bar" style={{ width: `${(step.count / first) * 100}%`, background: "var(--series-1)" }} />
            </span>
          </li>
        );
      })}
    </ol>
  );
}
