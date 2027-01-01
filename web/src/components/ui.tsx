import {
  useEffect,
  useState,
  type ButtonHTMLAttributes,
  type InputHTMLAttributes,
  type ReactNode,
  type SelectHTMLAttributes,
} from 'react'
import * as Dialog from '@radix-ui/react-dialog'
import * as Menu from '@radix-ui/react-dropdown-menu'
import * as Tooltip from '@radix-ui/react-tooltip'
import {
  AlertCircle,
  ArrowRight,
  Check,
  CheckCircle2,
  ChevronDown,
  CircleDashed,
  Clock3,
  Copy as CopyIcon,
  Inbox,
  Info,
  LoaderCircle,
  Mail,
  PauseCircle,
  RotateCw,
  ShieldAlert,
  X,
  XCircle,
  type LucideIcon,
} from 'lucide-react'
import { copyText, errorText } from '../api'
import { useText } from '../locales'
import { navigate } from '../context'
import type { Provider, Route } from '../types'

export function Brand({ icon = false }: { icon?: boolean }) {
  return (
    <span className="brand">
      <svg viewBox="0 0 42 42" fill="none" aria-hidden="true">
        <path d="M2 26.4 25 2 18.6 26.4Z" fill="var(--blue)" />
        <path d="m22 26.4 5.4-19 12.3 19Z" fill="#88AEFF" />
        <path d="M2.3 29.6h37.4l-8.8 8.1H11.7Z" fill="currentColor" />
      </svg>
      {!icon && <span>MailHelm</span>}
    </span>
  )
}
export type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & {
  icon?: LucideIcon
  pending?: boolean
  kind?: 'primary' | 'secondary' | 'ghost' | 'danger' | 'link' | 'soft'
  small?: boolean
}
export function Button({
  icon: Icon,
  pending,
  kind = 'secondary',
  small,
  className = '',
  children,
  disabled,
  type = 'button',
  ...props
}: ButtonProps) {
  return (
    <button
      {...props}
      type={type}
      disabled={disabled || pending}
      aria-busy={pending || undefined}
      className={`btn ${kind} ${small ? 'small-btn' : ''} ${className}`}
    >
      {pending ? <LoaderCircle className="spin" /> : Icon && <Icon />}
      {children}
    </button>
  )
}
export function IconButton({
  label,
  icon: Icon,
  className = '',
  ...button
}: ButtonProps & { label: string; icon: LucideIcon }) {
  return (
    <button
      className={'icon-btn ' + className}
      aria-label={label}
      title={label}
      type="button"
      {...button}
    >
      <Icon />
    </button>
  )
}
export function Tip({ text, children }: { text: ReactNode; children?: ReactNode }) {
  return (
    <Tooltip.Root>
      <Tooltip.Trigger asChild>
        {children || (
          <button type="button" aria-label={typeof text === 'string' ? text : 'Info'} className="tip">
            <Info />
          </button>
        )}
      </Tooltip.Trigger>
      <Tooltip.Portal>
        <Tooltip.Content className="tooltip" sideOffset={6}>
          {text}
          <Tooltip.Arrow />
        </Tooltip.Content>
      </Tooltip.Portal>
    </Tooltip.Root>
  )
}
export function Copy({ value }: { value: string }) {
  const t = useText()
  const [ok, set] = useState(false)
  useEffect(() => {
    if (ok) {
      const timer = setTimeout(() => set(false), 1600)
      return () => clearTimeout(timer)
    }
  }, [ok])
  return (
    <IconButton
      className="copy"
      icon={ok ? Check : CopyIcon}
      label={t('copy')}
      onClick={() => {
        void copyText(value).then(set)
      }}
    />
  )
}
export function Modal({
  title,
  subtitle,
  onClose,
  children,
  wide,
  drawer,
  footer,
  className = '',
}: {
  title: ReactNode
  subtitle?: ReactNode
  onClose: () => void
  children: ReactNode
  wide?: boolean
  drawer?: boolean
  footer?: ReactNode
  className?: string
}) {
  const t = useText()
  return (
    <Dialog.Root
      open
      onOpenChange={(v) => {
        if (!v) onClose()
      }}
    >
      <Dialog.Portal>
        <Dialog.Overlay className="overlay" />
        <Dialog.Content
          className={`dialog ${drawer ? 'drawer' : ''} ${wide ? 'wide' : ''} ${className}`}
          onOpenAutoFocus={(e) => {
            if (matchMedia('(max-width: 640px)').matches) e.preventDefault()
          }}
          {...(!subtitle ? { 'aria-describedby': undefined } : {})}
        >
          <header className="dialog-head">
            <div>
              <Dialog.Title>{title}</Dialog.Title>
              {subtitle && <Dialog.Description>{subtitle}</Dialog.Description>}
            </div>
            <Dialog.Close asChild>
              <button type="button" className="icon-btn" aria-label={t('close')}>
                <X />
              </button>
            </Dialog.Close>
          </header>
          <div className="dialog-body">{children}</div>
          {footer && <footer className="dialog-footer">{footer}</footer>}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
export function Confirm({
  title,
  description,
  yes,
  onCancel,
  onYes,
  pending,
  danger,
  disabled,
}: {
  title: string
  description: ReactNode
  yes?: string
  onCancel: () => void
  onYes: () => void
  pending?: boolean
  danger?: boolean
  disabled?: boolean
}) {
  const t = useText()
  return (
    <Modal
      title={title}
      onClose={onCancel}
      footer={
        <>
          <Button onClick={onCancel}>{t('cancel')}</Button>
          <Button
            kind={danger ? 'danger' : 'primary'}
            onClick={onYes}
            pending={pending}
            disabled={disabled}
          >
            {yes || t('confirm')}
          </Button>
        </>
      }
    >
      <div className="prose">{description}</div>
    </Modal>
  )
}
export type MenuOption = {
  title: string
  onSelect: () => void
  icon?: LucideIcon
  danger?: boolean
  disabled?: boolean
  checked?: boolean
  separator?: boolean
}
export function Dropdown({
  trigger,
  options,
  align = 'end',
  side = 'bottom',
}: {
  trigger: ReactNode
  options: MenuOption[]
  align?: 'start' | 'center' | 'end'
  side?: 'top' | 'bottom' | 'left' | 'right'
}) {
  return (
    <Menu.Root modal={false}>
      <Menu.Trigger asChild>{trigger}</Menu.Trigger>
      <Menu.Portal>
        <Menu.Content side={side} align={align} className="menu" sideOffset={7} collisionPadding={10}>
          {options.map(({ title, icon: Icon, onSelect, disabled, danger, checked, separator }, i) => (
            <div key={i}>
              {separator && <Menu.Separator className="separator" />}
              <Menu.Item onSelect={onSelect} disabled={disabled} className={danger ? 'red' : ''}>
                {Icon && <Icon />}
                <span>{title}</span>
                {checked && <Check className="menu-check" />}
              </Menu.Item>
            </div>
          ))}
        </Menu.Content>
      </Menu.Portal>
    </Menu.Root>
  )
}
export function Field({
  label,
  hint,
  wide,
  children,
}: {
  label: string
  hint?: ReactNode
  wide?: boolean
  children: ReactNode
}) {
  return (
    <label className={'field ' + (wide ? 'span2' : '')}>
      <span className="field-name">{label}</span>
      {children}
      {hint && <span className="field-hint">{hint}</span>}
    </label>
  )
}
export function Input({
  label,
  hint,
  wide,
  ...input
}: InputHTMLAttributes<HTMLInputElement> & { label: string; hint?: ReactNode; wide?: boolean }) {
  return (
    <Field label={label} hint={hint} wide={wide}>
      <input {...input} className="input" />
    </Field>
  )
}
export function NumberInput({
  label,
  value,
  onValue,
  ...input
}: Omit<InputHTMLAttributes<HTMLInputElement>, 'value' | 'onChange'> & {
  label: string
  value: number
  onValue: (n: number) => void
}) {
  const [raw, set] = useState(String(value))
  useEffect(() => {
    if (Number(raw) !== value) set(String(value))
  }, [value, raw])
  return (
    <Input
      label={label}
      type="number"
      inputMode="numeric"
      min={0}
      max={1000000000}
      required
      {...input}
      value={raw}
      onChange={(e) => {
        set(e.target.value)
        onValue(Number(e.target.value))
      }}
    />
  )
}
export function Select({ children, className = '', ...props }: SelectHTMLAttributes<HTMLSelectElement>) {
  return (
    <span className={'select ' + className}>
      <select {...props}>{children}</select>
      <ChevronDown />
    </span>
  )
}
export function Toggle({
  checked,
  onChange,
  label,
  disabled,
}: {
  checked: boolean
  onChange: (v: boolean) => void
  label: string
  disabled?: boolean
}) {
  return (
    <button
      className="toggle-option"
      role="switch"
      type="button"
      aria-checked={checked}
      disabled={disabled}
      onClick={() => onChange(!checked)}
    >
      <span className="toggle-track">
        <span />
      </span>
      <span>{label}</span>
    </button>
  )
}
export function Segmented({
  items,
  value,
  set,
  label,
}: {
  items: { id: string; title: string; icon?: LucideIcon }[]
  value: string
  set: (v: string) => void
  label: string
}) {
  return (
    <div className="segmented" role="group" aria-label={label}>
      {items.map(({ id, title, icon: Icon }) => (
        <button key={id} type="button" aria-pressed={value === id} onClick={() => set(id)}>
          {Icon && <Icon />}
          {title}
        </button>
      ))}
    </div>
  )
}
export function Meter({ value, max, label }: { value: number; max: number; label: string }) {
  const ratio = max ? Math.min(100, (value / max) * 100) : 0
  return (
    <div
      className="meter"
      role="meter"
      aria-valuenow={ratio}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-label={label}
    >
      <span
        style={{ width: ratio + '%' }}
        className={ratio >= 100 ? 'full' : ratio >= 80 ? 'high' : ''}
      />
    </div>
  )
}
export function Head({
  title,
  subtitle,
  children,
}: {
  title: ReactNode
  subtitle?: ReactNode
  children?: ReactNode
}) {
  return (
    <div className="page-head">
      <div>
        <h1>{title}</h1>
        {subtitle && <p className="page-sub">{subtitle}</p>}
      </div>
      {children && <div className="actions">{children}</div>}
    </div>
  )
}
export function Panel({
  title,
  subtitle,
  extra,
  children,
  className = '',
}: {
  title?: ReactNode
  subtitle?: ReactNode
  extra?: ReactNode
  children: ReactNode
  className?: string
}) {
  return (
    <section className={'panel ' + className}>
      {title && (
        <div className="panel-head">
          <div>
            <h2>{title}</h2>
            {subtitle && <p className="sub">{subtitle}</p>}
          </div>
          {extra}
        </div>
      )}
      {children}
    </section>
  )
}
export function Loading({ rows = 3 }: { rows?: number }) {
  const t = useText()
  return (
    <div className="loading" aria-label={t('loading')} role="status">
      {Array.from({ length: rows }, (_, i) => (
        <i key={i} />
      ))}
    </div>
  )
}
export function Empty({
  title,
  hint,
  icon: Icon = Inbox,
  children,
}: {
  title: string
  hint?: string
  icon?: LucideIcon
  children?: ReactNode
}) {
  return (
    <div className="empty">
      <div className="empty-icon">
        <Icon />
      </div>
      <h3>{title}</h3>
      {hint && <p>{hint}</p>}
      {children}
    </div>
  )
}
export function ErrorBox({ error, retry }: { error: unknown; retry?: () => void }) {
  const t = useText()
  return (
    <Empty title={t('loadFail')} hint={errorText(error)} icon={AlertCircle}>
      {retry && (
        <Button icon={RotateCw} onClick={retry}>
          {t('again')}
        </Button>
      )}
    </Empty>
  )
}
export function Notice({
  children,
  tone = 'blue',
}: {
  children: ReactNode
  tone?: 'green' | 'red' | 'blue' | 'amber'
}) {
  return (
    <div className={'notice ' + tone}>
      {tone === 'green' ? <CheckCircle2 /> : tone === 'red' ? <AlertCircle /> : <Info />}
      <div>{children}</div>
    </div>
  )
}
export function Status({
  status,
  children,
  dot = false,
}: {
  status: string
  children?: ReactNode
  dot?: boolean
}) {
  const t = useText()
  const success = [
    'ready',
    'accepted',
    'delivered',
    'enabled',
    'active',
    'present',
    'recovered',
  ].includes(status)
  const problem = [
    'dead',
    'unknown',
    'bounced',
    'complained',
    'circuit_open',
    'missing',
    'unavailable',
    'domain_denied',
    'failed',
  ].includes(status)
  const wait = [
    'waiting',
    'retry',
    'occupied',
    'concurrency',
    'probing',
    'per_minute',
    'per_day',
    'per_second',
    'per_hour',
    'per_month',
    'queue_delay',
    'budget',
  ].includes(status)
  const primary = ['sending', 'queued', 'selected', 'attempt', 'admin'].includes(status)
  const Icon = success
    ? CheckCircle2
    : problem
      ? status === 'unknown'
        ? ShieldAlert
        : XCircle
      : wait
        ? Clock3
        : primary
          ? CircleDashed
          : PauseCircle
  return (
    <span
      className={`badge ${success ? 'green' : problem ? 'red' : wait ? 'amber' : primary ? 'blue' : 'muted'}`}
    >
      {dot ? <i /> : <Icon />}
      {children || t(status)}
    </span>
  )
}
export function ProviderIcon({
  item,
  small = false,
}: {
  item: Pick<Provider, 'name'>
  small?: boolean
}) {
  const name = item.name.toLowerCase()
  const kind =
    name.includes('amazon') || name.includes('ses') || name.includes('aws')
      ? 'aws'
      : name.includes('mailgun')
        ? 'mailgun'
        : name.includes('resend')
          ? 'resend'
          : name.includes('postmark')
            ? 'postmark'
            : name.includes('sendgrid')
              ? 'sendgrid'
              : 'smtp'
  return (
    <span aria-hidden className={'provider-icon ' + kind + (small ? ' compact' : '')}>
      {kind === 'aws' ? (
        <svg viewBox="0 0 32 32" fill="none">
          <path d="M3 9h26v16H3z" fill="#ff9900" />
          <path d="m3 9 13 9L29 9" stroke="white" strokeWidth="2" />
          <path d="m3 25 9-9m17 9-9-9" stroke="#de7900" strokeWidth="1.5" />
          <path d="M4 6h24" stroke="#ef8c00" strokeWidth="2.5" strokeLinecap="round" />
        </svg>
      ) : kind === 'mailgun' ? (
        '@'
      ) : kind === 'resend' ? (
        'R'
      ) : kind === 'postmark' ? (
        <svg viewBox="0 0 32 32">
          <path
            d="M8 26 10 6h10c9 0 8 13-1 13h-4l-1 7zM16 10l-.6 5h3c3 0 4-5 1-5z"
            fill="currentColor"
            fillRule="evenodd"
          />
        </svg>
      ) : kind === 'sendgrid' ? (
        'S'
      ) : (
        <Mail />
      )}
    </span>
  )
}
export function Jump({ to, children }: { to: Route; children?: ReactNode }) {
  const t = useText()
  return (
    <Button kind="link" onClick={() => navigate(to)}>
      {children || t('allMail')}
      <ArrowRight />
    </Button>
  )
}
