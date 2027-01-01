import { rate, change, curve, scale, percent } from './metrics'
import { useId, useState, type CSSProperties } from 'react'
import {
  ArrowDownRight,
  ArrowUpRight,
  ChevronDown,
  Clock3,
  Inbox,
  MailCheck,
  TriangleAlert,
  type LucideIcon,
} from 'lucide-react'
import type { Bin, Summary, TrendRange } from '../types'
import { useText, num, stamp, localeCode } from '../locales'
import { useWorkspace, navigate } from '../context'
import { Dropdown, Empty, Jump, Panel, ProviderIcon, Tip } from './ui'

export const palette = ['#4263ee', '#20b995', '#f2aa3a', '#9770ed', '#42b4df', '#e67884', '#8093af']
function Spark({ values, tone }: { values: number[]; tone: string }) {
  const id = useId()
  const recent = values.slice(-16)
  const min = Math.min(...recent)
  const adjusted = recent.map((v) => v - min)
  const limit = Math.max(0.01, ...adjusted)
  const path = curve(adjusted, 100, 29, limit)
  return (
    <svg
      className="spark"
      viewBox="0 -3 100 39"
      preserveAspectRatio="none"
      aria-hidden="true"
      style={{ color: tone }}
    >
      <defs>
        <linearGradient id={id} x1="0" y1="0" x2="0" y2="1">
          <stop stopColor="currentColor" stopOpacity=".21" />
          <stop stopColor="currentColor" offset="1" stopOpacity="0" />
        </linearGradient>
      </defs>
      <path d={path + ' V36 H0Z'} fill={`url(#${id})`} />
      <path
        d={path}
        stroke="currentColor"
        strokeWidth="1.8"
        fill="none"
        strokeLinecap="round"
        vectorEffect="non-scaling-stroke"
      />
    </svg>
  )
}
function Stat({
  title,
  icon: Icon,
  tone,
  value,
  series,
  comparison,
  hint,
  onClick,
  reverse = false,
}: {
  title: string
  icon: LucideIcon
  tone: string
  value: string
  series: number[]
  comparison: ReturnType<typeof change>
  hint?: string
  onClick: () => void
  reverse?: boolean
}) {
  const t = useText()
  const Trend = comparison?.up ? ArrowUpRight : ArrowDownRight
  return (
    <article className="stat panel">
      <div className="stat-title">
        <span className="tile-icon" style={{ '--tone': tone } as CSSProperties}>
          <Icon />
        </span>
        {title}
        {hint && <Tip text={hint} />}
      </div>
      <button className="stat-value" onClick={onClick} aria-label={title + ' ' + value}>
        {value}
      </button>
      <div className="stat-foot">
        {comparison ? (
          <>
            <span className={comparison.up !== reverse ? 'rise' : 'fall'}>
              <Trend />
              {comparison.value}
            </span>
            <span>{t('vsPrev')}</span>
          </>
        ) : (
          <span className="neutral">{t('byRecipient')}</span>
        )}
      </div>
      <Spark values={series} tone={tone} />
    </article>
  )
}
export function Stats({ report }: { report: Summary }) {
  const t = useText()
  const { current: c, previous: p, series, from } = report
  const ratio = rate(c),
    last = rate(p)
  const filter = (status = '') => navigate('messages', { status, since: from })
  return (
    <div className="stats">
      <Stat
        title={t('total')}
        icon={Inbox}
        tone="var(--blue)"
        value={num(c.total)}
        series={series.map((s) => s.total)}
        comparison={change(c.total, p.total, localeCode())}
        onClick={() => filter()}
      />
      <Stat
        title={t('rate')}
        hint={t('rateDesc')}
        icon={MailCheck}
        tone="var(--teal)"
        value={ratio === null ? '—' : percent(ratio, 2, localeCode())}
        series={series.map((s) => rate(s) ?? ratio ?? 0)}
        comparison={ratio !== null && last !== null ? change(ratio, last, localeCode()) : null}
        onClick={() => filter('received')}
      />
      <Stat
        title={t('pending')}
        icon={Clock3}
        tone="var(--violet)"
        value={num(c.pending)}
        series={series.map((s) => s.pending)}
        comparison={change(c.pending, p.pending, localeCode())}
        onClick={() => filter('queue')}
        reverse
      />
      <Stat
        title={t('failed')}
        hint={t('issueDesc')}
        icon={TriangleAlert}
        tone="var(--orange)"
        value={num(c.failed)}
        series={series.map((s) => s.failed)}
        comparison={change(c.failed, p.failed, localeCode())}
        onClick={() => filter('failed')}
        reverse
      />
    </div>
  )
}
export function Traffic({ data, range }: { data: Bin[]; range: TrendRange }) {
  const t = useText(),
    { zone } = useWorkspace(),
    gradient = useId()
  const [measure, setMeasure] = useState<'total' | 'accepted' | 'failed'>('total')
  const [selected, focus] = useState<number | null>(null)
  const [compare, setCompare] = useState(true)
  const n = data.length
  const current = data.map((p) => p[measure]),
    prev = data.map((p) => p[`previous_${measure}`])
  const limit = scale(Math.max(...current, ...(compare ? prev : []), 1))
  const path = curve(current, 900, 200, limit)
  const active = selected !== null && selected < n ? selected : null
  const x = (i: number) => (i / (n - 1)) * 100
  const when = (k: number) =>
    stamp(data[k]?.at, zone, range === '7d' || range === '30d' ? 'day' : 'short')
  const options = [
    ['total', 'chartTotal'],
    ['accepted', 'chartAccepted'],
    ['failed', 'chartFailed'],
  ] as const
  const name = t(options.find((m) => m[0] === measure)![1])
  return (
    <Panel
      title={
        <>
          {t('traffic')}
          <Tip text={t('trendDesc')} />
        </>
      }
      className="traffic"
      extra={
        <Dropdown
          trigger={
            <button className="mini-select">
              {name}
              <ChevronDown />
            </button>
          }
          options={options.map(([k, label]) => ({
            title: t(label),
            onSelect: () => setMeasure(k),
            checked: measure === k,
          }))}
        />
      }
    >
      <div className="legend">
        <span>
          <i />
          {t('period')}
        </span>
        <button
          type="button"
          aria-pressed={compare}
          aria-label={t('compared')}
          onClick={() => setCompare((v) => !v)}
        >
          <i />
          {t('previous')}
        </button>
      </div>
      <div className="plot-shell">
        <div className="axis-y">
          {[4, 3, 2, 1, 0].map((i) => (
            <span key={i}>{num((limit * i) / 4)}</span>
          ))}
        </div>
        <div className="plot" onPointerLeave={() => focus(null)}>
          {[0, 25, 50, 75, 100].map((y) => (
            <i className="grid-line" key={y} style={{ top: y + '%' }} />
          ))}
          <svg viewBox="0 0 900 200" preserveAspectRatio="none" aria-hidden="true">
            <defs>
              <linearGradient id={gradient} x1="0" y1="0" x2="0" y2="1">
                <stop stopColor="var(--blue)" stopOpacity=".22" />
                <stop offset="1" stopColor="var(--blue)" stopOpacity=".01" />
              </linearGradient>
            </defs>
            <path d={path + ' V200 H0Z'} fill={`url(#${gradient})`} />
            {compare && (
              <path
                d={curve(prev, 900, 200, limit)}
                fill="none"
                stroke="var(--comparison)"
                strokeWidth="1.8"
                strokeDasharray="5 5"
                vectorEffect="non-scaling-stroke"
              />
            )}
            <path
              d={path}
              fill="none"
              stroke="var(--blue)"
              strokeWidth="2.65"
              strokeLinecap="round"
              vectorEffect="non-scaling-stroke"
            />
          </svg>
          {active !== null && (
            <div
              className={'cursor ' + (active / (n - 1) > 0.5 ? 'left' : '')}
              style={{ left: x(active) + '%' }}
            >
              <i style={{ top: (1 - current[active] / limit) * 100 + '%' }} />
              <div className="chart-hint">
                <strong>{when(active)}</strong>
                <span>
                  {t('period')}
                  <b>{num(current[active])}</b>
                </span>
                {compare && (
                  <span>
                    {t('previous')}
                    <b>{num(prev[active])}</b>
                  </span>
                )}
              </div>
            </div>
          )}
          <input
            type="range"
            min="0"
            max={n - 1}
            step="1"
            value={active ?? n - 1}
            aria-label={name}
            aria-valuetext={when(active ?? n - 1) + ' · ' + num(current[active ?? n - 1])}
            onFocus={() => focus(selected ?? n - 1)}
            onBlur={() => focus(null)}
            onChange={(e) => focus(e.target.valueAsNumber)}
            onPointerMove={(e) => {
              const box = e.currentTarget.getBoundingClientRect()
              focus(
                Math.min(n - 1, Math.max(0, Math.round(((e.clientX - box.left) / box.width) * (n - 1)))),
              )
            }}
          />
          <div className="axis-x">
            {Array.from({ length: 7 }, (_, k) => (
              <span key={k}>{when(Math.round(((n - 1) * k) / 6))}</span>
            ))}
          </div>
        </div>
      </div>
    </Panel>
  )
}
export function Share({ report }: { report: Summary }) {
  const t = useText(),
    { data } = useWorkspace()
  const [hover, setHover] = useState(-1)
  const items = report.by_provider.filter((p) => p.accepted > 0)
  const featured = items.slice(0, 4).map((p) => ({
    id: p.provider_id,
    name: data.providers.find((s) => s.id === p.provider_id)?.name || t('other'),
    count: p.accepted,
  }))
  if (items.length > 4)
    featured.push({
      id: '',
      name: t('other'),
      count: items.slice(4).reduce((a, p) => a + p.accepted, 0),
    })
  const total = featured.reduce((s, p) => s + p.count, 0)
  let offset = 0
  return (
    <Panel title={t('share')} extra={<Jump to="providers">{t('viewProviders')}</Jump>} className="share">
      {!total ? (
        <Empty title={t('noVolume')} />
      ) : (
        <div className="share-layout">
          <div className="donut">
            <svg viewBox="0 0 160 160" aria-hidden="true">
              {featured.map((p, i) => {
                const part = (100 * p.count) / total
                const gap = featured.length > 1 ? Math.min(0.85, part * 0.18) : 0
                const arc = (
                  <circle
                    key={i}
                    pathLength="100"
                    cx="80"
                    cy="80"
                    r="65"
                    fill="none"
                    stroke={palette[i]}
                    strokeWidth={hover === i ? 20 : 16}
                    strokeDasharray={`${part - gap} ${100 - part + gap}`}
                    strokeDashoffset={-offset - gap / 2}
                    style={{ opacity: hover !== -1 && hover !== i ? 0.4 : 1 }}
                    onPointerEnter={() => setHover(i)}
                    onPointerLeave={() => setHover(-1)}
                  />
                )
                offset += part
                return arc
              })}
            </svg>
            <div>
              <strong>{num(featured[hover]?.count ?? total)}</strong>
              <small>{featured[hover]?.name || t('totalAccepted')}</small>
            </div>
          </div>
          <div className="distribution">
            {featured.map((p, i) => (
              <button
                key={i}
                onClick={() =>
                  navigate('messages', { provider: p.id, since: report.from, status: 'received' })
                }
                onFocus={() => setHover(i)}
                onBlur={() => setHover(-1)}
                onPointerEnter={() => setHover(i)}
                onPointerLeave={() => setHover(-1)}
              >
                <i style={{ background: palette[i] }} />
                <span>{p.name}</span>
                <b>{percent((p.count * 100) / total, 1, localeCode())}</b>
              </button>
            ))}
          </div>
        </div>
      )}
    </Panel>
  )
}
export function ProviderLabel({ name }: { name: string }) {
  return name ? (
    <span className="provider-label">
      <ProviderIcon item={{ name }} small />
      {name}
    </span>
  ) : (
    <>—</>
  )
}
