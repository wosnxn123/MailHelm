import { useEffect, useState } from 'react'
import {
  ArrowLeft,
  ArrowRight,
  CheckCircle2,
  ChevronRight,
  Clock3,
  Download,
  Inbox,
  Mail,
  RefreshCw,
  RotateCcw,
  Search,
  ShieldAlert,
  Trash2,
  X,
} from 'lucide-react'
import { toast } from 'sonner'
import { num, relative, stamp, useText, localeCode } from '../locales'
import { useQuery } from '@tanstack/react-query'
import { request, useAction, useData } from '../api'
import { navigate, useWorkspace } from '../context'
import type { Delivery, MessageList, MessageDetail, Summary } from '../types'
import {
  Button,
  Confirm,
  Copy,
  Empty,
  ErrorBox,
  Head,
  IconButton,
  Loading,
  Modal,
  Notice,
  Panel,
  Select,
  Status,
  Tip,
} from '../components/ui'
import { ProviderLabel } from '../components/charts'

const allStates = [
  'received',
  'queued',
  'sending',
  'waiting',
  'retry',
  'accepted',
  'delivered',
  'bounced',
  'complained',
  'unknown',
  'dead',
  'expired',
  'cancelled',
  'suppressed',
  'failed',
  'issues',
  'queue',
]
const queueStates = [
  'queue',
  'waiting',
  'retry',
  'queued',
  'sending',
  'unknown',
  'dead',
  'expired',
  'cancelled',
]
const reasons = [
  'no_provider',
  'disabled',
  'domain_denied',
  'utf8_required',
  'per_second',
  'per_minute',
  'per_hour',
  'per_day',
  'per_month',
  'concurrency',
  'circuit_open',
  'probing',
  'connect',
  'tls',
  'auth',
  'greeting',
  'sender',
  'recipient',
  'data',
  'body',
  'reply',
  'storage',
  'ttl',
  'attempts_exhausted',
  'lease_expired',
  'manual',
  'revoked',
  'suppressed',
  'receipt',
]
const actionTitle = {
  cancel: 'cancelTask',
  retry: 'retryNow',
  confirm: 'markAccepted',
  retry_unknown: 'resend',
}
type Action = keyof typeof actionTitle
const mayRetry = (item: Delivery) =>
  ['retry', 'waiting'].includes(item.status) ||
  (item.status === 'dead' && item.reason === 'attempts_exhausted')
const mayCancel = (item: Delivery) => ['retry', 'waiting', 'queued'].includes(item.status)
function QueueConfirm({
  action,
  ids,
  close,
  done,
}: {
  action: Action
  ids: string[]
  close: () => void
  done: () => void
}) {
  const t = useText(),
    save = useAction()
  const description = {
    retry: 'retryNote',
    cancel: 'cancelNote',
    confirm: 'confirmNote',
    retry_unknown: 'unknownNote',
  }[action]
  const title = t(actionTitle[action])
  type Preview = {
    eligible: string[]
    affected: number
    skipped: number
    excluded: Record<string, number>
  }
  const preview = useQuery({
    queryKey: ['action-preview', action, ids],
    staleTime: 0,
    gcTime: 0,
    queryFn: ({ signal }) => request<Preview>('messages/preview', { action, ids }, signal),
  })
  const check = preview.data
  const summary = (
    <>
      <p>{t('selectedRows', { n: ids.length })}</p>
      <p>{t(description)}</p>
      {preview.isError ? (
        <ErrorBox error={preview.error} retry={preview.refetch} />
      ) : !check ? (
        <Loading rows={1} />
      ) : (
        <div className="action-preview">
          <Notice tone={check.skipped ? 'amber' : 'blue'}>
            {t('previewActions', { n: check.affected, skipped: check.skipped })}
            {Object.entries(check.excluded).map(([name, count]) => (
              <div key={name}>
                {t(name)} · {count}
              </div>
            ))}
          </Notice>
        </div>
      )}
    </>
  )
  return (
    <Confirm
      title={title}
      description={summary}
      onCancel={close}
      pending={save.isPending}
      disabled={!check?.affected || preview.isError || preview.isFetching}
      danger={action === 'cancel' || action === 'retry_unknown'}
      yes={title}
      onYes={() => {
        if (!check?.eligible.length) return
        save.mutate(
          { path: 'messages/action', data: { ids: check.eligible, action, confirm: true }, quiet: true },
          {
            onSuccess: (r) => {
              toast.success(
                t('actionResult', { n: Number(r.affected), skipped: Number(r.skipped) + check.skipped }),
              )
              done()
            },
          },
        )
      }}
    />
  )
}
export function MailRows({
  items,
  short = false,
  queue = false,
  selection,
  onSelect,
}: {
  items: Delivery[]
  short?: boolean
  queue?: boolean
  selection?: string[]
  onSelect?: (ids: string[]) => void
}) {
  const t = useText(),
    { showTrace, zone } = useWorkspace()
  const candidates = items.filter((row) => mayRetry(row) || mayCancel(row))
  function pick(row: Delivery) {
    if (!onSelect || !selection) return
    onSelect(selection.includes(row.id) ? selection.filter((v) => v !== row.id) : [...selection, row.id])
  }
  if (!items.length) return <Empty title={t('emptyMail')} hint={t('emptyMailHint')} icon={Mail} />
  return (
    <div className="mail-table-wrap">
      <table
        className={
          'data-table mail-table ' + (short ? 'recent-table' : '') + (queue ? ' queue-table' : '')
        }
      >
        <thead>
          <tr>
            {onSelect && (
              <th className="check-col">
                <input
                  type="checkbox"
                  aria-label={t('selectPage')}
                  checked={!!selection?.length && candidates.every((x) => selection.includes(x.id))}
                  disabled={!candidates.length}
                  onChange={(e) => onSelect(e.target.checked ? candidates.map((x) => x.id) : [])}
                />
              </th>
            )}
            <th>{t('recipient')}</th>
            <th className="app-col">{t('app')}</th>
            <th className="provider-col">{t('provider')}</th>
            <th>{t('status')}</th>
            {!short && <th className="attempt-col">{t('attempts')}</th>}
            <th className="latency-col">{t(queue ? 'nextAt' : 'latency')}</th>
            <th className="time-col">{t('receivedTime')}</th>
            <th className="chev-col" aria-label={t('viewDetail')} />
          </tr>
        </thead>
        <tbody>
          {items.map((row) => (
            <tr
              key={row.id}
              data-selected={selection?.includes(row.id)}
              onClick={() => showTrace(row.id)}
            >
              {onSelect && (
                <td className="check-col" onClick={(e) => e.stopPropagation()}>
                  <input
                    aria-label={t('selectRow') + ' ' + row.id}
                    type="checkbox"
                    disabled={!(mayCancel(row) || mayRetry(row))}
                    checked={selection?.includes(row.id)}
                    onChange={() => pick(row)}
                  />
                </td>
              )}
              <td className="recipient">
                <button
                  onClick={(e) => {
                    e.stopPropagation()
                    showTrace(row.id)
                  }}
                >
                  <span className="recipient-icon">
                    <Mail />
                  </span>
                  <span>
                    {row.recipient}
                    {!short && <small className="mono">{row.message_id.slice(0, 12)}…</small>}
                  </span>
                </button>
              </td>
              <td className="app-col">{row.app_name}</td>
              <td className="provider-col">
                <ProviderLabel name={row.provider_name} />
              </td>
              <td className="badge-col">
                <Status status={row.status} dot />
                {queue && row.reason && <small className="queue-reason">{t(row.reason)}</small>}
              </td>
              {!short && <td className="attempt-col">{row.attempts}</td>}
              <td className="latency-col">
                {queue
                  ? ['retry', 'waiting', 'queued'].includes(row.status)
                    ? relative(row.next_at)
                    : '—'
                  : row.latency_ms
                    ? num(row.latency_ms) + ' ms'
                    : '—'}
              </td>
              <td className="time-col">
                <time title={stamp(row.created_at, zone)} dateTime={row.created_at}>
                  {short
                    ? relative(row.created_at)
                    : stamp(row.created_at, zone, 'day') + ' ' + stamp(row.created_at, zone, 'clock')}
                </time>
              </td>
              <td className="chev-col">
                <ChevronRight />
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
export function Messages({ queue = false }: { queue?: boolean }) {
  const { data, query, patch, canEdit, user, zone } = useWorkspace(),
    t = useText()
  const page = Math.max(1, Math.min(100000, Math.trunc(Number(query.get('page'))) || 1))
  const requested = Number(query.get('limit'))
  const limit = [10, 20, 50, 100].includes(requested) ? requested : 20
  const q = query.get('q') || '',
    status = query.get('status') || (queue ? 'queue' : ''),
    app = query.get('app') || '',
    provider = query.get('provider') || '',
    since = query.get('since') || '',
    reason = query.get('reason') || ''
  const [search, setSearch] = useState(q)
  const [selected, setSelected] = useState<string[]>([])
  const [action, setAction] = useState<Action>()
  const filters = new URLSearchParams({
    status,
    app,
    provider,
    q,
    since,
    reason,
    page: String(page),
    limit: String(limit),
  })
  const summary = useData<Summary>('overview?range=24h', { enabled: queue, interval: 30000 })
  const messages = useData<MessageList>('messages?' + filters, { interval: 15000 })
  const rows = messages.data?.items || []
  const pages = Math.max(1, Math.ceil((messages.data?.count || 0) / limit))
  useEffect(() => {
    setSearch(q)
  }, [q])
  useEffect(() => {
    setSelected([])
  }, [query])
  useEffect(() => {
    if (search === q) return
    const timer = setTimeout(() => patch({ q: search, page: 1 }, true), 330)
    return () => clearTimeout(timer)
  }, [search, q, patch])
  const filter = (key: string, value: string) => patch({ [key]: value, page: 1 })
  const reset = () => {
    setSearch('')
    navigate(queue ? 'queue' : 'messages')
  }
  const detail = summary.data?.backlog || []
  const count = (s: string) => detail.find((b) => b.status === s)?.total || 0
  const longest = Math.max(
    0,
    ...detail.filter((b) => ['waiting', 'retry', 'queued'].includes(b.status)).map((b) => b.age),
  )
  return (
    <>
      <Head title={t(queue ? 'queue' : 'messages')} subtitle={t(queue ? 'queueHint' : 'messageHint')}>
        <Button icon={RefreshCw} pending={messages.isRefetching} onClick={() => void messages.refetch()}>
          {t('refresh')}
        </Button>
      </Head>
      {queue && (
        <div className="queue-summary">
          {[
            { s: 'queue', label: 'totalQueue', n: data.queue, Icon: Inbox },
            { s: 'waiting', label: 'waiting', n: count('waiting'), Icon: Clock3 },
            { s: 'retry', label: 'retry', n: count('retry'), Icon: RotateCcw },
            { s: 'unknown', label: 'inspect', n: count('unknown'), Icon: ShieldAlert },
          ].map(({ s, label, n, Icon }) => (
            <button
              key={s}
              className="panel queue-stat"
              aria-pressed={status === s}
              onClick={() => filter('status', s)}
            >
              <span>
                <Icon />
                {t(label)}
              </span>
              <strong>{num(n)}</strong>
            </button>
          ))}
        </div>
      )}
      <Panel className="list-panel">
        <div className="filters">
          <label className="search-box">
            <Search />
            <input
              value={search}
              type="search"
              aria-label={t('search')}
              placeholder={t(user.role === 'viewer' ? 'searchViewer' : 'searchMail')}
              onChange={(e) => setSearch(e.target.value)}
            />
          </label>
          <Select
            value={status}
            aria-label={t('status')}
            onChange={(e) => filter('status', e.target.value)}
          >
            {!queue && <option value="">{t('allStatus')}</option>}
            {(queue ? queueStates : allStates).map((k) => (
              <option key={k} value={k}>
                {t(k)}
              </option>
            ))}
          </Select>
          <Select value={app} aria-label={t('app')} onChange={(e) => filter('app', e.target.value)}>
            <option value="">{t('allApps')}</option>
            {data.apps.map((k) => (
              <option key={k.id} value={k.id}>
                {k.name}
              </option>
            ))}
          </Select>
          <Select
            value={provider}
            aria-label={t('provider')}
            onChange={(e) => filter('provider', e.target.value)}
          >
            <option value="">{t('allProviders')}</option>
            {data.providers.map((k) => (
              <option key={k.id} value={k.id}>
                {k.name}
              </option>
            ))}
          </Select>
          {(queue || reason) && (
            <Select
              value={reason}
              aria-label={t('reason')}
              onChange={(e) => filter('reason', e.target.value)}
            >
              <option value="">{t('reasonAll')}</option>
              {reasons.map((code) => (
                <option value={code} key={code}>
                  {t(code)}
                </option>
              ))}
            </Select>
          )}
          {(app || provider || q || since || reason || status !== (queue ? 'queue' : '')) && (
            <IconButton icon={X} label={t('clear')} onClick={reset} />
          )}
        </div>
        {since && (
          <div className="filter-summary">
            <Button small kind="soft" onClick={() => filter('since', '')}>
              {t('fromTime')} · {stamp(since, zone)}
              <X />
            </Button>
          </div>
        )}
        {queue && longest > 0 && (
          <div className="filter-summary sub">
            {t('oldest')} · {relative(new Date(Date.now() - longest * 1000).toISOString())}
          </div>
        )}
        {selected.length > 0 && (
          <div className="selection">
            <b>{t('selectedRows', { n: selected.length })}</b>
            <Button
              small
              icon={RotateCcw}
              disabled={!rows.some((r) => selected.includes(r.id) && mayRetry(r))}
              onClick={() => setAction('retry')}
            >
              {t('retryNow')}
            </Button>
            <Button
              small
              icon={Trash2}
              disabled={!rows.some((r) => selected.includes(r.id) && mayCancel(r))}
              onClick={() => setAction('cancel')}
            >
              {t('cancelTask')}
            </Button>
          </div>
        )}
        {messages.isPending ? (
          <Loading rows={7} />
        ) : messages.isError ? (
          <ErrorBox error={messages.error} retry={messages.refetch} />
        ) : rows.length > 0 ? (
          <MailRows
            items={rows}
            queue={queue}
            selection={selected}
            onSelect={canEdit ? setSelected : undefined}
          />
        ) : (
          <Empty
            title={t(queue && status === 'queue' ? 'noQueue' : 'noResults')}
            hint={t(queue ? 'waitingHint' : 'emptyMailHint')}
          >
            <Button small onClick={reset}>
              {t('clear')}
            </Button>
          </Empty>
        )}
        <div className="pagination">
          <span>{t('taskCount', { n: num(messages.data?.count || 0) })}</span>
          <Select
            className="page-size"
            aria-label={t('showRows')}
            value={limit}
            onChange={(e) => filter('limit', e.target.value)}
          >
            {[10, 20, 50, 100].map((n) => (
              <option key={n}>{n}</option>
            ))}
          </Select>
          <IconButton
            label={t('prev')}
            icon={ArrowLeft}
            disabled={page <= 1}
            onClick={() => patch({ page: page - 1 })}
          />
          <span>{t('pageInfo', { i: page, n: pages })}</span>
          <IconButton
            icon={ArrowRight}
            label={t('next')}
            disabled={page >= pages}
            onClick={() => patch({ page: page + 1 })}
          />
        </div>
      </Panel>
      {action && (
        <QueueConfirm
          action={action}
          ids={selected}
          close={() => setAction(undefined)}
          done={() => {
            setSelected([])
            setAction(undefined)
          }}
        />
      )}
    </>
  )
}
export function Trace({ id, onClose }: { id: string; onClose: () => void }) {
  const { isAdmin, canEdit, zone, showTrace } = useWorkspace()
  const t = useText(),
    query = useData<MessageDetail>('messages/' + encodeURIComponent(id), { interval: 20000 }),
    data = query.data
  const [action, setAction] = useState<Action>()
  const row = data?.item
  const rows = row
    ? [
        ['messageId', row.message_id],
        ['deliveryId', row.id],
        ['app', row.app_name],
        ['provider', row.provider_name || '—'],
        ['sender', row.sender],
        ['recipient', row.recipient],
        ['source', t(row.source)],
        [
          'size',
          (row.size_bytes / 1024).toLocaleString(localeCode(), {
            minimumFractionDigits: 1,
            maximumFractionDigits: 1,
          }) + ' KiB',
        ],
        ['rule', row.rule_name + ' · v' + row.version],
        ['attempts', String(row.attempts)],
        ['receivedTime', stamp(row.created_at, zone)],
        ['expiry', stamp(row.expires_at, zone)],
      ]
    : []
  return (
    <>
      <Modal
        drawer
        title={t('messageDetail')}
        onClose={onClose}
        subtitle={data?.item.recipient}
        footer={
          <>
            {isAdmin && data?.has_body && (
              <a className="btn secondary" href={`/api/messages/${id}/eml`} download>
                <Download />
                {t('download')}
              </a>
            )}
            {row && canEdit && mayCancel(row) && (
              <Button onClick={() => setAction('cancel')}>{t('cancelTask')}</Button>
            )}
            {row && canEdit && mayRetry(row) && data?.has_body && (
              <Button kind="primary" icon={RotateCcw} onClick={() => setAction('retry')}>
                {t('retryNow')}
              </Button>
            )}
            {row && isAdmin && row.status === 'unknown' && (
              <>
                <Button kind="primary" icon={CheckCircle2} onClick={() => setAction('confirm')}>
                  {t('markAccepted')}
                </Button>
                {data?.has_body && new Date(row.expires_at).getTime() > Date.now() && (
                  <Button onClick={() => setAction('retry_unknown')}>{t('resend')}</Button>
                )}
              </>
            )}
            <Button onClick={onClose}>{t('close')}</Button>
          </>
        }
      >
        {query.isError ? (
          <ErrorBox error={query.error} retry={query.refetch} />
        ) : !row || !data ? (
          <Loading />
        ) : (
          <>
            <div className="row">
              <Status status={row.status} />
              <span className="sub">{relative(row.updated_at)}</span>
            </div>
            {row.status === 'unknown' && <Notice tone="amber">{t('unknownNote')}</Notice>}
            {row.status === 'accepted' && <Notice>{t('acceptedNote')}</Notice>}
            <dl className="property-grid">
              {rows.map(([k, v], i) => (
                <div key={k} className={i < 2 ? 'span2' : ''}>
                  <dt>
                    {t(k)}
                    {(k === 'sender' || k === 'recipient') && <Tip text={t('maskHint')} />}
                  </dt>
                  <dd className={i < 2 ? 'mono' : ''}>
                    {v}
                    {i < 2 && <Copy value={v} />}
                  </dd>
                </div>
              ))}
            </dl>
            {!data.has_body && <p className="sub">{t('bodyRemoved')}</p>}
            <h3>{t('events')}</h3>
            <ol className="timeline">
              {data.events.map((e, i) => (
                <li key={i}>
                  <span className={'event-dot ' + e.kind} />
                  <div>
                    <div className="row">
                      <strong>
                        {t(e.kind)}
                        {e.provider_name && ' · ' + e.provider_name}
                      </strong>
                      <time>{stamp(e.created_at, zone, 'clock')}</time>
                    </div>
                    <div className="sub">
                      {e.detail && t(e.detail)}
                      {e.smtp_code > 0 && <code>SMTP {e.smtp_code}</code>}
                    </div>
                    {!!e.quota?.length && (
                      <details className="quota-history">
                        <summary>{t('quotaSnapshot')}</summary>
                        <dl>
                          {e.quota.map((w) => (
                            <div className="row" key={w.name}>
                              <dt>{t(w.name)}</dt>
                              <dd className={w.used >= w.limit ? 'red' : ''}>
                                {num(w.used)} / {num(w.limit)}
                              </dd>
                            </div>
                          ))}
                        </dl>
                      </details>
                    )}
                  </div>
                </li>
              ))}
            </ol>
            {data.recipients.length > 1 && (
              <>
                <h3>{t('otherRecipients')}</h3>
                {data.recipients
                  .filter((r) => r.id !== id)
                  .map((r) => (
                    <button className="row related" key={r.id} onClick={() => showTrace(r.id)}>
                      {r.recipient}
                      <Status status={r.status} />
                      <ChevronRight />
                    </button>
                  ))}
              </>
            )}
          </>
        )}
      </Modal>
      {action && (
        <QueueConfirm
          action={action}
          ids={[id]}
          close={() => setAction(undefined)}
          done={() => setAction(undefined)}
        />
      )}
    </>
  )
}
