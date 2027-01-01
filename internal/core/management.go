package core

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func (s *Server) state(a request) (any, error) {
	cfg, err := settings(a.ctx, s.db)
	if err != nil {
		return nil, err
	}
	domains, err := readRows(a.ctx, s.db, "SELECT * FROM domains ORDER BY created_at")
	if err != nil {
		return nil, err
	}
	apps, err := readRows(a.ctx, s.db, `SELECT id,name,domains,cidrs,enabled,per_day,priority,created_at,rotated_at,
  (SELECT count(*) FROM messages m JOIN deliveries d ON d.message_id=m.id WHERE m.app_id=apps.id AND m.created_at>=date_trunc('day',now())) AS used_today
  FROM apps ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	providers, err := loadProviders(a.ctx, s.db, true)
	if err != nil {
		return nil, err
	}
	if a.user.Role != "admin" {
		for i := range providers {
			providers[i].Config.Username = ""
		}
		for _, app := range apps {
			app["cidrs"] = []string{}
		}
	}
	rules, err := currentRules(a.ctx, s.db)
	if err != nil {
		return nil, err
	}
	var alerts, queue int
	var hook, callback bool
	err = s.db.QueryRow(a.ctx, `SELECT (SELECT count(*) FROM alerts WHERE acknowledged_at IS NULL),
  (SELECT count(*) FROM deliveries WHERE status IN('queued','sending','retry','waiting')),
  webhook IS NOT NULL,callback_key IS NOT NULL FROM instance`).Scan(&alerts, &queue, &hook, &callback)
	if err != nil {
		return nil, err
	}
	_, port, _ := net.SplitHostPort(s.cfg.SMTPAddr)
	return M{"settings": cfg, "apps": apps, "domains": domains, "providers": providers, "routes": rules, "alerts": alerts, "queue": queue, "webhook": hook, "callback": callback,
		"smtp_port": port, "smtp_tls": s.cfg.TLS != nil, "smtp_local": s.cfg.AllowLocalSMTP, "workers": s.cfg.Workers, "max_bytes": maxBytes}, nil
}
func (s *Server) saveProvider(a request) (any, error) {
	var in struct {
		ID       string         `json:"id"`
		Name     string         `json:"name"`
		Config   ProviderConfig `json:"config"`
		Enabled  bool           `json:"enabled"`
		Secret   string         `json:"secret"`
		Clear    bool           `json:"clear_secret"`
		Revision *time.Time     `json:"revision"`
	}
	if err := a.decode(&in); err != nil {
		return nil, err
	}
	p := &in.Config
	p.Host = strings.TrimSpace(p.Host)
	if !validName(in.Name) || !configValid(*p) || len(in.Secret) > 2048 || strings.ContainsAny(in.Secret, "\x00\r\n") {
		return nil, invalid("invalid_provider")
	}
	if p.TLS == "plain" && !s.cfg.AllowLocalSMTP {
		return nil, invalid("tls_required")
	}
	if p.Domains == nil {
		p.Domains = []string{}
	}
	if err := knownDomains(a.ctx, s.db, p.Domains); err != nil {
		return nil, err
	}
	err := pgx.BeginFunc(a.ctx, s.db, func(tx pgx.Tx) error {
		var secret []byte
		create := in.ID == ""
		if create {
			in.ID = id()
		} else {
			var old ProviderConfig
			var rev time.Time
			if err := tx.QueryRow(a.ctx, "SELECT config,secret,updated_at FROM providers WHERE id=$1 FOR UPDATE", in.ID).Scan(&old, &secret, &rev); err != nil {
				return err
			}
			if in.Revision != nil && !in.Revision.Equal(rev) {
				return conflict("stale")
			}
			// Never send an existing credential to a changed destination.
			if p.Host != old.Host || p.Port != old.Port || p.TLS != old.TLS || p.Username != old.Username || in.Clear {
				secret = nil
			}
		}
		if p.Username == "" {
			secret = nil
		} else if in.Secret != "" {
			secret = s.seal("provider:"+in.ID, []byte(in.Secret))
		}
		if p.Username != "" && len(secret) == 0 {
			return invalid("password_required")
		}
		if create {
			if _, err := tx.Exec(a.ctx, "INSERT INTO providers(id,name,config,secret,enabled) VALUES ($1,$2,$3,$4,$5)", in.ID, in.Name, p, secret, in.Enabled); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(a.ctx, `UPDATE providers SET name=$2,config=$3,secret=$4,enabled=$5,updated_at=clock_timestamp(),failures=0,cooldown_until=NULL,probe_until=NULL,last_error='' WHERE id=$1`, in.ID, in.Name, p, secret, in.Enabled); err != nil {
				return err
			}
			if err := (Provider{ID: in.ID, Config: *p}).recalculate(a.ctx, tx); err != nil {
				return err
			}
		}
		return audit(a.ctx, tx, a.user.Email, "provider.save", in.ID)
	})
	if err == nil {
		s.kick()
	}
	return M{"id": in.ID}, err
}

func (s *Server) providerAction(a request) (any, error) {
	action := a.r.PathValue("action")
	if action == "test" {
		if a.user.Role != "admin" {
			return nil, denied()
		}
		p, err := scanProvider(s.db.QueryRow(a.ctx, providerSelect+" WHERE id=$1", a.id()))
		if err != nil {
			return nil, err
		}
		var secret []byte
		if err := s.db.QueryRow(a.ctx, "SELECT secret FROM providers WHERE id=$1 AND updated_at=$2", a.id(), p.Revision).Scan(&secret); err != nil {
			return nil, err
		}
		if err := audit(a.ctx, s.db, a.user.Email, "provider.test", p.ID); err != nil {
			return nil, err
		}
		if s.cfg.Demo {
			return M{"ok": true, "latency_ms": p.Latency, "sandbox": true}, nil
		}
		start := time.Now()
		conn, problem := s.connect(a.ctx, p, secret)
		if conn == nil {
			return M{"ok": false, "reason": problem.stage, "smtp_code": problem.code}, nil
		}
		conn.raw.Close()
		return M{"ok": true, "latency_ms": time.Since(start).Milliseconds()}, nil
	}
	if action != "enable" && action != "disable" && action != "reset" && action != "delete" {
		return nil, invalid("invalid_action")
	}
	if action == "delete" && a.user.Role != "admin" {
		return nil, denied()
	}
	err := pgx.BeginFunc(a.ctx, s.db, func(tx pgx.Tx) error {
		if action == "delete" {
			if _, err := tx.Exec(a.ctx, "SELECT pg_advisory_xact_lock(90987002)"); err != nil {
				return err
			}
			v, err := currentRules(a.ctx, tx)
			if err != nil {
				return err
			}
			for _, r := range v.Rules {
				for _, target := range r.Targets {
					if target.ID == a.id() {
						return conflict("in_use")
					}
				}
			}
			var busy bool
			if err := tx.QueryRow(a.ctx, `SELECT EXISTS(SELECT FROM deliveries d JOIN messages m ON m.id=d.message_id
    WHERE d.status IN ('queued','sending','waiting','retry') AND (d.provider_id=$1 OR m.rule->'targets' @> jsonb_build_array(jsonb_build_object('id',$1::text))))`, a.id()).Scan(&busy); err != nil {
				return err
			}
			if busy {
				return conflict("in_use")
			}
			tag, err := tx.Exec(a.ctx, "DELETE FROM providers WHERE id=$1 AND NOT enabled", a.id())
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return conflict("disable_first")
			}
		} else {
			tag, err := tx.Exec(a.ctx, `UPDATE providers SET enabled=CASE WHEN $2='reset' THEN enabled ELSE $2='enable' END,
    failures=0,cooldown_until=NULL,probe_until=NULL,last_error='',updated_at=clock_timestamp() WHERE id=$1`, a.id(), action)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return notFound()
			}
		}
		return audit(a.ctx, tx, a.user.Email, "provider."+action, a.id())
	})
	if err == nil {
		s.kick()
	}
	return M{"ok": true}, err
}
func issueAppKeys(ctx context.Context, tx pgx.Tx, appID string) (M, error) {
	smtpPass, apiKey := "mh_smtp_"+randomToken(), "mh_api_"+randomToken()
	tag, err := tx.Exec(ctx, "UPDATE apps SET smtp_hash=$1,api_hash=$2,rotated_at=now() WHERE id=$3", digest(smtpPass), digest(apiKey), appID)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, notFound()
	}
	return M{"id": appID, "smtp_password": smtpPass, "api_key": apiKey}, nil
}
func (s *Server) saveApp(a request) (any, error) {
	var in App
	if err := a.decode(&in); err != nil {
		return nil, err
	}
	if !validName(in.Name) || len(in.Domains) == 0 || len(in.Domains) > 100 || len(in.CIDRs) > 100 || in.PerDay < 0 || in.PerDay > 1_000_000_000 || in.Priority < 0 || in.Priority > 2 {
		return nil, invalid("invalid_app")
	}
	for _, network := range in.CIDRs {
		if _, err := netip.ParsePrefix(network); err != nil {
			return nil, invalid("invalid_cidr")
		}
	}
	if in.CIDRs == nil {
		in.CIDRs = []string{}
	}
	if err := knownDomains(a.ctx, s.db, in.Domains); err != nil {
		return nil, err
	}
	var result M
	err := pgx.BeginFunc(a.ctx, s.db, func(tx pgx.Tx) error {
		if in.ID == "" {
			in.ID = "app_" + strings.ReplaceAll(id()[:18], "-", "")
			_, err := tx.Exec(a.ctx, `INSERT INTO apps(id,name,domains,cidrs,per_day,priority,enabled,smtp_hash,api_hash) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, in.ID, in.Name, in.Domains, in.CIDRs, in.PerDay, in.Priority, in.Enabled, digest(randomToken()), digest(randomToken()))
			if err != nil {
				return err
			}
			result, err = issueAppKeys(a.ctx, tx, in.ID)
			if err != nil {
				return err
			}
		} else {
			tag, err := tx.Exec(a.ctx, `UPDATE apps SET name=$2,domains=$3,cidrs=$4,per_day=$5,priority=$6,enabled=$7 WHERE id=$1`, in.ID, in.Name, in.Domains, in.CIDRs, in.PerDay, in.Priority, in.Enabled)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return notFound()
			}
			result = M{"id": in.ID}
		}
		return audit(a.ctx, tx, a.user.Email, "app.save", in.ID)
	})
	return result, err
}
func (s *Server) rotateApp(a request) (any, error) {
	var result M
	err := pgx.BeginFunc(a.ctx, s.db, func(tx pgx.Tx) error {
		var err error
		result, err = issueAppKeys(a.ctx, tx, a.id())
		if err != nil {
			return err
		}
		return audit(a.ctx, tx, a.user.Email, "app.rotate", a.id())
	})
	return result, err
}
func (s *Server) saveDomain(a request) (any, error) {
	var in struct {
		Name     string `json:"name"`
		Selector string `json:"selector"`
		Enabled  bool   `json:"enabled"`
	}
	if err := a.decode(&in); err != nil {
		return nil, err
	}
	name := domain(in.Name)
	if name == "" || domain(in.Selector+".test") == "" || len(in.Selector) > 63 || strings.Contains(in.Selector, ".") {
		return nil, invalid("invalid_domain")
	}
	err := pgx.BeginFunc(a.ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(a.ctx, `INSERT INTO domains(name,selector,enabled) VALUES($1,$2,$3)
   ON CONFLICT(name) DO UPDATE SET selector=$2,enabled=$3,
   checked_at=CASE WHEN domains.selector=$2 THEN domains.checked_at ELSE NULL END,
   records=CASE WHEN domains.selector=$2 THEN domains.records ELSE '{}'::jsonb END`, name, in.Selector, in.Enabled); err != nil {
			return err
		}
		return audit(a.ctx, tx, a.user.Email, "domain.save", name)
	})
	return M{"name": name}, err
}
func (s *Server) checkDomain(a request) (any, error) {
	var selector string
	if err := s.db.QueryRow(a.ctx, "SELECT selector FROM domains WHERE name=$1", a.id()).Scan(&selector); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 7*time.Second)
	defer cancel()
	result := map[string]string{}
	for _, item := range []struct{ name, prefix, host string }{
		{"spf", "v=spf1", a.id()}, {"dkim", "v=dkim1", selector + "._domainkey." + a.id()}, {"dmarc", "v=dmarc1", "_dmarc." + a.id()},
	} {
		if s.cfg.Demo {
			result[item.name] = "present"
			continue
		}
		records, err := net.DefaultResolver.LookupTXT(ctx, item.host+".")
		status := "missing"
		var dnsError *net.DNSError
		if err != nil && (!errors.As(err, &dnsError) || !dnsError.IsNotFound) {
			status = "unavailable"
		}
		for _, record := range records {
			text := strings.ToLower(strings.TrimSpace(record))
			if strings.HasPrefix(text, item.prefix) || item.name == "dkim" && strings.HasPrefix(text, "p=") {
				status = "present"
			}
		}
		result[item.name] = status
	}
	tag, err := s.db.Exec(a.ctx, "UPDATE domains SET checked_at=now(),records=$1 WHERE name=$2 AND selector=$3", result, a.id(), selector)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, conflict("stale")
	}
	return result, nil
}
func (s *Server) history(a request) (any, error) {
	return readRows(a.ctx, s.db, `SELECT version,rules,note,actor,created_at FROM versions ORDER BY version DESC LIMIT 50`)
}
func (s *Server) publish(a request) (any, error) {
	var in struct {
		Base     int64  `json:"base"`
		Rules    []Rule `json:"rules"`
		Note     string `json:"note"`
		Rollback int64  `json:"rollback"`
	}
	if err := a.decode(&in); err != nil {
		return nil, err
	}
	if len(in.Note) > 200 {
		return nil, invalid("invalid_rules")
	}
	var version int64
	err := pgx.BeginFunc(a.ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(a.ctx, "SELECT pg_advisory_xact_lock(90987002)"); err != nil {
			return err
		}
		active, err := currentRules(a.ctx, tx)
		if err != nil {
			return err
		}
		if active.Version != in.Base {
			return conflict("stale")
		}
		action := "rules.publish"
		if in.Rollback > 0 {
			if err := tx.QueryRow(a.ctx, "SELECT rules FROM versions WHERE version=$1", in.Rollback).Scan(&in.Rules); err != nil {
				return err
			}
			action = "rules.rollback"
		}
		if err := validateRules(a.ctx, tx, in.Rules); err != nil {
			return err
		}
		if err := tx.QueryRow(a.ctx, "INSERT INTO versions(rules,note,actor) VALUES($1,$2,$3) RETURNING version", in.Rules, in.Note, a.user.Email).Scan(&version); err != nil {
			return err
		}
		return audit(a.ctx, tx, a.user.Email, action, string(jsonBytes(version)))
	})
	return M{"version": version}, err
}
func (s *Server) simulate(a request) (any, error) {
	var in struct {
		AppID    string `json:"app_id"`
		Domain   string `json:"domain"`
		Scenario string `json:"scenario"`
		Seed     string `json:"seed"`
		Rules    []Rule `json:"rules"`
		UTF8     bool   `json:"utf8"`
	}
	if err := a.decode(&in); err != nil {
		return nil, err
	}
	if !slices.Contains([]string{"live", "healthy", "capped", "busy", "timeout", "outage"}, in.Scenario) {
		return nil, invalid("invalid_action")
	}
	if _, err := authorizeSender(a.ctx, s.db, in.AppID, in.Domain, in.Domain); err != nil {
		return nil, err
	}
	current, err := currentRules(a.ctx, s.db)
	if err != nil {
		return nil, err
	}
	if in.Rules != nil {
		if err := validateRules(a.ctx, s.db, in.Rules); err != nil {
			return nil, err
		}
		current.Rules = in.Rules
	}
	providers, err := loadProviders(a.ctx, s.db, true)
	if err != nil {
		return nil, err
	}
	rule := current.match(in.AppID, in.Domain)
	results := make([]M, 0, len(providers))
	choice := ""
	outcome := "waiting"
	if in.Seed == "" {
		in.Seed = "preview"
	}
	for i, p := range rule.ordered(providers, in.Seed) {
		if in.Scenario != "live" {
			p.Cooldown = nil
			p.Probe = nil
			p.Used = Usage{}
		}
		switch in.Scenario {
		case "capped":
			if i == 0 {
				p.Config.PerMinute = max(1, p.Config.PerMinute)
				p.Used.Minute = p.Config.PerMinute
			}
		case "outage":
			if i == 0 {
				until := time.Now().Add(time.Minute)
				p.Cooldown = &until
			}
		case "busy":
			p.Used.Concurrent = p.Config.Concurrency
		}
		reason := p.reason(time.Now(), in.Domain, in.Domain, in.UTF8)
		if reason == "ready" {
			if choice == "" {
				choice = p.ID
				outcome = "selected"
				reason = "selected"
				if in.Scenario == "timeout" {
					outcome = "unknown"
					reason = "unknown"
				}
			} else {
				reason = "standby"
			}
		}
		results = append(results, M{"id": p.ID, "name": p.Name, "reason": reason, "used": p.Used, "per_minute": p.Config.PerMinute})
	}
	return M{"rule": rule, "version": current.Version, "outcome": outcome, "choice": choice, "providers": results, "draft": in.Rules != nil}, nil
}
