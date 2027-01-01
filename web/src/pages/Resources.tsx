import { useState, type FormEvent } from 'react'
import {
  Activity,
  ArrowRight,
  Box,
  Check,
  Ellipsis,
  FlaskConical,
  Globe2,
  KeyRound,
  Mail,
  PauseCircle,
  Pencil,
  Play,
  Plus,
  RefreshCw,
  Route as RouteIcon,
  Server,
  Trash2,
  Unplug,
} from 'lucide-react'
import { toast } from 'sonner'
import { useAction } from '../api'
import { navigate, useWorkspace } from '../context'
import { num, stamp, useText } from '../locales'
import type { App, Channel, Domain, Provider } from '../types'
import {
  Button,
  Confirm,
  Copy,
  Dropdown,
  Empty,
  Field,
  Head,
  IconButton,
  Input,
  Meter,
  Modal,
  Notice,
  NumberInput,
  Panel,
  ProviderIcon,
  Segmented,
  Select,
  Status,
  Toggle,
  type MenuOption,
} from '../components/ui'
import { TestMessage } from './Home'
const defaults: Channel = {
  host: '',
  port: 587,
  tls: 'starttls',
  username: '',
  priority: 10,
  domains: [],
  per_second: 0,
  per_minute: 0,
  per_hour: 0,
  per_day: 0,
  per_month: 0,
  reset_day: 1,
  timezone: 'UTC',
  concurrency: 8,
  cost_micros: 0,
  utf8: false,
}
const presets = [
  ['custom', '', ''],
  ['Amazon SES', 'email-smtp.us-east-1.amazonaws.com', ''],
  ['Resend', 'smtp.resend.com', 'resend'],
  ['Mailgun', 'smtp.mailgun.org', ''],
  ['Postmark', 'smtp.postmarkapp.com', ''],
  ['SendGrid', 'smtp.sendgrid.net', 'apikey'],
  ['SMTP2GO', 'mail.smtp2go.com', ''],
]
export function ZoneField({ value, set }: { value: string; set: (v: string) => void }) {
  const t = useText()
  const zones = Array.from(
    new Set([
      'UTC',
      'Asia/Shanghai',
      'Asia/Tokyo',
      'America/New_York',
      'Europe/London',
      value,
      ...(Intl.supportedValuesOf ? Intl.supportedValuesOf('timeZone') : []),
    ]),
  )
  return (
    <Field label={t('timezone')}>
      <Select value={value} onChange={(e) => set(e.target.value)}>
        {zones.map((z) => (
          <option key={z}>{z}</option>
        ))}
      </Select>
    </Field>
  )
}
function DomainPicker({
  value,
  set,
  all,
}: {
  value: string[]
  set: (v: string[]) => void
  all?: boolean
}) {
  const t = useText(),
    { data } = useWorkspace()
  return (
    <fieldset className="choices span2">
      <legend className="field-name">{t('assignDomain')}</legend>
      {all && (
        <label className={!value.length ? 'chosen' : ''}>
          <input type="checkbox" checked={!value.length} onChange={() => set([])} />
          {t('allDomains')}
        </label>
      )}
      {data.domains.map((d) => (
        <label key={d.name} className={value.includes(d.name) ? 'chosen' : ''}>
          <input
            type="checkbox"
            checked={value.includes(d.name)}
            disabled={!d.enabled && !value.includes(d.name)}
            onChange={(e) =>
              set(e.target.checked ? [...value, d.name] : value.filter((item) => item !== d.name))
            }
          />
          {d.name}
          {!d.enabled && ' · ' + t('disabled')}
        </label>
      ))}
    </fieldset>
  )
}
function ProviderEditor({ item, close }: { item?: Provider; close: () => void }) {
  const t = useText(),
    { data } = useWorkspace()
  const save = useAction()
  const [cfg, set] = useState<Channel>(
    item?.config || {
      ...defaults,
      priority: Math.max(0, ...data.providers.map((p) => p.config.priority)) + 10,
    },
  )
  const [name, setName] = useState(item?.name || '')
  const [enabled, setEnabled] = useState(item?.enabled ?? true)
  const [preset, setPreset] = useState(0)
  const [secret, setSecret] = useState('')
  const [cost, setCost] = useState(String(cfg.cost_micros / 1000))
  const [intent, setIntent] = useState(false)
  const changed =
    !!item && (['host', 'port', 'tls', 'username'] as const).some((k) => cfg[k] !== item.config[k])
  const submit = () => {
    setIntent(false)
    save.mutate(
      {
        path: 'providers',
        data: {
          id: item?.id,
          revision: item?.revision,
          name,
          config: { ...cfg, cost_micros: Math.round(Number(cost) * 1000) },
          secret,
          enabled,
        },
      },
      { onSuccess: close },
    )
  }
  function onSubmit(e: FormEvent) {
    e.preventDefault()
    if (item?.enabled && !enabled) {
      setIntent(true)
      return
    }
    submit()
  }
  return (
    <>
      <Modal
        wide
        title={t(item ? 'editProvider' : 'newProvider')}
        onClose={close}
        footer={
          <>
            <Button onClick={close}>{t('cancel')}</Button>
            <Button form="provider-form" type="submit" kind="primary" pending={save.isPending}>
              {t(item ? 'save' : 'addProvider')}
            </Button>
          </>
        }
      >
        <form className="form-grid" id="provider-form" onSubmit={onSubmit}>
          {!item && (
            <Field label={t('preset')} wide>
              <Select
                value={preset}
                onChange={(e) => {
                  const n = Number(e.target.value)
                  const [brand, host, username] = presets[n]
                  setPreset(n)
                  setName(n ? brand : '')
                  set({ ...cfg, host, username, tls: 'starttls', port: 587 })
                  setSecret('')
                }}
              >
                {presets.map(([key], i) => (
                  <option key={i} value={i}>
                    {i ? key : t('custom')}
                  </option>
                ))}
              </Select>
            </Field>
          )}
          <Input
            label={t('channelName')}
            required
            maxLength={80}
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="Amazon SES"
          />
          <Input
            label={t('host')}
            autoComplete="off"
            required
            value={cfg.host}
            onChange={(e) => set({ ...cfg, host: e.target.value })}
            placeholder="smtp.example.com"
          />
          <NumberInput
            label={t('port')}
            min={1}
            max={65535}
            value={cfg.port}
            onValue={(v) => set({ ...cfg, port: v })}
          />
          <Field label={t('protocol')}>
            <Select
              value={cfg.tls}
              onChange={(e) => {
                const tls = e.target.value as Channel['tls']
                const port =
                  cfg.port === 587 && tls === 'tls'
                    ? 465
                    : cfg.port === 465 && tls === 'starttls'
                      ? 587
                      : cfg.port
                set({ ...cfg, tls, port })
              }}
            >
              <option value="starttls">STARTTLS</option>
              <option value="tls">TLS / SSL</option>
              {(data.smtp_local || cfg.tls === 'plain') && <option value="plain">{t('plain')}</option>}
            </Select>
          </Field>
          <Input
            label={t('username')}
            value={cfg.username}
            onChange={(e) => set({ ...cfg, username: e.target.value })}
            autoComplete="off"
            placeholder={t('optional')}
          />
          <Input
            label={t('smtpPass')}
            type="password"
            value={secret}
            onChange={(e) => setSecret(e.target.value)}
            autoComplete="new-password"
            required={!!cfg.username && (changed || !item?.has_secret)}
            disabled={!cfg.username}
            hint={item?.has_secret ? t('keepPass') : undefined}
          />
          <DomainPicker value={cfg.domains || []} set={(v) => set({ ...cfg, domains: v })} all />
          <hr className="span2" />
          <div className="span2">
            <h3>{t('limits')}</h3>
            <p className="sub">{t('limitsInfo')}</p>
          </div>
          {(
            ['per_second', 'per_minute', 'per_hour', 'per_day', 'per_month', 'concurrency'] as const
          ).map((k) => (
            <NumberInput
              key={k}
              label={t(k)}
              max={k === 'concurrency' ? 500 : 1000000000}
              min={k === 'concurrency' ? 1 : 0}
              value={cfg[k]}
              onValue={(n) => set({ ...cfg, [k]: n })}
            />
          ))}
          <NumberInput
            label={t('billingStart')}
            min={1}
            max={28}
            value={cfg.reset_day}
            onValue={(n) => set({ ...cfg, reset_day: n })}
          />
          <ZoneField value={cfg.timezone} set={(v) => set({ ...cfg, timezone: v })} />
          <Input
            label={t('unitPrice')}
            value={cost}
            type="number"
            step=".001"
            min={0}
            max={1000000}
            onChange={(e) => setCost(e.target.value)}
            required
          />
          <Input
            label={t('priority')}
            value={cfg.priority}
            type="number"
            min={0}
            max={100000}
            hint={t('priorityHint')}
            onChange={(e) => set({ ...cfg, priority: Number(e.target.value) })}
            required
          />
          <Toggle
            label={t('supportUtf8')}
            checked={cfg.utf8}
            onChange={(v) => set({ ...cfg, utf8: v })}
          />
          <Toggle label={t('enable')} checked={enabled} onChange={setEnabled} />
        </form>
      </Modal>
      {intent && (
        <Confirm
          title={t('disable')}
          description={t('confirmDisable')}
          onCancel={() => setIntent(false)}
          onYes={submit}
        />
      )}
    </>
  )
}
export function Providers() {
  const t = useText(),
    { data, isAdmin, canEdit, query, patch } = useWorkspace()
  const [editing, setEditing] = useState<Provider>()
  const [filter, setFilter] = useState('all')
  const [intent, setIntent] = useState<{ item: Provider; action: string }>()
  const [testing, setTesting] = useState('')
  const save = useAction()
  const picked = data.providers.filter(
    (p) => filter === 'all' || (filter === 'enabled' ? p.enabled : !p.enabled),
  )
  const close = () => {
    setEditing(undefined)
    if (query.has('add')) patch({ add: undefined }, true)
  }
  function run(p: Provider, action: string) {
    setTesting(p.id)
    save.mutate(
      { path: 'providers/' + p.id + '/' + action, quiet: action === 'test' },
      {
        onSuccess: (r) => {
          if (action === 'test') {
            if (r.ok)
              toast.success(
                t('connectionOk', { time: Number(r.latency_ms) }) + (r.sandbox ? ' · ' + t('demo') : ''),
              )
            else
              toast.error(
                t('connectionFailed', {
                  reason: t(String(r.reason)) + (r.smtp_code ? ' · ' + r.smtp_code : ''),
                }),
              )
          }
          setIntent(undefined)
        },
        onSettled: () => setTesting(''),
      },
    )
  }
  function menu(p: Provider) {
    const list: MenuOption[] = []
    if (isAdmin) list.push({ title: t('edit'), icon: Pencil, onSelect: () => setEditing(p) })
    list.push({
      title: t('messages'),
      icon: Mail,
      onSelect: () => navigate('messages', { provider: p.id }),
    })
    if (canEdit) {
      list.push({
        title: t('reset'),
        icon: RefreshCw,
        onSelect: () => setIntent({ item: p, action: 'reset' }),
      })
      list.push({
        title: t(p.enabled ? 'disable' : 'enable'),
        icon: p.enabled ? PauseCircle : Play,
        onSelect: () => setIntent({ item: p, action: p.enabled ? 'disable' : 'enable' }),
      })
    }
    if (isAdmin && !p.enabled)
      list.push({
        title: t('delete'),
        icon: Trash2,
        danger: true,
        separator: true,
        onSelect: () => setIntent({ item: p, action: 'delete' }),
      })
    return list
  }
  const add = () => patch({ add: 1 })
  return (
    <>
      <Head title={t('providers')} subtitle={t('providerDesc')}>
        <Button icon={RouteIcon} onClick={() => navigate('routes', { tab: 'simulate' })}>
          {t('preview')}
        </Button>
        {isAdmin && (
          <Button kind="primary" icon={Plus} onClick={add}>
            {t('addProvider')}
          </Button>
        )}
      </Head>
      {data.providers.length > 0 && (
        <div className="row wrap-row">
          <Segmented
            items={['all', 'enabled', 'disabled'].map((id) => ({ id, title: t(id) }))}
            value={filter}
            set={setFilter}
            label={t('status')}
          />
          <span className="sub">
            {t('enabledTotal')} · {data.providers.filter((p) => p.state === 'ready').length} /{' '}
            {data.providers.length}
          </span>
        </div>
      )}
      {picked.length === 0 ? (
        <Panel>
          <Empty
            title={t(data.providers.length ? 'noResults' : 'emptyProvider')}
            hint={t('emptyProviderHint')}
            icon={Server}
          >
            {isAdmin && (
              <Button kind="primary" onClick={add} icon={Plus}>
                {t('addProvider')}
              </Button>
            )}
          </Empty>
        </Panel>
      ) : (
        <div className="provider-grid">
          {picked.map((p) => (
            <Panel className="provider-card" key={p.id}>
              <div className="row card-title">
                <ProviderIcon item={p} />
                <div>
                  <h2>{p.name}</h2>
                  <span className="mono">
                    {p.config.host}:{p.config.port}
                  </span>
                </div>
                <Dropdown
                  trigger={
                    <button className="icon-btn" aria-label={t('more') + ' ' + p.name}>
                      <Ellipsis />
                    </button>
                  }
                  options={menu(p)}
                />
              </div>
              <div className="row">
                <Status status={p.state} dot />
                <span className="tag">
                  {p.config.tls.toUpperCase()} · {t('priority')} {p.config.priority}
                </span>
              </div>
              <div className="provider-usage">
                <div className="row">
                  <span>{t('monthQuota')}</span>
                  <b>
                    {num(p.used.month)}{' '}
                    <span>/ {p.config.per_month ? num(p.config.per_month) : '∞'}</span>
                  </b>
                </div>
                <Meter value={p.used.month} max={p.config.per_month} label={t('monthQuota')} />
              </div>
              <div className="mini-stats">
                <div>
                  <small>{t('avgResponse')}</small>
                  <strong>{p.latency_ms ? p.latency_ms + ' ms' : '—'}</strong>
                </div>
                <div>
                  <small>{t('concurrent')}</small>
                  <strong>
                    {p.used.concurrent} / {p.config.concurrency}
                  </strong>
                </div>
                <div>
                  <small>{t('minuteQuota')}</small>
                  <strong>{num(p.used.minute)}</strong>
                </div>
              </div>
              {p.last_error && (
                <Notice tone="amber">{t('connectionFailed', { reason: t(p.last_error) })}</Notice>
              )}
              {isAdmin && (
                <div className="card-actions">
                  <Button
                    small
                    pending={testing === p.id && save.isPending}
                    disabled={save.isPending}
                    icon={Unplug}
                    onClick={() => run(p, 'test')}
                  >
                    {t('connectionTest')}
                  </Button>
                  <Button small kind="ghost" icon={Pencil} onClick={() => setEditing(p)}>
                    {t('edit')}
                  </Button>
                </div>
              )}
            </Panel>
          ))}
        </div>
      )}
      {!!data.providers.length && (
        <p className="sub note-line">
          <Activity />
          {t('localQuota')}
        </p>
      )}
      {isAdmin && (editing || query.has('add')) && <ProviderEditor item={editing} close={close} />}
      {intent && (
        <Confirm
          title={t(intent.action) + ' · ' + intent.item.name}
          description={t(
            (
              {
                delete: 'confirmRemove',
                reset: 'confirmReset',
                disable: 'confirmDisable',
                enable: 'confirmEnable',
              } as Record<string, string>
            )[intent.action],
          )}
          pending={save.isPending}
          danger={['disable', 'delete'].includes(intent.action)}
          onYes={() => run(intent.item, intent.action)}
          onCancel={() => setIntent(undefined)}
        />
      )}
    </>
  )
}

function DomainEditor({ item, close }: { item?: Domain; close: () => void }) {
  const t = useText(),
    save = useAction()
  const [name, setName] = useState(item?.name || '')
  const [selector, setSelector] = useState(item?.selector || 'default')
  const [enabled, setEnabled] = useState(item?.enabled ?? true)
  const [confirm, setConfirm] = useState(false)
  const submit = () => {
    setConfirm(false)
    save.mutate({ path: 'domains', data: { name, enabled, selector } }, { onSuccess: close })
  }
  return (
    <>
      <Modal
        title={t(item ? 'editDomain' : 'addDomain')}
        onClose={close}
        footer={
          <>
            <Button onClick={close}>{t('cancel')}</Button>
            <Button form="domain" kind="primary" type="submit" pending={save.isPending}>
              {t(item ? 'save' : 'addDomain')}
            </Button>
          </>
        }
      >
        <form
          id="domain"
          className="stack"
          onSubmit={(e) => {
            e.preventDefault()
            if (item?.enabled && !enabled) setConfirm(true)
            else submit()
          }}
        >
          <Input
            label={t('domain')}
            required
            value={name}
            disabled={!!item}
            onChange={(e) => setName(e.target.value)}
            placeholder="example.com"
          />
          <Input
            label={t('selector')}
            required
            value={selector}
            onChange={(e) => setSelector(e.target.value)}
            maxLength={63}
          />
          <Toggle label={t('enable')} checked={enabled} onChange={setEnabled} />
          <Notice>{t('dnsHint')}</Notice>
        </form>
      </Modal>
      {confirm && (
        <Confirm
          title={t('disable')}
          description={t('disableDomain')}
          onYes={submit}
          onCancel={() => setConfirm(false)}
          danger
        />
      )}
    </>
  )
}
export function Domains() {
  const { data, isAdmin, canEdit, zone, patch, query } = useWorkspace()
  const t = useText(),
    save = useAction()
  const [editing, edit] = useState<Domain>()
  const close = () => {
    edit(undefined)
    if (query.has('add')) patch({ add: undefined }, true)
  }
  return (
    <>
      <Head title={t('domains')} subtitle={t('domainHint')}>
        {isAdmin && (
          <Button kind="primary" icon={Plus} onClick={() => patch({ add: 1 })}>
            {t('addDomain')}
          </Button>
        )}
      </Head>
      {data.domains.length === 0 ? (
        <Panel>
          <Empty title={t('noDomains')} icon={Globe2} hint={t('domainHint')} />
        </Panel>
      ) : (
        <div className="domain-list">
          {data.domains.map((item) => (
            <Panel key={item.name} className="domain-card">
              <div className="resource-label">
                <span className="resource-symbol">
                  <Globe2 />
                </span>
                <div>
                  <h3>{item.name}</h3>
                  <span className="sub">
                    {t('selector')} · {item.selector}
                  </span>
                </div>
                <Status status={item.enabled ? 'enabled' : 'disabled'} dot />
              </div>
              <div className="dns-records">
                {['spf', 'dkim', 'dmarc'].map((k) => (
                  <div key={k}>
                    <small>{k.toUpperCase()}</small>
                    <Status dot status={item.records[k] || 'unchecked'} />
                  </div>
                ))}
              </div>
              <div className="stack">
                <span className="sub">
                  {t('checked')} · {stamp(item.checked_at, zone, 'date')}
                </span>
                <div className="actions">
                  {canEdit && (
                    <Button
                      small
                      icon={RefreshCw}
                      pending={
                        save.isPending && save.variables?.path === 'domains/' + item.name + '/check'
                      }
                      disabled={save.isPending}
                      onClick={() =>
                        save.mutate(
                          { path: 'domains/' + item.name + '/check', quiet: true },
                          { onSuccess: () => toast.success(t('dnsChecked')) },
                        )
                      }
                    >
                      {t('dnsCheck')}
                    </Button>
                  )}
                  {isAdmin && <IconButton icon={Pencil} label={t('edit')} onClick={() => edit(item)} />}
                </div>
              </div>
            </Panel>
          ))}
        </div>
      )}
      <Notice>{t('dnsHint')}</Notice>
      {isAdmin && (editing || query.has('add')) && <DomainEditor item={editing} close={close} />}
    </>
  )
}
export function SecretBox({ label, value }: { label: string; value: string }) {
  return (
    <div className="secret-box">
      <span className="sub">{label}</span>
      <div className="row">
        <span className="mono">{value}</span>
        <Copy value={value} />
      </div>
    </div>
  )
}
function AppEditor({
  item,
  close,
  onKeys,
}: {
  item?: App
  close: () => void
  onKeys: (keys: Record<string, unknown>) => void
}) {
  const { data } = useWorkspace()
  const t = useText(),
    save = useAction()
  const [enabled, setEnabled] = useState(item?.enabled ?? true)
  const [name, setName] = useState(item?.name || '')
  const [domains, setDomains] = useState(
    item?.domains ||
      data.domains
        .filter((d) => d.enabled)
        .slice(0, 1)
        .map((d) => d.name),
  )
  const [priority, setPriority] = useState(item?.priority ?? 1)
  const [cidrs, setCidrs] = useState(item?.cidrs.join(', ') || '')
  const [limit, setLimit] = useState(item?.per_day || 0)
  const [confirm, setConfirm] = useState(false)
  const submit = () => {
    setConfirm(false)
    save.mutate(
      {
        path: 'apps',
        data: {
          id: item?.id,
          name,
          domains,
          enabled,
          cidrs: cidrs.split(/[,\s]+/).filter(Boolean),
          per_day: limit,
          priority,
        },
        quiet: !item,
      },
      {
        onSuccess: (r) => {
          close()
          if (r.api_key) onKeys(r)
        },
      },
    )
  }
  return (
    <>
      <Modal
        title={t(item ? 'editApp' : 'addApp')}
        onClose={close}
        footer={
          <>
            <Button onClick={close}>{t('cancel')}</Button>
            <Button
              kind="primary"
              form="app"
              type="submit"
              pending={save.isPending}
              disabled={!domains.length}
            >
              {t(item ? 'save' : 'addApp')}
            </Button>
          </>
        }
      >
        <form
          id="app"
          className="form-grid"
          onSubmit={(e) => {
            e.preventDefault()
            if (item?.enabled && !enabled) setConfirm(true)
            else submit()
          }}
        >
          <Input
            label={t('appName')}
            wide
            required
            value={name}
            onChange={(e) => setName(e.target.value)}
            maxLength={80}
            placeholder="Storefront"
          />
          <DomainPicker value={domains} set={setDomains} />
          <Input
            label={t('cidrs')}
            hint={t('cidrsNote')}
            wide
            value={cidrs}
            onChange={(e) => setCidrs(e.target.value)}
            placeholder="10.0.0.0/8, 192.168.0.0/16"
          />
          <Field label={t('priority')}>
            <Select value={priority} onChange={(e) => setPriority(Number(e.target.value))}>
              {['low', 'normal', 'high'].map((k, i) => (
                <option value={i} key={k}>
                  {t(k)}
                </option>
              ))}
            </Select>
          </Field>
          <Input
            type="number"
            label={t('dayQuota')}
            required
            min={0}
            max={1000000000}
            value={limit}
            onChange={(e) => setLimit(Number(e.target.value))}
            hint={t('limitsHint')}
          />
          <Toggle label={t('enable')} checked={enabled} onChange={setEnabled} />
        </form>
      </Modal>
      {confirm && (
        <Confirm
          title={t('disable')}
          description={t('disableApp')}
          danger
          onCancel={() => setConfirm(false)}
          onYes={submit}
        />
      )}
    </>
  )
}
export function Apps() {
  const t = useText(),
    { data, isAdmin, patch, query } = useWorkspace()
  const [editing, edit] = useState<App>(),
    [keys, setKeys] = useState<Record<string, unknown>>(),
    [rotate, setRotate] = useState<App>(),
    [test, setTest] = useState<App>()
  const save = useAction()
  const close = () => {
    edit(undefined)
    if (query.has('add')) patch({ add: undefined }, true)
  }
  const disabled = !data.domains.some((d) => d.enabled)
  return (
    <>
      <Head title={t('apps')} subtitle={t('appHint')}>
        <Button icon={ArrowRight} onClick={() => navigate('docs')}>
          {t('appGuide')}
        </Button>
        {isAdmin && (
          <Button kind="primary" icon={Plus} disabled={disabled} onClick={() => patch({ add: 1 })}>
            {t('addApp')}
          </Button>
        )}
      </Head>
      {disabled && (
        <Notice tone="amber">
          {t('needDomain')} <a href="#/domains">{t('domains')}</a>
        </Notice>
      )}
      {!data.apps.length ? (
        <Panel>
          <Empty icon={Box} title={t('noApp')} hint={t('appHint')} />
        </Panel>
      ) : (
        <div className="provider-grid">
          {data.apps.map((app) => (
            <Panel className="app-card provider-card" key={app.id}>
              <div className="row">
                <div className="resource-label">
                  <span className="resource-symbol">
                    <Box />
                  </span>
                  <h2>{app.name}</h2>
                </div>
                <Status dot status={app.enabled ? 'enabled' : 'disabled'} />
              </div>
              <div className="app-key">
                <span className="mono">{app.id}</span>
                <Copy value={app.id} />
              </div>
              <div className="flex wrap">
                {app.domains.map((d) => (
                  <span key={d} className="tag">
                    {d}
                  </span>
                ))}
              </div>
              <div className="provider-usage">
                <div className="row">
                  <span>{t('dayQuota')}</span>
                  <b>
                    {num(app.used_today)} <span>/ {app.per_day ? num(app.per_day) : '∞'}</span>
                  </b>
                </div>
                <Meter value={app.used_today} max={app.per_day} label={t('dayQuota')} />
              </div>
              <div className="card-actions">
                <Button small icon={Mail} onClick={() => navigate('messages', { app: app.id })}>
                  {t('messages')}
                </Button>
                {isAdmin && (
                  <Dropdown
                    trigger={
                      <button type="button" aria-label={t('more') + ' ' + app.name} className="icon-btn">
                        <Ellipsis />
                      </button>
                    }
                    options={[
                      { title: t('edit'), icon: Pencil, onSelect: () => edit(app) },
                      {
                        title: t('testSend'),
                        icon: FlaskConical,
                        disabled: !app.enabled,
                        onSelect: () => setTest(app),
                      },
                      { title: t('rotate'), icon: KeyRound, onSelect: () => setRotate(app) },
                    ]}
                  />
                )}
              </div>
            </Panel>
          ))}
        </div>
      )}
      {isAdmin && (editing || (!disabled && query.has('add'))) && (
        <AppEditor item={editing} close={close} onKeys={setKeys} />
      )}
      {rotate && (
        <Confirm
          title={t('rotate') + ' · ' + rotate.name}
          description={t('rotateNote')}
          danger
          onCancel={() => setRotate(undefined)}
          pending={save.isPending}
          onYes={() =>
            save.mutate(
              { path: 'apps/' + rotate.id + '/rotate', quiet: true },
              {
                onSuccess: (r) => {
                  setRotate(undefined)
                  setKeys(r)
                },
              },
            )
          }
        />
      )}
      {test && <TestMessage appID={test.id} onClose={() => setTest(undefined)} />}
      {keys && (
        <Modal
          title={t('accountReady')}
          onClose={() => setKeys(undefined)}
          footer={
            <Button icon={Check} kind="primary" onClick={() => setKeys(undefined)}>
              {t('done')}
            </Button>
          }
        >
          <Notice tone="amber">{t('secretOnce')}</Notice>
          <SecretBox label={t('username')} value={String(keys.id)} />
          <SecretBox label={t('smtpPass')} value={String(keys.smtp_password)} />
          <SecretBox label={t('apiKey')} value={String(keys.api_key)} />
          <p className="sub">
            {t('serverAddress')} · {location.hostname}:{data.smtp_port}
          </p>
        </Modal>
      )}
    </>
  )
}
