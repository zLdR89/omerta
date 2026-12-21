import { useEffect, useId, useMemo, useRef, useState } from 'react';

export interface ChartPoint {
  /** Short x label, e.g. "Nov". */
  label: string;
  value: number;
  /** Tooltip line, e.g. "November 2026: 1.234,00 €". */
  title: string;
}

const H = 220;
const PAD = { top: 14, right: 12, bottom: 26, left: 72 };

function niceStep(range: number): number {
  const raw = range / 3;
  const mag = 10 ** Math.floor(Math.log10(Math.max(raw, 1)));
  const n = raw / mag;
  return (n <= 1 ? 1 : n <= 2 ? 2 : n <= 5 ? 5 : 10) * mag;
}

/**
 * One series over time, as a line (with a soft area) or as bars, with a dashed
 * average line, recessive grid and a hover tooltip per point.
 */
export function TrendChart({
  points,
  kind,
  average,
  averageLabel,
  axisLabel,
  ariaLabel,
}: {
  points: ChartPoint[];
  kind: 'line' | 'bar';
  average?: number;
  averageLabel?: string;
  /** Formats a y-axis tick (minor units in, short text out). */
  axisLabel: (v: number) => string;
  ariaLabel: string;
}) {
  const [hover, setHover] = useState<number | null>(null);
  const gradientId = useId();
  // Drawn at the real width so text stays at its size on phones and desktops alike.
  const box = useRef<HTMLDivElement>(null);
  const [W, setW] = useState(640);
  useEffect(() => {
    const el = box.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    const ro = new ResizeObserver(([e]) => setW(Math.max(260, Math.round(e.contentRect.width))));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  const geo = useMemo(() => {
    const vals = points.map((p) => p.value);
    let lo = kind === 'bar' ? Math.min(0, ...vals) : Math.min(...vals);
    let hi = Math.max(kind === 'bar' ? 0 : -Infinity, ...vals, average ?? -Infinity);
    if (kind === 'line') {
      const pad = Math.max((hi - lo) * 0.12, Math.abs(hi) * 0.02, 100);
      lo -= pad;
      hi += pad;
    }
    if (hi <= lo) hi = lo + 100;
    const step = niceStep(hi - lo);
    lo = Math.floor(lo / step) * step;
    hi = Math.ceil(hi / step) * step;
    const plotW = W - PAD.left - PAD.right;
    const plotH = H - PAD.top - PAD.bottom;
    const slot = plotW / Math.max(points.length, 1);
    const x = (i: number) => PAD.left + slot * i + slot / 2;
    const y = (v: number) => PAD.top + plotH - ((v - lo) / (hi - lo)) * plotH;
    const ticks: number[] = [];
    for (let v = lo; v <= hi + step / 2; v += step) ticks.push(v);
    return { slot, x, y, ticks, plotH };
  }, [points, kind, average, W]);

  if (points.length === 0) return null;
  const { slot, x, y, ticks } = geo;
  const base = y(Math.max(0, ticks[0]));
  const line = points.map((p, i) => `${i === 0 ? 'M' : 'L'}${x(i).toFixed(1)},${y(p.value).toFixed(1)}`).join(' ');
  const area = `${line} L${x(points.length - 1).toFixed(1)},${(H - PAD.bottom).toFixed(1)} L${x(0).toFixed(1)},${(H - PAD.bottom).toFixed(1)} Z`;
  const labelEvery = Math.ceil(points.length / Math.max(3, Math.floor(W / 70)));
  const barW = Math.min(28, slot * 0.6);

  return (
    <div ref={box} className="relative">
      <svg viewBox={`0 0 ${W} ${H}`} width={W} height={H} className="block w-full" role="img" aria-label={ariaLabel}>
        <defs>
          <linearGradient id={gradientId} x1="0" x2="0" y1="0" y2="1">
            <stop offset="0%" stopColor="hsl(var(--primary))" stopOpacity="0.28" />
            <stop offset="100%" stopColor="hsl(var(--primary))" stopOpacity="0" />
          </linearGradient>
        </defs>
        {ticks.map((v) => (
          <g key={v}>
            <line
              x1={PAD.left}
              x2={W - PAD.right}
              y1={y(v)}
              y2={y(v)}
              stroke="hsl(var(--border))"
              strokeOpacity={v === 0 ? 1 : 0.5}
            />
            <text x={PAD.left - 8} y={y(v) + 4} textAnchor="end" fontSize="11" fill="hsl(var(--muted-foreground))" className="font-data">
              {axisLabel(v)}
            </text>
          </g>
        ))}
        {kind === 'line' ? (
          <>
            <path d={area} fill={`url(#${gradientId})`} />
            <path d={line} fill="none" stroke="hsl(var(--primary))" strokeWidth="2" strokeLinejoin="round" strokeLinecap="round" />
            {points.map((p, i) =>
              hover === i || i === points.length - 1 ? (
                <circle key={i} cx={x(i)} cy={y(p.value)} r="4.5" fill="hsl(var(--primary))" stroke="hsl(var(--card))" strokeWidth="2" />
              ) : null
            )}
          </>
        ) : (
          points.map((p, i) => {
            const top = y(Math.max(p.value, 0));
            const h = Math.max(Math.abs(y(p.value) - base), p.value === 0 ? 0 : 2);
            return (
              <rect
                key={i}
                x={x(i) - barW / 2}
                y={p.value >= 0 ? top : base}
                width={barW}
                height={h}
                rx="4"
                fill="hsl(var(--primary))"
                fillOpacity={hover === null || hover === i ? 1 : 0.55}
              />
            );
          })
        )}
        {average !== undefined && average > 0 && (
          <g>
            <line
              x1={PAD.left}
              x2={W - PAD.right}
              y1={y(average)}
              y2={y(average)}
              stroke="hsl(var(--foreground))"
              strokeOpacity="0.55"
              strokeDasharray="4 4"
            />
            {averageLabel && (
              <text x={W - PAD.right} y={y(average) - 6} textAnchor="end" fontSize="11" fill="hsl(var(--foreground))" className="font-data">
                {averageLabel}
              </text>
            )}
          </g>
        )}
        {hover !== null && kind === 'line' && (
          <line x1={x(hover)} x2={x(hover)} y1={PAD.top} y2={H - PAD.bottom} stroke="hsl(var(--foreground))" strokeOpacity="0.25" />
        )}
        {points.map((p, i) =>
          (points.length - 1 - i) % labelEvery === 0 ? (
            <text key={`l${i}`} x={x(i)} y={H - 8} textAnchor="middle" fontSize="11" fill="hsl(var(--muted-foreground))" className="font-data">
              {p.label}
            </text>
          ) : null
        )}
        {points.map((p, i) => (
          <rect
            key={`h${i}`}
            x={PAD.left + slot * i}
            y={PAD.top}
            width={slot}
            height={H - PAD.top - PAD.bottom}
            fill="transparent"
            onMouseEnter={() => setHover(i)}
            onMouseLeave={() => setHover(null)}
            onTouchStart={() => setHover(i)}
          >
            <title>{p.title}</title>
          </rect>
        ))}
      </svg>
      {hover !== null && (
        <div
          className="pointer-events-none absolute top-0 z-10 -translate-x-1/2 rounded-md border border-border bg-popover px-2 py-1 text-xs font-data shadow-md"
          style={{ left: `${(x(hover) / W) * 100}%` }}
        >
          {points[hover].title}
        </div>
      )}
    </div>
  );
}

export interface StackPart {
  key: string;
  label: string;
  minor: number;
  color: string;
}

/** Parts of a whole as one rounded bar with 2px gaps and a legend carrying the values. */
export function StackBar({ parts, format }: { parts: StackPart[]; format: (minor: number) => string }) {
  const shown = parts.filter((p) => p.minor > 0);
  const total = shown.reduce((s, p) => s + p.minor, 0);
  if (total <= 0) return null;
  return (
    <div className="space-y-3">
      <div className="flex h-4 w-full gap-[2px] overflow-hidden rounded-full" role="img" aria-label={shown.map((p) => `${p.label} ${format(p.minor)}`).join(', ')}>
        {shown.map((p) => (
          <div key={p.key} style={{ width: `${(p.minor / total) * 100}%`, background: p.color }} title={`${p.label}: ${format(p.minor)}`} />
        ))}
      </div>
      <ul className="grid gap-2">
        {parts.map((p) => (
          <li key={p.key} className="flex items-center gap-2 text-sm">
            <span className="h-2.5 w-2.5 shrink-0 rounded-sm" style={{ background: p.color }} />
            <span className="min-w-0 flex-1 truncate">{p.label}</span>
            <span className="font-data font-semibold">{format(p.minor)}</span>
            <span className="w-10 text-right font-data text-xs text-muted-foreground">
              {total > 0 && p.minor > 0 ? `${Math.round((p.minor * 100) / total)} %` : '–'}
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}

export interface CashflowBar {
  key: string;
  label: string;
  inflow: number;
  outflow: number;
  title: string;
  /** Inside the selected period (others are drawn faded for context). */
  active: boolean;
}

/**
 * Income (green) next to spending (red) per month, drawn at the real width, with a
 * tooltip per month. Months outside the selected period are faded.
 */
export function CashflowBars({
  bars,
  axisLabel,
  ariaLabel,
  inflowLabel,
  outflowLabel,
}: {
  bars: CashflowBar[];
  axisLabel: (v: number) => string;
  ariaLabel: string;
  inflowLabel: string;
  outflowLabel: string;
}) {
  const box = useRef<HTMLDivElement>(null);
  const [W, setW] = useState(640);
  const [hover, setHover] = useState<number | null>(null);
  useEffect(() => {
    const el = box.current;
    if (!el || typeof ResizeObserver === 'undefined') return;
    const ro = new ResizeObserver(([e]) => setW(Math.max(260, Math.round(e.contentRect.width))));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  const max = Math.max(100, ...bars.map((b) => Math.max(b.inflow, b.outflow)));
  const step = niceStep(max);
  const top = Math.ceil(max / step) * step;
  const plotW = W - PAD.left - PAD.right;
  const plotH = H - PAD.top - PAD.bottom;
  const slot = plotW / Math.max(bars.length, 1);
  const barW = Math.max(4, Math.min(22, slot * 0.3));
  const y = (v: number) => PAD.top + plotH - (v / top) * plotH;
  const ticks: number[] = [];
  for (let v = 0; v <= top; v += step) ticks.push(v);
  const labelEvery = Math.ceil(bars.length / Math.max(1, Math.floor(plotW / 44)));
  const tip = hover === null ? null : bars[hover];
  return (
    <div ref={box} className="relative w-full">
      <svg width={W} height={H} role="img" aria-label={ariaLabel} className="block" onMouseLeave={() => setHover(null)}>
        {ticks.map((v) => (
          <g key={v}>
            <line x1={PAD.left} x2={W - PAD.right} y1={y(v)} y2={y(v)} stroke="hsl(var(--border))" strokeOpacity={v === 0 ? 1 : 0.45} />
            <text x={PAD.left - 8} y={y(v) + 4} textAnchor="end" fontSize="11" fill="hsl(var(--muted-foreground))" className="font-data">
              {axisLabel(v)}
            </text>
          </g>
        ))}
        {bars.map((b, i) => {
          const cx = PAD.left + slot * i + slot / 2;
          const inH = Math.max(1, (b.inflow / top) * plotH);
          const outH = Math.max(1, (b.outflow / top) * plotH);
          return (
            <g key={b.key} opacity={b.active ? 1 : 0.35} onMouseEnter={() => setHover(i)} onFocus={() => setHover(i)} tabIndex={0}>
              <rect x={PAD.left + slot * i} y={PAD.top} width={slot} height={plotH} fill="transparent" />
              <rect x={cx - barW - 1} y={y(b.inflow) + (b.inflow > 0 ? 0 : -inH)} width={barW} height={inH} rx={3} fill="hsl(var(--status-positive))" />
              <rect x={cx + 1} y={y(b.outflow) + (b.outflow > 0 ? 0 : -outH)} width={barW} height={outH} rx={3} fill="hsl(var(--status-critical))" />
              {(i % labelEvery === 0 || i === bars.length - 1) && (
                <text x={cx} y={H - 8} textAnchor="middle" fontSize="11" fill="hsl(var(--muted-foreground))" fontWeight={b.active ? 600 : 400}>
                  {b.label}
                </text>
              )}
            </g>
          );
        })}
      </svg>
      {tip && (
        <div
          className="pointer-events-none absolute top-1 z-10 rounded-md border border-border bg-popover px-2.5 py-1.5 text-xs shadow-lg"
          style={{ left: Math.min(Math.max(PAD.left + slot * (hover ?? 0), 0), W - 190) }}
        >
          <div className="font-semibold">{tip.title}</div>
          <div className="font-data status-positive">
            {inflowLabel} {axisLabel(tip.inflow)}
          </div>
          <div className="font-data status-critical">
            {outflowLabel} {axisLabel(tip.outflow)}
          </div>
        </div>
      )}
    </div>
  );
}
