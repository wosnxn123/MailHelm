import { useState, type FormEvent } from 'react'
import {
  Bell,
  BookOpen,
  Box,
  Check,
  CheckCheck,
  ChevronRight,
  Code2,
  Download,
  FileClock,
  Globe2,
  KeyRound,
  ListChecks,
  Mail,
  MinusCircle,
  Pencil,
  Plus,
  Route as RouteIcon,
  Save,
  Search,
  Send,
  Server,
  Settings as SettingsIcon,
  Shield,
  ShieldCheck,
  SlidersHorizontal,
  UserRound,
  Users,
  Webhook,
} from 'lucide-react'
import { toast } from 'sonner'
import { useAction, useData, client } from '../api'
import { navigate, useWorkspace } from '../context'
import { num, stamp, relative, langs, lang, changeLanguage, useText } from '../locales'
import type { Settings as Config, Member, Audit, Alert, Suppression } from '../types'
import {
  Button,
  Confirm,
  Copy,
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
  Segmented,
  Select,
  Status,
  Toggle,
} from '../components/ui'
import { SecretBox, ZoneField } from './Resources'

function Profile() {
  const t = useText(),
    { user, demo, appearance } = useWorkspace()
  const [display, setDisplay] = useState(user.name)
  const save = useAction()
  return (
    <Panel title={t('profile')} className="settings-card">
      <form
        className="stack"
        onSubmit={(e) => {
          e.preventDefault()
          save.mutate(
            { path: 'account', data: { action: 'profile', name: display } },
            { onSuccess: () => void client.invalidateQueries({ queryKey: ['session'] }) },
          )
        }}
      >
        <div className="profile-head">
          <span className="avatar">{user.name.slice(0, 1).toUpperCase()}</span>
          <div>
            <h3>{user.name}</h3>
            <span className="sub">{user.email}</span>
          </div>
          <Status status={user.role} dot />
        </div>
        <Input
          label={t('displayName')}
          value={display}
          required
          disabled={demo}
          maxLength={80}
          onChange={(e) => setDisplay(e.target.value)}
        />
        <Field label={t('locale')}>
          <Select value={lang()} onChange={(e) => void changeLanguage(e.target.value)}>
            {Object.entries(langs).map(([k, name]) => (
              <option key={k} value={k}>
                {name}
              </option>
            ))}
          </Select>
        </Field>
        <Field label={t('theme')}>
          <Segmented
            label={t('theme')}
            items={['light', 'dark', 'auto'].map((id) => ({ id, title: t(id) }))}
            value={appearance.theme}
            set={(v) => appearance.setTheme(v as typeof appearance.theme)}
          />
        </Field>
        {!demo && (
          <div>
            <Button
              type="submit"
              kind="primary"
              icon={Save}
              disabled={display === user.name}
              pending={save.isPending}
            >
              {t('save')}
            </Button>
          </div>
        )}
      </form>
    </Panel>
  )
}
function MFA({ close }: { close: () => void }) {
  const { user } = useWorkspace(),
    t = useText()
  const [credentials, set] = useState<{ qr: string; secret: string }>()
  const [password, setPassword] = useState('')
  const save = useAction()
  const action = user.mfa ? 'disable' : credentials ? 'enable' : 'begin'
  return (
    <Modal
      title={t(user.mfa ? 'mfaOff' : 'mfaOn')}
      onClose={close}
      footer={
        <>
          <Button onClick={close}>{t('cancel')}</Button>
          <Button
            form="mfa"
            type="submit"
            kind={user.mfa ? 'danger' : 'primary'}
            pending={save.isPending}
          >
            {t(action === 'begin' ? 'continue' : 'confirm')}
          </Button>
        </>
      }
    >
      <form
        id="mfa"
        className="stack"
        onSubmit={(e) => {
          e.preventDefault()
          const body = Object.fromEntries(new FormData(e.currentTarget))
          save.mutate(
            { path: 'account', data: { ...body, password, action }, quiet: action === 'begin' },
            {
              onSuccess: (r) => {
                if (action === 'begin') set({ qr: String(r.qr), secret: String(r.secret) })
                else {
                  void client.invalidateQueries({ queryKey: ['session'] })
                  close()
                }
              },
            },
          )
        }}
      >
        {!credentials && (
          <Input
            label={t('currentPassword')}
            autoComplete="current-password"
            type="password"
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            required
          />
        )}
        {credentials && (
          <>
            <p>{t('mfaScan')}</p>
            <img className="qr" src={credentials.qr} width="190" height="190" alt="TOTP QR" />
            <SecretBox label={t('secret')} value={credentials.secret} />
          </>
        )}
        {action !== 'begin' && (
          <Input
            label={t('otp')}
            name="code"
            autoComplete="one-time-code"
            required
            inputMode="numeric"
            pattern="[0-9]{6}"
            maxLength={6}
          />
        )}
      </form>
    </Modal>
  )
}
export function Account() {
  const t = useText(),
    { user, demo } = useWorkspace()
  const save = useAction()
  const [mfa, setMfa] = useState(false)
  return (
    <>
      <Head title={t('account')} />
      {demo && <Notice>{t('err_demo_restricted')}</Notice>}
      <div className="settings-grid">
        <Profile />
        <div className="stack">
          <Panel title={t('security')} className="settings-card">
            <form
              className="stack"
              onSubmit={(e) => {
                e.preventDefault()
                const f = e.currentTarget
                save.mutate(
                  {
                    path: 'account',
                    data: { action: 'password', ...Object.fromEntries(new FormData(f)) },
                  },
                  { onSuccess: () => f.reset() },
                )
              }}
            >
              <Input
                label={t('currentPassword')}
                type="password"
                autoComplete="current-password"
                name="password"
                disabled={demo}
                required
              />
              <Input
                label={t('newPassword')}
                type="password"
                autoComplete="new-password"
                name="new_password"
                minLength={12}
                maxLength={72}
                hint={t('passwordHint')}
                disabled={demo}
                required
              />
              <div>
                <Button type="submit" icon={KeyRound} disabled={demo} pending={save.isPending}>
                  {t('updatePassword')}
                </Button>
              </div>
            </form>
          </Panel>
          <Panel
            title={t('mfa')}
            extra={<Status status={user.mfa ? 'enabled' : 'disabled'} />}
            className="settings-card"
          >
            <p className="sub">{t('mfaIntro')}</p>
            <div>
              <Button icon={ShieldCheck} disabled={demo} onClick={() => setMfa(true)}>
                {t(user.mfa ? 'mfaOff' : 'mfaOn')}
              </Button>
            </div>
          </Panel>
        </div>
      </div>
      {mfa && <MFA close={() => setMfa(false)} />}
    </>
  )
}
function ConfigPanel({ tab }: { tab: string }) {
  const { data, isAdmin, demo, version } = useWorkspace(),
    t = useText()
  const current = data.settings,
    save = useAction()
  const [cfg, set] = useState(current)
  const [webhook, setWebhook] = useState('')
  const [remove, setRemove] = useState(false)
  const [confirmation, confirm] = useState('')
  const [key, setKey] = useState('')
  const submit = () => {
    confirm('')
    save.mutate(
      { path: 'settings', data: { settings: cfg, webhook, remove } },
      {
        onSuccess: () => {
          setWebhook('')
          setRemove(false)
        },
      },
    )
  }
  function post(e: FormEvent) {
    e.preventDefault()
    if (
      cfg.history_days < current.history_days ||
      cfg.body_hours < current.body_hours ||
      cfg.error_days < current.error_days
    )
      confirm('retention')
    else submit()
  }
  function sign() {
    confirm('')
    save.mutate(
      { path: 'settings/callback', quiet: true },
      { onSuccess: (r) => setKey(String(r.secret)) },
    )
  }
  function number(k: keyof Config, label: string, min: number, max: number) {
    return (
      <NumberInput
        label={t(label)}
        min={min}
        max={max}
        value={Number(cfg[k])}
        onValue={(v) => set({ ...cfg, [k]: v })}
      />
    )
  }
  const readonly = !isAdmin
  return (
    <>
      <div className="settings-grid">
        <Panel className="settings-card" title={t(tab)}>
          {readonly && <Notice>{t('readOnly')}</Notice>}
          <form onSubmit={post} className="stack">
            <fieldset className="stack" disabled={readonly}>
              {tab === 'general' && (
                <>
                  <Input
                    label={t('workspaceName')}
                    maxLength={80}
                    required
                    value={cfg.name}
                    onChange={(e) => set({ ...cfg, name: e.target.value })}
                  />
                  <ZoneField value={cfg.timezone} set={(timezone) => set({ ...cfg, timezone })} />
                  {number('budget_usd', 'monthlyBudget', 0, 10000000)}
                  <p className="sub">{t('costNote')}</p>
                </>
              )}
              {tab === 'reliability' && (
                <>
                  <div className="form-grid">
                    {number('max_attempts', 'maxAttempts', 1, 40)}
                    {number('retry_base', 'retryBase', 1, 3600)}
                    {number('failure_threshold', 'threshold', 1, 50)}
                    {number('cooldown', 'cooldown', 5, 86400)}
                  </div>
                  {number('queue_warning', 'queueWarning', 10, 86400)}
                  <Notice>{t('waitingHint')}</Notice>
                </>
              )}
              {tab === 'retention' && (
                <>
                  {number('body_hours', 'bodyHours', 0, 720)}
                  {number('error_days', 'errorDays', 0, cfg.history_days)}
                  {number('history_days', 'historyDays', 1, 3650)}
                  <Notice tone="amber">{t('retentionHint')}</Notice>
                </>
              )}
              {tab === 'notifications' && (
                <>
                  <div className="row">
                    <h3>{t('webhook')}</h3>
                    <Status dot status={data.webhook ? 'enabled' : 'disabled'}>
                      {t(data.webhook ? 'configured' : 'notConfigured')}
                    </Status>
                  </div>
                  <p className="sub">{t('webhookNote')}</p>
                  <Field label={t('webhookFormat')}>
                    <Select
                      value={cfg.webhook_type}
                      onChange={(e) => set({ ...cfg, webhook_type: e.target.value })}
                    >
                      <option value="generic">JSON</option>
                      <option value="slack">Slack</option>
                    </Select>
                  </Field>
                  <Input
                    label="Webhook URL"
                    type="password"
                    autoComplete="off"
                    value={webhook}
                    onChange={(e) => setWebhook(e.target.value)}
                    disabled={remove}
                    placeholder={data.webhook ? t('keepCurrent') : 'https://…'}
                  />
                  {data.webhook && (
                    <Toggle checked={remove} onChange={setRemove} label={t('removeWebhook')} />
                  )}
                  {demo && <Notice>{t('demoDetail')}</Notice>}
                </>
              )}
            </fieldset>
            {isAdmin && (
              <div className="form-buttons">
                {tab === 'notifications' && data.webhook && (
                  <Button
                    icon={Send}
                    disabled={demo || !!webhook || remove || save.isPending}
                    onClick={() =>
                      save.mutate(
                        { path: 'settings/test', quiet: true },
                        { onSuccess: () => toast.success(t('notifySuccess')) },
                      )
                    }
                  >
                    {t('testWebhook')}
                  </Button>
                )}
                <Button icon={Save} kind="primary" type="submit" pending={save.isPending}>
                  {t('save')}
                </Button>
              </div>
            )}
          </form>
        </Panel>
        <div className="stack">
          {tab === 'notifications' && (
            <Panel title={t('hookKey')} className="settings-card">
              <p className="sub">{t('hookDesc')}</p>
              <div className="actions">
                {isAdmin && (
                  <Button
                    icon={KeyRound}
                    onClick={() => (data.callback ? confirm('hook') : sign())}
                    pending={save.isPending}
                  >
                    {t(data.callback ? 'hookRotate' : 'hookGenerate')}
                  </Button>
                )}
                <Button kind="link" onClick={() => navigate('docs', { tab: 'callbackGuide' })}>
                  {t('docsLink')}
                </Button>
              </div>
            </Panel>
          )}
          <Panel title={t('health')} className="settings-card">
            <dl className="settings-values">
              {[
                [t('version'), 'v' + version],
                [t('workerCount'), String(data.workers)],
                [t('maxSize'), String(data.max_bytes / 1048576) + ' MiB'],
                [t('port'), 'SMTP · ' + data.smtp_port],
                [
                  t('protocol'),
                  data.smtp_tls ? 'STARTTLS' : data.smtp_local ? t('plain') : t('disabled'),
                ],
              ].map(([k, v]) => (
                <div key={k}>
                  <dt>{k}</dt>
                  <dd>{v}</dd>
                </div>
              ))}
            </dl>
          </Panel>
          {isAdmin && (
            <Panel title={t('export')} className="settings-card">
              <p className="sub">{t('exportHint')}</p>
              <div>
                <a className="btn secondary" href="/api/export" download>
                  <Download />
                  {t('export')}
                </a>
              </div>
            </Panel>
          )}
        </div>
      </div>
      {confirmation && (
        <Confirm
          title={t(confirmation === 'hook' ? 'hookRotate' : 'retentionCheck')}
          description={t(confirmation === 'hook' ? 'hookRotateNote' : 'retentionHint')}
          danger
          onCancel={() => confirm('')}
          onYes={confirmation === 'hook' ? sign : submit}
        />
      )}
      {key && (
        <Modal
          title={t('hookKey')}
          onClose={() => setKey('')}
          footer={<Button onClick={() => setKey('')}>{t('done')}</Button>}
        >
          <Notice tone="amber">{t('secretOnce')}</Notice>
          <SecretBox label={t('secret')} value={key} />
        </Modal>
      )}
    </>
  )
}
export function Settings() {
  const t = useText(),
    { query, patch, data } = useWorkspace()
  const tabs = ['general', 'reliability', 'retention', 'notifications']
  const tab = tabs.find((k) => k === query.get('tab')) || 'general'
  return (
    <>
      <Head title={t('settings')} subtitle={t('settingsDesc')}>
        <Button onClick={() => navigate('account')} icon={UserRound}>
          {t('account')}
        </Button>
      </Head>
      <Segmented
        label={t('settings')}
        items={tabs.map((id, i) => ({
          id,
          title: t(id),
          icon: [SettingsIcon, SlidersHorizontal, FileClock, Webhook][i],
        }))}
        value={tab}
        set={(id) => patch({ tab: id })}
      />
      <ConfigPanel tab={tab} key={tab + JSON.stringify(data.settings)} />
    </>
  )
}
function MemberDialog({ item, close }: { item?: Member; close: () => void }) {
  const t = useText(),
    save = useAction()
  const [enabled, set] = useState(item?.enabled ?? true)
  return (
    <Modal
      title={t(item ? 'editMember' : 'addMember')}
      onClose={close}
      footer={
        <>
          <Button onClick={close}>{t('cancel')}</Button>
          <Button form="member" type="submit" kind="primary" pending={save.isPending}>
            {t(item ? 'save' : 'addMember')}
          </Button>
        </>
      }
    >
      <form
        id="member"
        className="stack"
        onSubmit={(e) => {
          e.preventDefault()
          const body = Object.fromEntries(new FormData(e.currentTarget))
          save.mutate(
            { path: 'members', data: { id: item?.id, enabled, ...body } },
            { onSuccess: close },
          )
        }}
      >
        <Input label={t('displayName')} required name="name" maxLength={80} defaultValue={item?.name} />
        <Input label={t('email')} type="email" required name="email" defaultValue={item?.email} />
        <Input
          label={t(item ? 'newPassword' : 'password')}
          name="password"
          type="password"
          autoComplete="new-password"
          required={!item}
          minLength={12}
          maxLength={72}
          placeholder={item ? t('keepCurrent') : ''}
          hint={t('passwordHint')}
        />
        <Field label={t('roles')}>
          <Select name="role" defaultValue={item?.role || 'viewer'}>
            {['viewer', 'operator', 'admin'].map((k) => (
              <option key={k} value={k}>
                {t(k)}
              </option>
            ))}
          </Select>
        </Field>
        <Toggle checked={enabled} label={t('enable')} onChange={set} />
        <p className="sub">{t('roleHint')}</p>
      </form>
    </Modal>
  )
}
export function Members() {
  const t = useText(),
    { user, zone, demo, query, patch } = useWorkspace()
  const [editor, setEditor] = useState<Member | 'new'>()
  const tab = query.get('tab') === 'audit' ? 'audit' : 'members'
  const people = useData<Member[]>('members', { enabled: tab === 'members' }),
    logs = useData<Audit[]>('audits', { enabled: tab === 'audit' })
  return (
    <>
      <Head title={t('team')} subtitle={t(tab === 'audit' ? 'auditHelp' : 'roleHint')}>
        {tab === 'members' && (
          <Button kind="primary" icon={Plus} disabled={demo} onClick={() => setEditor('new')}>
            {t('addMember')}
          </Button>
        )}
      </Head>
      <Segmented
        label={t('team')}
        items={[
          { id: 'members', title: t('members'), icon: Users },
          { id: 'audit', title: t('audit'), icon: ListChecks },
        ]}
        value={tab}
        set={(tab) => patch({ tab })}
      />
      {demo && tab === 'members' && <Notice>{t('err_demo_restricted')}</Notice>}
      {tab === 'members' ? (
        <Panel>
          {people.isError ? (
            <ErrorBox error={people.error} retry={people.refetch} />
          ) : !people.data ? (
            <Loading />
          ) : (
            <div className="table-wrap">
              <table className="data-table">
                <thead>
                  <tr>
                    {['members', 'roles', 'status', 'mfa', 'lastLogin', 'action'].map((k) => (
                      <th key={k}>{t(k)}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {people.data.map((person) => (
                    <tr key={person.id}>
                      <td>
                        <div className="flex">
                          <span className="avatar">{person.name.slice(0, 1).toUpperCase()}</span>
                          <div>
                            {person.name}
                            <span className="sub">{person.email}</span>
                          </div>
                        </div>
                      </td>
                      <td>{t(person.role)}</td>
                      <td>
                        <Status status={person.enabled ? 'enabled' : 'disabled'} dot />
                      </td>
                      <td>{t(person.mfa ? 'enabled' : 'disabled')}</td>
                      <td>{person.last_login ? stamp(person.last_login, zone) : t('never')}</td>
                      <td>
                        {person.id === user.id ? (
                          <Button small kind="link" onClick={() => navigate('account')}>
                            {t('profile')}
                          </Button>
                        ) : (
                          <IconButton
                            label={t('edit')}
                            icon={Pencil}
                            disabled={demo}
                            onClick={() => setEditor(person)}
                          />
                        )}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Panel>
      ) : (
        <Panel>
          {logs.isError ? (
            <ErrorBox error={logs.error} retry={logs.refetch} />
          ) : !logs.data ? (
            <Loading />
          ) : (
            <div className="table-wrap">
              <table className="data-table">
                <thead>
                  <tr>
                    {['time', 'actor', 'action', 'object'].map((k) => (
                      <th key={k}>{t(k)}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {logs.data.map((x) => (
                    <tr key={x.id}>
                      <td>{stamp(x.created_at, zone)}</td>
                      <td>{x.actor}</td>
                      <td>
                        <code>{x.action}</code>
                      </td>
                      <td className="mono">{x.target || '—'}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </Panel>
      )}
      {editor && (
        <MemberDialog item={editor === 'new' ? undefined : editor} close={() => setEditor(undefined)} />
      )}
    </>
  )
}
export function Alerts() {
  const t = useText(),
    { data, canEdit, isAdmin } = useWorkspace()
  const rows = useData<Alert[]>('alerts', { interval: 30000 })
  const save = useAction()
  const [filter, setFilter] = useState('open'),
    [confirm, setConfirm] = useState(false)
  const alerts = rows.data?.filter(
    (item) => filter === 'all' || !!item.acknowledged_at === (filter === 'acknowledged'),
  )
  function acknowledge(id: string) {
    save.mutate({ path: 'alerts/' + id + '/ack' }, { onSuccess: () => setConfirm(false) })
  }
  return (
    <>
      <Head title={t('alerts')} subtitle={t('alertsDesc')}>
        {isAdmin && (
          <Button icon={SettingsIcon} onClick={() => navigate('settings', { tab: 'notifications' })}>
            {t('notifications')}
          </Button>
        )}
        {canEdit && (
          <Button
            icon={CheckCheck}
            kind="primary"
            disabled={!data.alerts}
            onClick={() => setConfirm(true)}
          >
            {t('ackAll')}
          </Button>
        )}
      </Head>
      <Segmented
        label={t('filter')}
        items={['open', 'acknowledged', 'all'].map((id) => ({ id, title: t(id) }))}
        value={filter}
        set={setFilter}
      />
      <Panel className="alert-list">
        {rows.isError ? (
          <ErrorBox error={rows.error} retry={rows.refetch} />
        ) : !alerts ? (
          <Loading />
        ) : !alerts.length ? (
          <Empty title={t('alertsEmpty')} icon={Bell} />
        ) : (
          alerts.map((a) => {
            const app = data.apps.find((x) => x.id === a.subject),
              provider = data.providers.find((x) => x.id === a.subject)
            const label = app?.name || provider?.name || (a.subject === 'queue' ? t('queue') : a.subject)
            function go() {
              if (a.kind === 'budget') navigate('usage')
              else if (a.kind === 'queue_delay') navigate('queue')
              else if (['circuit_open', 'recovered'].includes(a.kind)) navigate('providers')
              else navigate('messages', { status: a.kind, app: app?.id, provider: provider?.id })
            }
            return (
              <div className="alert-item" key={a.id}>
                <span className={'resource-symbol ' + (a.acknowledged_at ? '' : 'alert-symbol')}>
                  <Bell />
                </span>
                <div>
                  <h3>{t('alert_' + a.kind, {}, a.kind)}</h3>
                  <p className="sub">
                    {label} · {t('alertCount', { n: num(a.count) })} · {relative(a.updated_at)}
                  </p>
                  {a.notified_at && <span className="sub green">{t('notifySent')}</span>}
                  {a.notify_attempts >= 5 && !a.notified_at && (
                    <span className="sub red">{t('notifyFailed')}</span>
                  )}
                </div>
                <div className="actions">
                  <Button kind="ghost" small onClick={go}>
                    {t('viewDetail')}
                    <ChevronRight />
                  </Button>
                  {!a.acknowledged_at && canEdit ? (
                    <Button
                      small
                      icon={Check}
                      disabled={save.isPending}
                      onClick={() => acknowledge(String(a.id))}
                    >
                      {t('ack')}
                    </Button>
                  ) : a.acknowledged_at ? (
                    <Status status="ready" dot>
                      {t('acknowledged')}
                    </Status>
                  ) : null}
                </div>
              </div>
            )
          })
        )}
      </Panel>
      {confirm && (
        <Confirm
          title={t('ackAll')}
          description={t('ackAllNote')}
          onCancel={() => setConfirm(false)}
          pending={save.isPending}
          onYes={() => acknowledge('all')}
        />
      )}
    </>
  )
}
export function Suppressions() {
  const t = useText(),
    { zone } = useWorkspace()
  const [query, setQuery] = useState(''),
    [input, setInput] = useState('')
  const [intent, setIntent] = useState<string>()
  const list = useData<Suppression[]>('suppressions?q=' + encodeURIComponent(query)),
    save = useAction()
  function submit(address: string, remove: boolean) {
    save.mutate(
      { path: 'suppressions', data: { address, remove } },
      {
        onSuccess: () => {
          setIntent(undefined)
          setInput('')
        },
      },
    )
  }
  return (
    <>
      <Head title={t('suppressions')} subtitle={t('suppressionHint')}>
        <Button icon={Plus} kind="primary" onClick={() => setIntent('new')}>
          {t('addSuppression')}
        </Button>
      </Head>
      <Panel>
        <div className="filters">
          <label className="search-box">
            <Search />
            <input
              type="search"
              aria-label={t('search')}
              placeholder={t('email')}
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
          </label>
        </div>
        {list.isError ? (
          <ErrorBox error={list.error} retry={list.refetch} />
        ) : !list.data ? (
          <Loading />
        ) : !list.data.length ? (
          <Empty title={t(query ? 'noResults' : 'emptySuppression')} icon={Shield} />
        ) : (
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  {['recipient', 'reason', 'time', 'action'].map((k) => (
                    <th key={k}>{t(k)}</th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {list.data.map((r) => (
                  <tr key={r.address}>
                    <td>{r.address}</td>
                    <td>{t(r.reason)}</td>
                    <td>{stamp(r.created_at, zone)}</td>
                    <td>
                      <Button small icon={MinusCircle} onClick={() => setIntent(r.address)}>
                        {t('remove')}
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Panel>
      {intent === 'new' ? (
        <Modal
          title={t('addSuppression')}
          onClose={() => setIntent(undefined)}
          footer={
            <Button kind="primary" form="suppress" type="submit" pending={save.isPending}>
              {t('add')}
            </Button>
          }
        >
          <form
            id="suppress"
            onSubmit={(e) => {
              e.preventDefault()
              submit(input, false)
            }}
          >
            <Input
              label={t('email')}
              type="email"
              value={input}
              required
              onChange={(e) => setInput(e.target.value)}
            />
          </form>
        </Modal>
      ) : (
        intent && (
          <Confirm
            title={t('remove') + ' · ' + intent}
            description={t('removeSuppression')}
            danger
            onCancel={() => setIntent(undefined)}
            pending={save.isPending}
            onYes={() => submit(intent, true)}
          />
        )
      )}
    </>
  )
}
function Code({ title, value }: { title: string; value: string }) {
  return (
    <div className="code">
      <div className="row">
        <span>{title}</span>
        <Copy value={value} />
      </div>
      <pre>{value}</pre>
    </div>
  )
}
export function Docs() {
  const t = useText(),
    { data, query, patch, demo } = useWorkspace()
  const [appID, setApp] = useState(data.apps[0]?.id)
  const app = data.apps.find((a) => a.id === appID)
  const tabs = ['guideStart', 'smtp', 'api', 'callbackGuide']
  const tab = tabs.find((id) => id === query.get('tab')) || 'guideStart'
  const base = location.origin + '/api/v1'
  const sender = 'noreply@' + (app?.domains[0] || 'example.com')
  const smtpSettings = [
    [t('serverAddress'), location.hostname],
    [t('port'), data.smtp_port],
    [t('username'), app?.id || 'APP_ID'],
    [t('protocol'), data.smtp_tls ? 'STARTTLS' : data.smtp_local ? t('localPlain') : t('disabled')],
    [t('authMethod'), 'PLAIN / LOGIN'],
  ]
  const request = `curl -X POST '${base}/send' \\
  -H "Authorization: Bearer $MAILHELM_API_KEY" \\
  -H "Content-Type: application/json" \\
  -H "Idempotency-Key: order-1001-confirmation" \\
  -d '${JSON.stringify({ from: sender, to: ['user@example.net'], subject: 'Hello', text: 'MailHelm' }, null, 2)}'`
  const smtp = `import os, ssl, smtplib
from email.message import EmailMessage

msg = EmailMessage()
msg["From"] = "${sender}"
msg["To"] = "user@example.net"
msg["Subject"] = "Hello"
msg.set_content("MailHelm")
with smtplib.SMTP("${location.hostname}", ${Number(data.smtp_port)}, timeout=20) as smtp:
    ${data.smtp_tls || !data.smtp_local ? 'smtp.starttls(context=ssl.create_default_context())\n    ' : ''}smtp.login("${app?.id || 'APP_ID'}", os.environ["MAILHELM_SMTP_PASSWORD"])
    smtp.send_message(msg)`
  const callback = `import hashlib, hmac, json, os, time, urllib.request, uuid

body = json.dumps({
    "event_id": str(uuid.uuid4()),
    "delivery_id": os.environ["MAILHELM_DELIVERY_ID"],
    "outcome": "delivered"
}).encode()
ts = str(int(time.time()))
key = os.environ["MAILHELM_RECEIPT_KEY"].encode()
sig = hmac.new(key, ts.encode() + b"." + body, hashlib.sha256)
req = urllib.request.Request("${base}/receipts", data=body, headers={
    "Content-Type": "application/json",
    "X-MailHelm-Timestamp": ts,
    "X-MailHelm-Signature": sig.hexdigest()
})
print(urllib.request.urlopen(req, timeout=10).status)`
  return (
    <>
      <Head title={t('docs')} subtitle={t('docsDesc')}>
        {data.apps.length > 0 && (
          <Select aria-label={t('app')} value={appID} onChange={(e) => setApp(e.target.value)}>
            {data.apps.map((a) => (
              <option value={a.id} key={a.id}>
                {a.name}
              </option>
            ))}
          </Select>
        )}
      </Head>
      <Segmented
        label={t('docs')}
        items={tabs.map((id, i) => ({
          id,
          title: id === 'smtp' ? 'SMTP' : id === 'api' ? 'HTTP API' : t(id),
          icon: [BookOpen, Mail, Code2, Webhook][i],
        }))}
        value={tab}
        set={(tab) => patch({ tab })}
      />
      {demo && <Notice>{t('demoDetail')}</Notice>}
      <Panel className="guide">
        {tab === 'guideStart' ? (
          <div className="stack">
            {(['domains', 'providers', 'apps', 'routes'] as const).map((id, i) => {
              const Icon = [Globe2, Server, Box, RouteIcon][i]
              return (
                <button type="button" className="guide-step" key={id} onClick={() => navigate(id)}>
                  <span className="resource-symbol">
                    <Icon />
                  </span>
                  <span>
                    <b>
                      0{i + 1} · {t(id)}
                    </b>
                    <span className="sub">{t('guide' + (i + 1))}</span>
                  </span>
                  <ChevronRight />
                </button>
              )
            })}
          </div>
        ) : tab === 'smtp' ? (
          <>
            <h2>{t('smtpCredentials')}</h2>
            <p>{t('smtpIntro')}</p>
            {!data.smtp_tls && !data.smtp_local && !demo && (
              <Notice tone="amber">{t('networkWarn')}</Notice>
            )}
            <dl className="settings-values">
              {smtpSettings.map(([k, v]) => (
                <div key={k}>
                  <dt>{k}</dt>
                  <dd>
                    {v}
                    <Copy value={v} />
                  </dd>
                </div>
              ))}
            </dl>
            <p className="sub">{t('smtpEndpointNote')}</p>
            <Code title="Python · smtplib" value={smtp} />
          </>
        ) : tab === 'api' ? (
          <>
            <h2>{t('sendAPI')}</h2>
            <p>{t('apiHint')}</p>
            <Code title="POST /api/v1/send" value={request} />
            <p>{t('apiResult')}</p>
            <Code
              title={t('queryAPI')}
              value={`curl "${base}/messages/$MESSAGE_ID" \\
  -H "Authorization: Bearer $MAILHELM_API_KEY"`}
            />
          </>
        ) : (
          <>
            <h2>{t('callbackGuide')}</h2>
            <p>{t('callbackIntro')}</p>
            <Code title="POST /api/v1/receipts · Python" value={callback} />
            <div>
              <Button icon={KeyRound} onClick={() => navigate('settings', { tab: 'notifications' })}>
                {t('hookKey')}
              </Button>
            </div>
          </>
        )}
      </Panel>
    </>
  )
}
