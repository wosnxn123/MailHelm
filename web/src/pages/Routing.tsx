import { useState } from 'react'
import {
  ArrowDown,
  ArrowRight,
  ArrowUp,
  Check,
  ChevronRight,
  CirclePlay,
  FlaskConical,
  GitBranch,
  History,
  Mail,
  MoveRight,
  Pencil,
  Plus,
  RefreshCw,
  RotateCcw,
  Route as RouteIcon,
  Save,
  Trash2,
} from 'lucide-react'
import { useQuery } from '@tanstack/react-query'
import { toast } from 'sonner'
import { request, useAction, useData } from '../api'
import { navigate, useWorkspace } from '../context'
import { span, stamp, useText } from '../locales'
import type { Policy, Rule, Simulation } from '../types'
import {
  Brand,
  Button,
  Confirm,
  Empty,
  ErrorBox,
  Field,
  Head,
  IconButton,
  Input,
  Loading,
  Modal,
  Notice,
  NumberInput,
  Panel,
  ProviderIcon,
  Segmented,
  Select,
  Status,
  Toggle,
} from '../components/ui'

export function move<T>(arr: T[], from: number, to: number) {
  if (from < 0 || from >= arr.length || to < 0 || to >= arr.length) return arr
  const copy = [...arr]
  const [item] = copy.splice(from, 1)
  copy.splice(to, 0, item)
  return copy
}
function Order({ index, n, go }: { index: number; n: number; go: (to: number) => void }) {
  const t = useText()
  return (
    <div className="order-controls">
      <IconButton
        icon={ArrowUp}
        label={t('moveUp')}
        disabled={index === 0}
        onClick={() => go(index - 1)}
      />
      <IconButton
        icon={ArrowDown}
        label={t('moveDown')}
        disabled={index === n - 1}
        onClick={() => go(index + 1)}
      />
    </div>
  )
}
function RuleEditor({
  rule,
  idx,
  rules,
  save,
  close,
}: {
  rule?: Rule
  idx: number
  rules: Rule[]
  save: (rule: Rule) => void
  close: () => void
}) {
  const t = useText(),
    { data } = useWorkspace()
  const [r, set] = useState<Rule>(rule || { name: '', ttl: 86400, strategy: 'priority', targets: [] })
  const [minutes, setMinutes] = useState(String(r.ttl / 60))
  const isDefault = idx === rules.length - 1
  const domains = data.domains.filter(
    (d) => !r.app_id || data.apps.find((a) => a.id === r.app_id)?.domains.includes(d.name),
  )
  function update(part: Partial<Rule>) {
    set({ ...r, ...part })
  }
  const available = data.providers.filter((p) => !r.targets.some((a) => a.id === p.id))
  const picks = [...r.targets, ...available.map((p) => ({ id: p.id, weight: 1 }))]
  return (
    <Modal
      title={t(rule ? 'editRule' : 'newRule')}
      onClose={close}
      wide
      footer={
        <>
          <Button onClick={close}>{t('cancel')}</Button>
          <Button form="rule" type="submit" kind="primary" icon={Save}>
            {t('saveDraft')}
          </Button>
        </>
      }
    >
      <form
        className="form-grid"
        id="rule"
        onSubmit={(e) => {
          e.preventDefault()
          if (
            rules.some(
              (other, i) =>
                i !== idx &&
                (other.app_id || '') === (r.app_id || '') &&
                (other.domain || '') === (r.domain || ''),
            )
          ) {
            toast.error(t('firstRuleError'))
            return
          }
          save({ ...r, ttl: Number(minutes) * 60 })
        }}
      >
        <Input
          label={t('ruleName')}
          value={r.name}
          onChange={(e) => update({ name: e.target.value })}
          required
          maxLength={80}
          wide
        />
        {isDefault ? (
          <div className="span2">
            <Notice>{t('defaultHint')}</Notice>
          </div>
        ) : (
          <>
            <Field label={t('app')}>
              <Select
                value={r.app_id || ''}
                onChange={(e) => update({ app_id: e.target.value, domain: '' })}
              >
                <option value="">{t('allApps')}</option>
                {data.apps.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.name}
                  </option>
                ))}
              </Select>
            </Field>
            <Field label={t('domainLabel')}>
              <Select value={r.domain || ''} onChange={(e) => update({ domain: e.target.value })}>
                <option value="">{t('allDomains')}</option>
                {domains.map((d) => (
                  <option key={d.name}>{d.name}</option>
                ))}
              </Select>
            </Field>
          </>
        )}
        <Field label={t('strategy')}>
          <Select
            value={r.strategy}
            onChange={(e) => update({ strategy: e.target.value as Rule['strategy'] })}
          >
            {['priority', 'weighted', 'cost'].map((k) => (
              <option key={k} value={k}>
                {t(k)}
              </option>
            ))}
          </Select>
        </Field>
        <Input
          label={t('lifetime')}
          required
          type="number"
          min={1}
          max={10080}
          value={minutes}
          onChange={(e) => setMinutes(e.target.value)}
        />
        <div className="span2">
          <h3>{t('providers')}</h3>
          <p className="sub">{t('orderHint')}</p>
        </div>
        <div className="span2 choice-list">
          {picks.map((target, i) => {
            const p = data.providers.find((p) => p.id === target.id)
            const checked = i < r.targets.length
            return (
              <div key={target.id} className={checked ? 'chosen' : ''}>
                <label className="flex">
                  <input
                    type="checkbox"
                    checked={checked}
                    onChange={(e) =>
                      update({
                        targets: e.target.checked
                          ? [...r.targets, target]
                          : r.targets.filter((item) => item.id !== target.id),
                      })
                    }
                  />
                  {p && <ProviderIcon item={p} small />}
                  {p?.name || t('removedProvider')}
                </label>
                {checked && r.strategy === 'weighted' && (
                  <NumberInput
                    label={t('weight')}
                    min={1}
                    max={10000}
                    value={target.weight}
                    onValue={(n) =>
                      update({
                        targets: r.targets.map((v, index) => (i === index ? { ...v, weight: n } : v)),
                      })
                    }
                  />
                )}
                {checked && r.strategy === 'priority' && (
                  <Order
                    index={i}
                    n={r.targets.length}
                    go={(to) => update({ targets: move(r.targets, i, to) })}
                  />
                )}
              </div>
            )
          })}
          {!picks.length && <p className="sub">{t('emptyProvider')}</p>}
        </div>
      </form>
    </Modal>
  )
}
function SummaryRow({ rule }: { rule: Rule }) {
  const { data } = useWorkspace(),
    t = useText()
  const app = data.apps.find((a) => a.id === rule.app_id)
  const targets = rule.targets
    .map(
      (tgt) =>
        (data.providers.find((p) => p.id === tgt.id)?.name || t('removedProvider')) +
        (rule.strategy === 'weighted' ? ' × ' + tgt.weight : ''),
    )
    .join(' → ')
  return (
    <div className="rule-summary">
      <strong>{rule.name}</strong> · {app?.name || t('allApps')} · {rule.domain || t('allDomains')}
      <p className="sub">
        {t(rule.strategy)} · {span(rule.ttl)} · {targets || t('allProviders')}
      </p>
    </div>
  )
}
function Preview({ draft, initial }: { draft?: Rule[]; initial?: Rule }) {
  const t = useText(),
    { data, isAdmin } = useWorkspace()
  const enabled = data.apps.filter(
    (a) => a.enabled && data.domains.some((d) => d.enabled && a.domains.includes(d.name)),
  )
  const [appID, choose] = useState(
    initial?.app_id ||
      (initial?.domain ? enabled.find((a) => a.domains.includes(initial.domain!))?.id : undefined) ||
      enabled[0]?.id,
  )
  const app = enabled.find((a) => a.id === appID) || enabled[0]
  const domains = data.domains.filter((d) => d.enabled && app?.domains.includes(d.name))
  const [dm, setDomain] = useState(initial?.domain || '')
  const domain = domains.find((d) => d.name === dm)?.name || domains[0]?.name
  const [scenario, simulate] = useState('live')
  const [utf8, setUtf8] = useState(false)
  const [sample, pick] = useState('MH-01')
  const input = { app_id: app?.id, domain, scenario, utf8, seed: sample, rules: draft }
  const q = useQuery({
    queryKey: ['simulation', input, data.routes.version],
    enabled: !!domain && !!app,
    queryFn: ({ signal }) => request<Simulation>('simulate', input, signal),
  })
  const sim = q.data
  if (!app || !domain)
    return (
      <Panel>
        <Empty title={t('routeNeedsApp')} icon={RouteIcon}>
          {isAdmin && (
            <Button kind="primary" onClick={() => navigate('apps')}>
              {t('apps')}
            </Button>
          )}
        </Empty>
      </Panel>
    )
  const choice = sim?.providers.find((p) => p.id === sim.choice)
  const paths = sim?.providers || []
  const height = Math.max(216, paths.length * 76 + 25)
  return (
    <>
      <Panel
        title={t('preview')}
        subtitle={t('simulationHint')}
        className="sim-controls"
        extra={
          <Status status={draft ? 'waiting' : 'ready'} dot>
            {draft ? t('draft') : 'v' + data.routes.version}
          </Status>
        }
      >
        <div className="sim-form">
          <Field label={t('app')}>
            <Select
              value={app.id}
              onChange={(e) => {
                choose(e.target.value)
                setDomain('')
              }}
            >
              {enabled.map((x) => (
                <option value={x.id} key={x.id}>
                  {x.name}
                </option>
              ))}
            </Select>
          </Field>
          <Field label={t('domainLabel')}>
            <Select value={domain} onChange={(e) => setDomain(e.target.value)}>
              {domains.map((d) => (
                <option key={d.name}>{d.name}</option>
              ))}
            </Select>
          </Field>
          <Field label={t('scenario')}>
            <Select value={scenario} onChange={(e) => simulate(e.target.value)}>
              {['live', 'healthy', 'capped', 'outage', 'busy', 'timeout'].map((k) => (
                <option value={k} key={k}>
                  {t(k === 'live' ? 'liveState' : k)}
                </option>
              ))}
            </Select>
          </Field>
          <Toggle label={t('smtpUtf8')} checked={utf8} onChange={setUtf8} />
        </div>
      </Panel>
      {q.isError ? (
        <ErrorBox error={q.error} retry={q.refetch} />
      ) : !sim ? (
        <Loading />
      ) : (
        <Panel className="simulation">
          <div className="route-metadata">
            <span>
              <GitBranch />
              {sim.rule.name}
            </span>
            <span>{t(sim.rule.strategy)}</span>
            <span>
              {t('ttlLabel')} · {span(sim.rule.ttl)}
            </span>
            {sim.rule.strategy === 'weighted' && (
              <Button
                small
                kind="ghost"
                title={t('weightedKey')}
                icon={RefreshCw}
                onClick={() => pick('MH-' + Math.floor(10000 * Math.random()))}
              >
                {sample} · {t('sample')}
              </Button>
            )}
          </div>
          {!paths.length ? (
            <Empty title={t('no_provider')} hint={t('emptyProviderHint')} />
          ) : (
            <div className="map" style={{ minHeight: height }}>
              <div className="map-inlet">
                <div className="map-node">
                  <Mail />
                </div>
                <b>{app.name}</b>
                <small>{domain}</small>
              </div>
              <div className="map-hub">
                <div className="map-node">
                  <Brand icon />
                </div>
                <b>MailHelm</b>
                <small>{t(sim.rule.strategy)}</small>
              </div>
              <svg
                className="wires"
                viewBox={`0 0 1000 ${height}`}
                preserveAspectRatio="none"
                aria-hidden="true"
              >
                <path d={`M140 ${height / 2} H400`} className="wire chosen-wire" />
                {paths.map((p, i) => {
                  const end = (height * (i + 0.5)) / paths.length
                  return (
                    <path
                      key={p.id}
                      d={`M398 ${height / 2} H460 C545 ${height / 2} 501 ${end} 590 ${end} H650`}
                      className={
                        'wire ' +
                        (p.reason === 'selected'
                          ? 'chosen-wire'
                          : p.reason === 'unknown'
                            ? 'error-wire'
                            : '')
                      }
                    />
                  )
                })}
              </svg>
              <div className="map-outlets">
                {paths.map((p) => (
                  <div className={'map-provider ' + p.reason} key={p.id}>
                    <ProviderIcon item={p} />
                    <span>
                      <b>{p.name}</b>
                      {p.per_minute > 0 && (
                        <small>
                          {t('minuteQuota')} · {p.used.minute}/{p.per_minute}
                        </small>
                      )}
                    </span>
                    <Status status={p.reason} dot />
                  </div>
                ))}
              </div>
            </div>
          )}
          <div className={'route-verdict ' + sim.outcome}>
            <span className="resource-symbol">
              {sim.outcome === 'selected' ? <Check /> : <FlaskConical />}
            </span>
            <div>
              <h3>
                {t(
                  sim.outcome === 'selected'
                    ? 'routeSelected'
                    : sim.outcome === 'unknown'
                      ? 'routeUnknown'
                      : 'routeWaiting',
                  { name: choice?.name || '' },
                )}
              </h3>
              <p className="sub">
                {t(
                  sim.outcome === 'selected'
                    ? 'routeExplain'
                    : sim.outcome === 'unknown'
                      ? 'unknownNote'
                      : 'routeExplainWaiting',
                )}
              </p>
            </div>
          </div>
        </Panel>
      )}
    </>
  )
}
export type RouteDraft = { base: number; rules: Rule[]; note: string }
type ChangeImpact = {
  total: number
  blocked: number
  changed: number
  examples: { app: string; domain: string; previous: string; next: string; ready: number }[]
}

function Impact({ report }: { report: ChangeImpact }) {
  const t = useText()
  return (
    <section className="impact">
      <h3>{t('impact')}</h3>
      <p>{t('impactSummary', { total: report.total, changed: report.changed })}</p>
      {report.blocked > 0 && <Notice tone="amber">{t('impactHold', { n: report.blocked })}</Notice>}
      {report.examples.length > 0 && (
        <>
          <ul aria-label={t('appDomain')}>
            {report.examples.map((p) => (
              <li key={p.app + '@' + p.domain}>
                <div>
                  <b>{p.app}</b> · {p.domain}
                  <small>
                    {p.previous} → {p.next}
                  </small>
                </div>
                <Status status={p.ready ? 'ready' : 'waiting'} dot>
                  {p.ready ? t('readyCount', { n: p.ready }) : t('no_provider')}
                </Status>
              </li>
            ))}
          </ul>
          <p className="sub">{t('impactHint')}</p>
        </>
      )}
    </section>
  )
}

export function Routing({
  draft,
  setDraft,
}: {
  draft?: RouteDraft
  setDraft: (draft?: RouteDraft) => void
}) {
  const { data, canEdit, query, patch, zone } = useWorkspace(),
    t = useText()
  const active = data.routes
  const [editing, setEditing] = useState<number>()
  const [history, openHistory] = useState(false)
  const [discard, openDiscard] = useState(false)
  const [publish, openPublish] = useState(false)
  const [rollback, setRollback] = useState<Policy>()
  const [viewRule, focusRule] = useState<Rule>()
  const note = draft?.note || ''
  const previous = useData<Policy[]>('history', { enabled: history })
  const save = useAction()
  const rules = draft?.rules || active.rules
  const tab = query.get('tab') === 'simulate' ? 'simulate' : 'policy'
  const check = useQuery({
    queryKey: ['impact', draft?.base, rules],
    enabled: publish && !!draft,
    staleTime: 0,
    queryFn: ({ signal }) => request<ChangeImpact>('rules/impact', { base: draft?.base, rules }, signal),
  })
  function change(rules: Rule[]) {
    setDraft({ base: draft?.base ?? active.version, rules, note })
  }
  function startPreview(rule?: Rule) {
    focusRule(rule)
    patch({ tab: 'simulate' })
  }
  function deploy(target?: Policy) {
    save.mutate(
      {
        path: 'rules',
        data: {
          base: draft?.base ?? active.version,
          rules: target ? undefined : rules,
          rollback: target?.version,
          note: target ? 'v' + target.version : note,
        },
        quiet: true,
      },
      {
        onSuccess: (r) => {
          setDraft(undefined)
          openPublish(false)
          openHistory(false)
          setRollback(undefined)
          toast.success(t('newVersion', { n: Number(r.version) }))
        },
      },
    )
  }
  return (
    <>
      <Head title={t('routes')} subtitle={t('routingHint')}>
        <Button icon={History} onClick={() => openHistory(true)}>
          {t('history')}
        </Button>
        {canEdit && (
          <Button
            kind="primary"
            disabled={!draft || active.version !== draft.base}
            icon={Save}
            onClick={() => openPublish(true)}
          >
            {t('publish')}
          </Button>
        )}
      </Head>
      <div className="row wrap-row">
        <Segmented
          label={t('routes')}
          value={tab}
          set={(id) => {
            if (id === 'simulate') startPreview()
            else patch({ tab: undefined })
          }}
          items={[
            { id: 'policy', title: t('policy'), icon: GitBranch },
            { id: 'simulate', title: t('preview'), icon: FlaskConical },
          ]}
        />
        {draft && (
          <Button small kind="ghost" icon={RotateCcw} onClick={() => openDiscard(true)}>
            {t('discard')}
          </Button>
        )}
      </div>
      {draft && (
        <Notice tone="amber">{t(active.version === draft.base ? 'unsaved' : 'versionConflict')}</Notice>
      )}
      {tab === 'simulate' ? (
        <Preview initial={viewRule} draft={draft?.rules} />
      ) : (
        <>
          <Panel
            className="rule-panel"
            title={
              <>
                {t('policy')} <span className="tag">v{active.version}</span>
              </>
            }
            extra={
              canEdit && (
                <Button small icon={Plus} onClick={() => setEditing(-1)}>
                  {t('newRule')}
                </Button>
              )
            }
          >
            {rules.map((r, i) => {
              const last = i === rules.length - 1
              const app = data.apps.find((a) => a.id === r.app_id)
              return (
                <div className="rule-row" key={i}>
                  <span className="rule-index">{String(i + 1).padStart(2, '0')}</span>
                  <div className="rule-left">
                    <h3>{r.name}</h3>
                    <p className="sub">
                      {last ? t('defaultRule') : [app?.name, r.domain].filter(Boolean).join(' · ')}
                    </p>
                  </div>
                  <MoveRight className="muted rule-arrow" />
                  <div className="rule-dest">
                    <div className="rule-path">
                      {r.targets.length ? (
                        r.targets.map((item, index) => {
                          const p = data.providers.find((p) => p.id === item.id)
                          return (
                            <span key={item.id}>
                              {index > 0 && r.strategy === 'priority' && <ChevronRight />}
                              {p ? (
                                <span className="target">
                                  <ProviderIcon item={p} small />
                                  {p.name}
                                  {r.strategy === 'weighted' && <b>×{item.weight}</b>}
                                </span>
                              ) : (
                                t('removedProvider')
                              )}
                            </span>
                          )
                        })
                      ) : (
                        <span className="tag">{t('allChannels')}</span>
                      )}
                    </div>
                    <p className="sub">
                      {t(r.strategy)} · {span(r.ttl)}
                    </p>
                  </div>
                  <div className="rule-actions">
                    {canEdit && !last && (
                      <Order index={i} n={rules.length - 1} go={(to) => change(move(rules, i, to))} />
                    )}
                    <IconButton
                      label={t('runPreview')}
                      icon={CirclePlay}
                      onClick={() => startPreview(r)}
                    />
                    {canEdit && (
                      <IconButton icon={Pencil} label={t('editRule')} onClick={() => setEditing(i)} />
                    )}
                    {canEdit && !last && (
                      <IconButton
                        icon={Trash2}
                        label={t('removeRule')}
                        onClick={() => change(rules.filter((_, j) => j !== i))}
                      />
                    )}
                  </div>
                </div>
              )
            })}
          </Panel>
          <div className="sub note-line">
            <RouteIcon />
            {t('defaultHint')}
          </div>
        </>
      )}
      {editing !== undefined && (
        <RuleEditor
          rule={rules[editing]}
          idx={editing}
          rules={rules}
          save={(r) => {
            const next = [...rules]
            if (editing === -1) next.splice(next.length - 1, 0, r)
            else next[editing] = r
            change(next)
            setEditing(undefined)
          }}
          close={() => setEditing(undefined)}
        />
      )}
      {discard && (
        <Confirm
          title={t('discard')}
          description={t('discardHint')}
          danger
          onCancel={() => openDiscard(false)}
          onYes={() => {
            openDiscard(false)
            setDraft(undefined)
          }}
        />
      )}
      {publish && draft && (
        <Modal
          title={t('changes')}
          wide
          onClose={() => openPublish(false)}
          footer={
            <>
              <Button
                onClick={() => {
                  openPublish(false)
                  startPreview()
                }}
                icon={FlaskConical}
              >
                {t('simulateDraft')}
              </Button>
              <Button
                pending={save.isPending}
                disabled={!check.data || check.isError || draft.base !== active.version}
                kind="primary"
                onClick={() => deploy()}
              >
                {t('publish')}
                <ArrowRight />
              </Button>
            </>
          }
        >
          <Notice>{t('publishNote')}</Notice>
          {check.isError ? (
            <ErrorBox error={check.error} retry={check.refetch} />
          ) : check.data ? (
            <Impact report={check.data} />
          ) : (
            <Loading rows={2} />
          )}
          <div className="two-col">
            {[active.rules, draft.rules].map((rs, i) => (
              <div className="stack" key={i}>
                <h3>{t(i ? 'changedRules' : 'publishedRules')}</h3>
                {rs.map((r, j) => (
                  <SummaryRow key={j} rule={r} />
                ))}
              </div>
            ))}
          </div>
          <Input
            label={t('changeNote')}
            placeholder={t('optional')}
            value={note}
            maxLength={180}
            onChange={(e) => setDraft({ ...draft, note: e.target.value })}
          />
        </Modal>
      )}
      {history && (
        <Modal title={t('history')} drawer onClose={() => openHistory(false)}>
          {previous.isError ? (
            <ErrorBox error={previous.error} retry={previous.refetch} />
          ) : !previous.data ? (
            <Loading />
          ) : (
            previous.data.map((v) => (
              <div className="history-entry stack" key={v.version}>
                <div className="row">
                  <h3>
                    v{v.version} · {v.note === 'initial' ? t('initial') : v.note || v.actor}
                  </h3>
                  {v.version === active.version ? (
                    <Status status="ready" dot>
                      {t('published')}
                    </Status>
                  ) : (
                    canEdit && (
                      <Button small icon={RotateCcw} disabled={!!draft} onClick={() => setRollback(v)}>
                        {t('rollback')}
                      </Button>
                    )
                  )}
                </div>
                <p className="sub">
                  {stamp(v.created_at, zone)} · {v.actor}
                </p>
                {v.rules.map((r, i) => (
                  <SummaryRow key={i} rule={r} />
                ))}
              </div>
            ))
          )}
        </Modal>
      )}
      {rollback && (
        <Confirm
          title={t('rollback') + ' · v' + rollback.version}
          description={t('rollbackNote')}
          onCancel={() => setRollback(undefined)}
          onYes={() => deploy(rollback)}
          pending={save.isPending}
        />
      )}
    </>
  )
}
