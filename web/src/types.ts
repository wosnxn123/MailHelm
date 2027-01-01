export type Role = 'admin' | 'operator' | 'viewer'
export type User = { id: string; name: string; email: string; role: Role; mfa: boolean }
export type Session = { user: User | null; setup: boolean; demo: boolean; version: string }
export type Channel = {
  host: string
  port: number
  tls: 'plain' | 'tls' | 'starttls'
  username: string
  priority: number
  domains: string[]
  per_second: number
  per_minute: number
  per_hour: number
  per_day: number
  per_month: number
  reset_day: number
  timezone: string
  concurrency: number
  cost_micros: number
  utf8: boolean
}
export type Usage = {
  second: number
  minute: number
  hour: number
  day: number
  month: number
  concurrent: number
}
export type Provider = {
  id: string
  name: string
  config: Channel
  enabled: boolean
  has_secret: boolean
  failures: number
  cooldown_until: string | null
  probe_until: string | null
  last_error: string
  latency_ms: number
  used: Usage
  state: string
  revision: string
}
export type App = {
  id: string
  name: string
  domains: string[]
  cidrs: string[]
  enabled: boolean
  per_day: number
  priority: number
  used_today: number
  rotated_at: string
}
export type Domain = {
  name: string
  selector: string
  enabled: boolean
  records: Record<string, string>
  checked_at: string | null
}
export type Target = { id: string; weight: number }
export type Rule = {
  name: string
  app_id?: string
  domain?: string
  ttl: number
  strategy: 'priority' | 'cost' | 'weighted'
  targets: Target[]
}
export type Policy = { version: number; rules: Rule[]; note: string; actor: string; created_at: string }
export type Settings = {
  name: string
  timezone: string
  max_attempts: number
  retry_base: number
  failure_threshold: number
  cooldown: number
  body_hours: number
  error_days: number
  history_days: number
  queue_warning: number
  budget_usd: number
  webhook_type: string
}
export type Workspace = {
  settings: Settings
  apps: App[]
  domains: Domain[]
  providers: Provider[]
  routes: Policy
  alerts: number
  queue: number
  webhook: boolean
  callback: boolean
  smtp_port: string
  smtp_tls: boolean
  smtp_local: boolean
  workers: number
  max_bytes: number
}
export type Delivery = {
  id: string
  message_id: string
  sender: string
  recipient: string
  source: string
  app_id: string
  app_name: string
  status: string
  reason: string
  attempts: number
  created_at: string
  updated_at: string
  accepted_at: string | null
  next_at: string
  expires_at: string
  latency_ms: number
  provider_id: string | null
  provider_name: string
  version: number
  rule_name: string
  cost_micros: number
  size_bytes: number
}
export type EventRow = {
  quota?: { name: string; used: number; limit: number }[] | null
  kind: string
  detail: string
  provider_id: string | null
  provider_name: string | null
  smtp_code: number
  created_at: string
}
export type MessageDetail = {
  item: Delivery
  events: EventRow[]
  has_body: boolean
  recipients: Delivery[]
}
export type MessageList = { items: Delivery[]; count: number; page: number; limit: number }
export type Totals = {
  total: number
  accepted: number
  delivered: number
  pending: number
  unknown: number
  rejected: number
  failed: number
  cost_micros: number
  p95: number
}
export type Bin = {
  at: string
  total: number
  accepted: number
  failed: number
  pending: number
  latency: number
  rejected: number
  previous_total: number
  previous_accepted: number
  previous_failed: number
}
export type Summary = {
  current: Totals
  previous: Totals
  series: Bin[]
  by_provider: {
    provider_id: string
    total: number
    accepted: number
    failed: number
    cost_micros: number
  }[]
  recent: Delivery[]
  backlog: { age: number; total: number; status: string }[]
  month_cost: number
  from: string
  to: string
}
export type Simulation = {
  rule: Rule
  version: number
  outcome: string
  choice: string
  providers: { id: string; name: string; reason: string; used: Usage; per_minute: number }[]
  draft: boolean
}
export type Member = User & { enabled: boolean; created_at: string; last_login: string | null }
export type Audit = { id: number; actor: string; action: string; target: string; created_at: string }
export type Alert = {
  id: number
  kind: string
  subject: string
  count: number
  acknowledged_at: string | null
  created_at: string
  updated_at: string
  notify_attempts: number
  notified_at: string | null
}
export type Suppression = { address: string; reason: string; created_at: string }
export type Route =
  | 'home'
  | 'messages'
  | 'queue'
  | 'providers'
  | 'routes'
  | 'apps'
  | 'domains'
  | 'alerts'
  | 'settings'
  | 'team'
  | 'suppressions'
  | 'usage'
  | 'docs'
  | 'account'
export type TrendRange = '1h' | '24h' | '7d' | '30d'
