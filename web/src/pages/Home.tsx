import { useState } from 'react'
import {
  ArrowRight,
  CalendarDays,
  Check,
  ChevronRight,
  Globe2,
  KeyRound,
  Send,
  Server,
  ShieldCheck,
  Wallet,
} from 'lucide-react'
import { useText, num, stamp, cost } from '../locales'
import type { Summary, TrendRange } from '../types'
import { navigate, useWorkspace } from '../context'
import { useData, useAction } from '../api'
import {
  Button,
  Empty,
  ErrorBox,
  Field,
  Head,
  Input,
  Jump,
  Loading,
  Meter,
  Modal,
  Notice,
  Panel,
  ProviderIcon,
  Select,
  Status,
} from '../components/ui'
import { Stats, Traffic, Share } from '../components/charts'
import { MailRows } from './Messages'

function Period({ range, setRange }: { range: TrendRange; setRange: (v: TrendRange) => void }) {
  const t = useText()
  return (
    <span className="period-control">
      <CalendarDays />
      <Select
        value={range}
        aria-label={t('periodLabel')}
        onChange={(e) => setRange(e.target.value as TrendRange)}
      >
        {['1h', '24h', '7d', '30d'].map((k) => (
          <option key={k} value={k}>
            {t(k)}
          </option>
        ))}
      </Select>
    </span>
  )
}
function Tutorial() {
  const t = useText(),
    { data, isAdmin, showTest } = useWorkspace()
  const steps = [
    {
      title: 'addDomain',
      icon: Globe2,
      click: () => navigate('domains', { add: 1 }),
      active: data.domains.some((x) => x.enabled),
    },
    {
      title: 'addProvider',
      icon: Server,
      click: () => navigate('providers', { add: 1 }),
      active: data.providers.some((x) => x.enabled),
    },
    {
      title: 'addApp',
      icon: KeyRound,
      click: () => navigate('apps', { add: 1 }),
      active: data.apps.some((x) => x.enabled),
    },
    { title: 'testSend', icon: Send, click: showTest, active: false },
  ]
  const count = steps.filter((s) => s.active).length
  return (
    <Panel className="tutorial">
      <div className="row">
        <div>
          <h2>{t('firstTitle')}</h2>
          <p className="sub">{t('firstHint')}</p>
        </div>
        <span className="progress-num">{count} / 4</span>
      </div>
      <div className="tutorial-items">
        {steps.map(({ title, icon: Icon, click, active }, i) => (
          <button
            type="button"
            className={active ? 'complete-step' : ''}
            key={title}
            onClick={click}
            disabled={!isAdmin || (i === 2 && !steps[0].active) || (i === 3 && count < 3)}
          >
            <span>{active ? <Check /> : <Icon />}</span>
            {t(title)}
            <ChevronRight />
          </button>
        ))}
      </div>
      <Button kind="link" onClick={() => navigate('docs')}>
        {t('docsLink')}
        <ArrowRight />
      </Button>
    </Panel>
  )
}
export function Home() {
  const t = useText(),
    { showTest, isAdmin, data, demo, zone } = useWorkspace()
  const [range, setRange] = useState<TrendRange>('24h')
  const query = useData<Summary>('overview?range=' + range, { interval: 30000 })
  const report = query.data
  const missing =
    !data.domains.some((x) => x.enabled) ||
    !data.apps.some((x) => x.enabled) ||
    !data.providers.some((x) => x.enabled)
  return (
    <>
      <Head
        title={t('home')}
        subtitle={
          report && (
            <span className="update-time">
              {t('updatedAt', { time: stamp(report.to, zone, 'clock') })}
              <i />
              {zone}
            </span>
          )
        }
      >
        <Period range={range} setRange={setRange} />
        {isAdmin && (
          <Button kind="primary" icon={Send} onClick={showTest}>
            {t('testSend')}
          </Button>
        )}
      </Head>
      {isAdmin &&
        (missing ||
          (report &&
            report.current.total === 0 &&
            report.previous.total === 0 &&
            data.routes.version === 1)) && <Tutorial />}
      {!demo && isAdmin && !data.smtp_tls && !data.smtp_local && (
        <Notice tone="amber">{t('networkWarn')}</Notice>
      )}
      {query.isError ? (
        <ErrorBox error={query.error} retry={query.refetch} />
      ) : !report ? (
        <Loading rows={7} />
      ) : (
        <>
          <Stats report={report} />
          <div className="analytics">
            <Traffic range={range} data={report.series} />
            <Share report={report} />
          </div>
          <Panel title={t('recent')} extra={<Jump to="messages" />} className="recent">
            <MailRows items={report.recent.slice(0, 5)} short />
          </Panel>
        </>
      )}
    </>
  )
}
export function TestMessage({ onClose, appID }: { onClose: () => void; appID?: string }) {
  const t = useText(),
    { data, demo } = useWorkspace()
  const enabled = data.apps.filter(
    (a) => a.enabled && data.domains.some((d) => a.domains.includes(d.name) && d.enabled),
  )
  const [app, setApp] = useState(enabled.find((a) => a.id === appID) || enabled[0])
  const domains = data.domains.filter((d) => d.enabled && app?.domains.includes(d.name))
  const [domain, setDomain] = useState(domains[0]?.name)
  const [result, setResult] = useState('')
  const send = useAction()
  if (!app || !data.providers.some((p) => p.enabled))
    return (
      <Modal title={t('testSend')} onClose={onClose}>
        <Empty title={t('notReady')} icon={ShieldCheck}>
          <Button
            kind="primary"
            onClick={() => {
              onClose()
              navigate('home')
            }}
          >
            {t('goSetup')}
          </Button>
        </Empty>
      </Modal>
    )
  if (result)
    return (
      <Modal title={t('testSubmitted')} onClose={onClose}>
        <Notice tone="green">
          {t('messageId')}
          <br />
          <span className="mono">{result}</span>
        </Notice>
        <Button
          kind="primary"
          onClick={() => {
            onClose()
            navigate('messages', { q: result })
          }}
        >
          {t('viewTrace')}
          <ArrowRight />
        </Button>
      </Modal>
    )
  return (
    <Modal
      title={t('testSend')}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>{t('cancel')}</Button>
          <Button form="test" type="submit" kind="primary" pending={send.isPending} icon={Send}>
            {t('send')}
          </Button>
        </>
      }
    >
      <Notice tone={demo ? 'blue' : 'amber'}>{t(demo ? 'demoDetail' : 'testHint')}</Notice>
      <form
        id="test"
        className="form-grid"
        onSubmit={(e) => {
          e.preventDefault()
          const form = new FormData(e.currentTarget)
          send.mutate(
            {
              path: 'test',
              quiet: true,
              data: {
                app_id: app.id,
                from: form.get('from') + '@' + domain,
                to: [form.get('to')],
                subject: form.get('subject'),
                text: form.get('body'),
              },
            },
            { onSuccess: (r) => setResult(String(r.id)) },
          )
        }}
      >
        <Field label={t('app')} wide>
          <Select
            aria-label={t('app')}
            value={app.id}
            onChange={(e) => {
              const chosen = enabled.find((a) => a.id === e.target.value)!
              setApp(chosen)
              setDomain(data.domains.find((d) => d.enabled && chosen.domains.includes(d.name))!.name)
            }}
          >
            {enabled.map((a) => (
              <option value={a.id} key={a.id}>
                {a.name}
              </option>
            ))}
          </Select>
        </Field>
        <Input label={t('fromLocal')} name="from" required defaultValue="noreply" pattern="[^@ ]+" />
        <Field label={t('sender')}>
          <Select aria-label={t('sender')} value={domain} onChange={(e) => setDomain(e.target.value)}>
            {domains.map((d) => (
              <option key={d.name} value={d.name}>
                @{d.name}
              </option>
            ))}
          </Select>
        </Field>
        <Input
          type="email"
          label={t('recipient')}
          name="to"
          required
          wide
          placeholder="you@example.net"
          defaultValue={demo ? 'test@example.net' : ''}
        />
        <Input
          label={t('subject')}
          name="subject"
          wide
          required
          maxLength={180}
          defaultValue={t('testSubject')}
        />
        <Field label={t('content')} wide>
          <textarea name="body" className="input" rows={4} required defaultValue={t('testContent')} />
        </Field>
      </form>
    </Modal>
  )
}
export function Usage() {
  const t = useText(),
    { data } = useWorkspace()
  const [range, setRange] = useState<TrendRange>('30d')
  const {
    data: report,
    error,
    refetch,
  } = useData<Summary>('overview?range=' + range, { interval: 30000 })
  const budget = data.settings.budget_usd
  return (
    <>
      <Head title={t('usage')} subtitle={t('costNote')}>
        <Period range={range} setRange={setRange} />
      </Head>
      {error ? (
        <ErrorBox error={error} retry={refetch} />
      ) : !report ? (
        <Loading />
      ) : (
        <>
          <div className="usage-top">
            <Panel title={t('estimate')} extra={<Wallet />}>
              <strong>{cost(report.current.cost_micros)}</strong>
              <p className="sub">
                {num(report.current.accepted)} {t('mailUnit')}
              </p>
            </Panel>
            <Panel title={t('monthSpend')} extra={<Jump to="settings">{t('budget')}</Jump>}>
              <strong>
                {cost(report.month_cost)} <small>/ {budget ? cost(budget * 1e6) : t('unlimited')}</small>
              </strong>
              <Meter value={report.month_cost} max={budget * 1e6} label={t('budget')} />
            </Panel>
          </div>
          <Panel title={t('usageByProvider')}>
            <div className="table-wrap">
              <table className="data-table">
                <thead>
                  <tr>
                    <th>{t('provider')}</th>
                    <th>{t('status')}</th>
                    <th>{t('totalAccepted')}</th>
                    <th>{t('unitPrice')}</th>
                    <th>{t('estimate')}</th>
                  </tr>
                </thead>
                <tbody>
                  {report.by_provider.map((row) => {
                    const p = data.providers.find((p) => p.id === row.provider_id)
                    return (
                      <tr key={row.provider_id}>
                        <td>
                          {p ? (
                            <span className="provider-label">
                              <ProviderIcon item={p} small />
                              {p.name}
                            </span>
                          ) : (
                            t('removedProvider')
                          )}
                        </td>
                        <td>{p && <Status status={p.state} />}</td>
                        <td>{num(row.accepted)}</td>
                        <td>{p ? cost(p.config.cost_micros * 1000) : '—'}</td>
                        <td>{cost(row.cost_micros)}</td>
                      </tr>
                    )
                  })}
                </tbody>
              </table>
            </div>
            {!report.by_provider.length && <Empty title={t('noVolume')} />}
          </Panel>
        </>
      )}
    </>
  )
}
