package core

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/net/idna"
)

type ProviderConfig struct {
	Host        string   `json:"host"`
	Port        int      `json:"port"`
	TLS         string   `json:"tls"`
	Username    string   `json:"username"`
	Priority    int      `json:"priority"`
	Domains     []string `json:"domains"`
	PerSecond   int      `json:"per_second"`
	PerMinute   int      `json:"per_minute"`
	PerHour     int      `json:"per_hour"`
	PerDay      int      `json:"per_day"`
	PerMonth    int      `json:"per_month"`
	ResetDay    int      `json:"reset_day"`
	Timezone    string   `json:"timezone"`
	Concurrency int      `json:"concurrency"`
	CostMicros  int      `json:"cost_micros"`
	UTF8        bool     `json:"utf8"`
}
type Provider struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Config    ProviderConfig `json:"config"`
	Enabled   bool           `json:"enabled"`
	HasSecret bool           `json:"has_secret"`
	Failures  int            `json:"failures"`
	Cooldown  *time.Time     `json:"cooldown_until"`
	Probe     *time.Time     `json:"probe_until"`
	LastError string         `json:"last_error"`
	Latency   int            `json:"latency_ms"`
	Used      Usage          `json:"used"`
	State     string         `json:"state"`
	Revision  time.Time      `json:"revision"`
}
type Usage struct {
	Second     int `json:"second"`
	Minute     int `json:"minute"`
	Hour       int `json:"hour"`
	Day        int `json:"day"`
	Month      int `json:"month"`
	Concurrent int `json:"concurrent"`
}
type App struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Domains  []string `json:"domains"`
	CIDRs    []string `json:"cidrs"`
	Enabled  bool     `json:"enabled"`
	PerDay   int      `json:"per_day"`
	Priority int      `json:"priority"`
}
type Rule struct {
	Name     string   `json:"name"`
	AppID    string   `json:"app_id,omitempty"`
	Domain   string   `json:"domain,omitempty"`
	Strategy string   `json:"strategy"`
	TTL      int      `json:"ttl"`
	Targets  []Target `json:"targets"`
}
type Target struct {
	ID     string `json:"id"`
	Weight int    `json:"weight"`
}
type VersionedRules struct {
	Version   int64     `json:"version"`
	Rules     []Rule    `json:"rules"`
	Note      string    `json:"note"`
	Actor     string    `json:"actor"`
	CreatedAt time.Time `json:"created_at"`
}

func currentRules(ctx context.Context, q dbtx) (VersionedRules, error) {
	var r VersionedRules
	err := q.QueryRow(ctx, "SELECT version,rules,note,actor,created_at FROM versions ORDER BY version DESC LIMIT 1").Scan(&r.Version, &r.Rules, &r.Note, &r.Actor, &r.CreatedAt)
	return r, err
}
func domain(value string) string {
	name, err := idna.Lookup.ToASCII(strings.ToLower(strings.TrimSpace(value)))
	if err != nil || len(name) > 253 || !strings.Contains(name, ".") {
		return ""
	}
	for _, label := range strings.Split(name, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return ""
		}
	}
	return name
}
func configValid(p ProviderConfig) bool {
	if p.TLS != "tls" && p.TLS != "starttls" && p.TLS != "plain" {
		return false
	}
	if p.Port <= 0 || p.Port > 65535 || p.Priority < 0 || p.Priority > 100000 || p.Concurrency < 1 || p.Concurrency > 500 || p.ResetDay < 1 || p.ResetDay > 28 || p.Timezone == "" {
		return false
	}
	if _, err := time.LoadLocation(p.Timezone); err != nil {
		return false
	}
	if p.Host == "" || len(p.Host) > 253 || strings.ContainsAny(p.Host, " \t\r\n/@") || len(p.Username) > 320 || strings.ContainsAny(p.Username, "\r\n\x00") {
		return false
	}
	if _, err := netip.ParseAddr(p.Host); err != nil && domain(p.Host+".test") == "" {
		return false
	}
	for _, n := range []int{p.PerSecond, p.PerMinute, p.PerHour, p.PerDay, p.PerMonth, p.CostMicros} {
		if n < 0 || n > 1000000000 {
			return false
		}
	}
	return len(p.Domains) <= 100
}
func knownDomains(ctx context.Context, q dbtx, names []string) error {
	var n int
	if err := q.QueryRow(ctx, "SELECT count(*) FROM domains WHERE name=ANY($1)", names).Scan(&n); err != nil {
		return err
	}
	if n != len(names) {
		return invalid("invalid_domain")
	}
	return nil
}
func validateRules(ctx context.Context, q dbtx, rules []Rule) error {
	if len(rules) == 0 || len(rules) > 100 {
		return invalid("invalid_rules")
	}
	seen := map[string]bool{}
	for i, rule := range rules {
		if rule.Targets == nil {
			rules[i].Targets = []Target{}
		}
		pair := rule.AppID + "\x00" + rule.Domain
		if (i == len(rules)-1) != (rule.AppID == "" && rule.Domain == "") || seen[pair] || !validName(rule.Name) || rule.TTL < 60 || rule.TTL > 7*86400 || len(rule.Targets) > 50 {
			return invalid("invalid_rules")
		}
		seen[pair] = true
		if rule.Strategy != "priority" && rule.Strategy != "weighted" && rule.Strategy != "cost" {
			return invalid("invalid_rules")
		}
		if rule.AppID != "" {
			var domains []string
			err := q.QueryRow(ctx, "SELECT domains FROM apps WHERE id=$1", rule.AppID).Scan(&domains)
			if errors.Is(err, pgx.ErrNoRows) || (err == nil && rule.Domain != "" && !slices.Contains(domains, rule.Domain)) {
				return invalid("invalid_app")
			}
			if err != nil {
				return err
			}
		} else if rule.Domain != "" {
			if err := knownDomains(ctx, q, []string{rule.Domain}); err != nil {
				return err
			}
		}
		ids := make([]string, 0, len(rule.Targets))
		for _, t := range rule.Targets {
			if t.Weight < 1 || t.Weight > 10000 {
				return invalid("invalid_rules")
			}
			ids = append(ids, t.ID)
		}
		if len(ids) > 0 {
			var count int
			if err := q.QueryRow(ctx, "SELECT count(*) FROM providers WHERE id=ANY($1)", ids).Scan(&count); err != nil {
				return err
			}
			if count != len(ids) {
				return invalid("invalid_provider")
			}
		}
	}
	return nil
}
func (r VersionedRules) match(appID, name string) Rule {
	for _, rule := range r.Rules {
		if (rule.AppID == "" || rule.AppID == appID) && (rule.Domain == "" || rule.Domain == name) {
			return rule
		}
	}
	return Rule{}
}
func score(seed string, t Target) float64 {
	// Exponential races give a stable, weighted order without replacement.
	h := sha256.Sum256([]byte(seed + "/" + t.ID))
	u := (float64(binary.BigEndian.Uint64(h[:])>>11) + 1) / (1<<53 + 1)
	return -math.Log(u) / float64(max(1, t.Weight))
}
func (r Rule) ordered(providers []Provider, seed string) []Provider {
	type order struct {
		p    Provider
		rank float64
	}
	byID := map[string]Provider{}
	var targets []Target
	for _, p := range providers {
		byID[p.ID] = p
		targets = append(targets, Target{ID: p.ID, Weight: 1})
	}
	if len(r.Targets) > 0 {
		targets = r.Targets
	}
	list := make([]order, 0, len(targets))
	for i, t := range targets {
		p, ok := byID[t.ID]
		if !ok {
			continue
		}
		rank := float64(i)
		if r.Strategy == "weighted" {
			rank = score(seed, t)
		}
		if r.Strategy == "cost" {
			rank = float64(p.Config.CostMicros)
		}
		list = append(list, order{p, rank})
	}
	slices.SortStableFunc(list, func(a, b order) int {
		if a.rank < b.rank {
			return -1
		}
		if a.rank > b.rank {
			return 1
		}
		return 0
	})
	result := make([]Provider, 0, len(list))
	for _, item := range list {
		result = append(result, item.p)
	}
	return result
}
func (p Provider) windows(now time.Time) (time.Time, time.Time) {
	loc, err := time.LoadLocation(p.Config.Timezone)
	if err != nil {
		loc = time.UTC
	}
	local := now.In(loc)
	y, m, d := local.Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, loc)
	reset := max(1, p.Config.ResetDay)
	if d < reset {
		m--
	}
	month := time.Date(y, m, reset, 0, 0, 0, 0, loc)
	return day, month
}
func (p Provider) reason(now time.Time, from, header string, utf8 bool) string {
	if !p.Enabled {
		return "disabled"
	}
	if from != "" && len(p.Config.Domains) > 0 && (!slices.Contains(p.Config.Domains, from) || !slices.Contains(p.Config.Domains, header)) {
		return "domain_denied"
	}
	if utf8 && !p.Config.UTF8 {
		return "utf8_required"
	}
	if p.Cooldown != nil && p.Cooldown.After(now) {
		return "circuit_open"
	}
	if p.Probe != nil && p.Probe.After(now) {
		return "probing"
	}
	for _, l := range []struct {
		n, max int
		code   string
	}{
		{p.Used.Concurrent, p.Config.Concurrency, "concurrency"},
		{p.Used.Second, p.Config.PerSecond, "per_second"}, {p.Used.Minute, p.Config.PerMinute, "per_minute"},
		{p.Used.Hour, p.Config.PerHour, "per_hour"}, {p.Used.Day, p.Config.PerDay, "per_day"},
		{p.Used.Month, p.Config.PerMonth, "per_month"},
	} {
		if l.max > 0 && l.n >= l.max {
			return l.code
		}
	}
	return "ready"
}

const providerSelect = `SELECT id,name,config,enabled,secret IS NOT NULL,failures,cooldown_until,probe_until,last_error,latency_ms,updated_at FROM providers`

func scanProvider(row pgx.Row) (Provider, error) {
	var p Provider
	err := row.Scan(&p.ID, &p.Name, &p.Config, &p.Enabled, &p.HasSecret, &p.Failures, &p.Cooldown, &p.Probe, &p.LastError, &p.Latency, &p.Revision)
	return p, err
}
func loadProviders(ctx context.Context, q dbtx, withUsage bool) ([]Provider, error) {
	rows, err := q.Query(ctx, providerSelect+` ORDER BY (config->>'priority')::int,created_at,id`)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Provider, error) { return scanProvider(row) })
	if err != nil {
		return nil, err
	}
	if withUsage {
		for i := range all {
			if err := all[i].usage(ctx, q, time.Now(), true); err != nil {
				return nil, err
			}
		}
	}
	return all, nil
}
func (p *Provider) usage(ctx context.Context, q dbtx, now time.Time, all bool) error {
	day, month := p.windows(now)
	lookback := time.Minute
	if all || p.Config.PerHour > 0 {
		lookback = time.Hour
	}
	var u Usage
	err := q.QueryRow(ctx, `SELECT
  count(*) FILTER (WHERE created_at>$2::timestamptz-interval '1 second'),
  count(*) FILTER (WHERE created_at>$2::timestamptz-interval '1 minute'),count(*),
  COALESCE((SELECT used FROM quota_totals WHERE provider_id=$1 AND bucket='day' AND starts_at=$3),0),
  COALESCE((SELECT used FROM quota_totals WHERE provider_id=$1 AND bucket='month' AND starts_at=$4),0),
  (SELECT count(*) FROM deliveries WHERE provider_id=$1 AND status='sending' AND lease_until>$2)
  FROM reservations WHERE provider_id=$1 AND created_at>$5`, p.ID, now, day, month, now.Add(-lookback)).Scan(&u.Second, &u.Minute, &u.Hour, &u.Day, &u.Month, &u.Concurrent)
	if err != nil {
		return err
	}
	p.Used = u
	p.State = p.reason(now, "", "", false)
	return nil
}
func (p Provider) take(ctx context.Context, tx pgx.Tx, delivery string, now time.Time) error {
	day, month := p.windows(now)
	if _, err := tx.Exec(ctx, `INSERT INTO reservations(id,delivery_id,provider_id,created_at) VALUES($1,$2,$3,$4)`, id(), delivery, p.ID, now); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO quota_totals(provider_id,bucket,starts_at,used) VALUES ($1,'day',$2,1),($1,'month',$3,1)
 ON CONFLICT(provider_id,bucket,starts_at) DO UPDATE SET used=quota_totals.used+1`, p.ID, day, month)
	return err
}
func (p Provider) recalculate(ctx context.Context, q dbtx) error {
	day, month := p.windows(time.Now())
	for key, start := range map[string]time.Time{"day": day, "month": month} {
		_, err := q.Exec(ctx, `INSERT INTO quota_totals(provider_id,bucket,starts_at,used)
    SELECT $1::text,$2::text,$3::timestamptz,count(*) FROM reservations WHERE provider_id=$1 AND created_at>=$3
    ON CONFLICT(provider_id,bucket,starts_at) DO UPDATE SET used=EXCLUDED.used`, p.ID, key, start)
		if err != nil {
			return err
		}
	}
	return nil
}
