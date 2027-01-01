-- All schema changes run under a transaction-scoped advisory lock at startup.
CREATE TABLE IF NOT EXISTS instance (
  singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
  schema_version integer NOT NULL DEFAULT 1,
  key_check bytea NOT NULL,
  demo boolean NOT NULL,
  settings jsonb NOT NULL,
  webhook bytea,
  callback_key bytea,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS users (
  id text PRIMARY KEY,
  email text NOT NULL UNIQUE,
  name text NOT NULL,
  role text NOT NULL CHECK (role IN ('admin','operator','viewer')),
  password bytea NOT NULL,
  enabled boolean NOT NULL DEFAULT true,
  totp bytea,
  last_totp bigint NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now(),
  last_login timestamptz
);
CREATE TABLE IF NOT EXISTS sessions (
  token bytea PRIMARY KEY,
  user_id text REFERENCES users(id) ON DELETE CASCADE NOT NULL,
  expires_at timestamptz NOT NULL,
  pending_totp bytea
);
CREATE INDEX IF NOT EXISTS session_expiry ON sessions(expires_at);
CREATE TABLE IF NOT EXISTS domains (
  name text PRIMARY KEY,
  enabled boolean NOT NULL DEFAULT true,
  selector text NOT NULL DEFAULT 'default',
  records jsonb NOT NULL DEFAULT '{}',
  checked_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS apps (
  id text PRIMARY KEY,
  name text UNIQUE NOT NULL,
  domains text[] NOT NULL CHECK (cardinality(domains)>0),
  cidrs text[] NOT NULL DEFAULT '{}',
  enabled boolean NOT NULL DEFAULT true,
  per_day integer NOT NULL DEFAULT 0,
  priority integer NOT NULL DEFAULT 0,
  smtp_hash bytea NOT NULL,
  api_hash bytea UNIQUE NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  rotated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS providers (
  id text PRIMARY KEY,
  name text UNIQUE NOT NULL,
  config jsonb NOT NULL,
  secret bytea,
  enabled boolean NOT NULL DEFAULT true,
  failures integer NOT NULL DEFAULT 0,
  cooldown_until timestamptz,
  probe_until timestamptz,
  last_error text NOT NULL DEFAULT '',
  latency_ms integer NOT NULL DEFAULT 0,
  updated_at timestamptz NOT NULL DEFAULT now(),
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS versions (
  version bigserial PRIMARY KEY,
  rules jsonb NOT NULL,
  note text NOT NULL,
  actor text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO versions (rules,note,actor)
SELECT '[{"name":"Default","strategy":"priority","ttl":86400,"targets":[]}]'::jsonb, 'initial', 'system'
WHERE NOT EXISTS (SELECT 1 FROM versions);

-- A message stores the immutable input, a delivery tracks each independent recipient.
CREATE TABLE IF NOT EXISTS messages (
  id text PRIMARY KEY,
  app_id text NOT NULL REFERENCES apps(id),
  source text NOT NULL,
  sender text NOT NULL,
  header_domain text NOT NULL,
  size_bytes integer NOT NULL,
  utf8 boolean NOT NULL,
  version bigint NOT NULL REFERENCES versions(version),
  rule jsonb NOT NULL,
  idem_key text,
  request_hash bytea,
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL,
  UNIQUE (app_id,idem_key)
);
CREATE INDEX IF NOT EXISTS message_app_time ON messages(app_id,created_at DESC);
CREATE INDEX IF NOT EXISTS message_time ON messages(created_at DESC);
CREATE TABLE IF NOT EXISTS bodies (
  message_id text PRIMARY KEY REFERENCES messages(id) ON DELETE CASCADE,
  mime bytea NOT NULL
);
CREATE TABLE IF NOT EXISTS deliveries (
  id text PRIMARY KEY,
  message_id text NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
  recipient text NOT NULL,
  status text NOT NULL CHECK (status IN ('queued','sending','waiting','retry','accepted','delivered','bounced','complained','unknown','dead','expired','cancelled','suppressed')),
  reason text NOT NULL DEFAULT '',
  priority integer NOT NULL DEFAULT 0,
  provider_id text,
  attempts integer NOT NULL DEFAULT 0,
  next_at timestamptz NOT NULL DEFAULT now(),
  lease text,
  lease_until timestamptz,
  uncertain boolean NOT NULL DEFAULT false,
  latency_ms integer NOT NULL DEFAULT 0,
  cost_micros bigint NOT NULL DEFAULT 0,
  accepted_at timestamptz,
  updated_at timestamptz NOT NULL DEFAULT now(),
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE(message_id,recipient)
);
CREATE INDEX IF NOT EXISTS delivery_due ON deliveries(priority DESC,next_at,id) WHERE status IN ('queued','waiting','retry');
CREATE INDEX IF NOT EXISTS delivery_provider ON deliveries(provider_id,lease_until) WHERE status='sending';
CREATE INDEX IF NOT EXISTS delivery_state ON deliveries(status,created_at DESC);
CREATE INDEX IF NOT EXISTS delivery_time ON deliveries(created_at DESC,id DESC);
CREATE INDEX IF NOT EXISTS delivery_recipient ON deliveries(lower(recipient));
CREATE INDEX IF NOT EXISTS delivery_accepted ON deliveries(accepted_at) WHERE accepted_at IS NOT NULL;
CREATE TABLE IF NOT EXISTS reservations (
  id text PRIMARY KEY,
  delivery_id text NOT NULL,
  provider_id text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS provider_windows ON reservations(provider_id,created_at DESC);
CREATE INDEX IF NOT EXISTS reservations_time ON reservations(created_at);
CREATE TABLE IF NOT EXISTS events (
  id bigserial PRIMARY KEY,
  delivery_id text REFERENCES deliveries(id) ON DELETE CASCADE NOT NULL,
  kind text NOT NULL,
  provider_id text,
  detail text NOT NULL DEFAULT '',
  smtp_code integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX IF NOT EXISTS event_detail ON events(delivery_id,id);
ALTER TABLE events ADD COLUMN IF NOT EXISTS quota jsonb;
CREATE TABLE IF NOT EXISTS suppressions (
  address text PRIMARY KEY,
  reason text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS receipts (
  id text PRIMARY KEY,
  delivery_id text NOT NULL REFERENCES deliveries(id) ON DELETE CASCADE,
  outcome text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS audits (
  id bigserial PRIMARY KEY,
  actor text NOT NULL,
  action text NOT NULL,
  target text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS alerts (
  id bigserial PRIMARY KEY,
  kind text NOT NULL,
  subject text NOT NULL,
  count integer NOT NULL DEFAULT 1,
  acknowledged_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  notify_at timestamptz,
  notify_attempts integer NOT NULL DEFAULT 0,
  notified_at timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS open_alert ON alerts(kind,subject) WHERE acknowledged_at IS NULL;
CREATE INDEX IF NOT EXISTS alert_jobs ON alerts(notify_at) WHERE notify_at IS NOT NULL;
-- Calendar quotas use cached counters, so routing cost does not grow with monthly volume.
CREATE TABLE IF NOT EXISTS quota_totals (
  provider_id text NOT NULL,
  bucket text NOT NULL,
  starts_at timestamptz NOT NULL,
  used bigint NOT NULL,
  PRIMARY KEY(provider_id,bucket,starts_at)
);
