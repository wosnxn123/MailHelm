package core

import (
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// Impact is a read-only snapshot. Actual dispatch reserves against fresh
// provider state. Show unavailable paths first, including unchanged ones.
type affectedPath struct {
	App      string `json:"app"`
	Domain   string `json:"domain"`
	Previous string `json:"previous"`
	Next     string `json:"next"`
	Ready    int    `json:"ready"`
}

func (s *Server) impact(a request) (any, error) {
	var in struct {
		Base  int64  `json:"base"`
		Rules []Rule `json:"rules"`
	}
	if err := a.decode(&in); err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(a.ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(a.ctx)
	current, err := currentRules(a.ctx, tx)
	if err != nil {
		return nil, err
	}
	if in.Base != current.Version {
		return nil, conflict("stale")
	}
	if err := validateRules(a.ctx, tx, in.Rules); err != nil {
		return nil, err
	}
	providers, err := loadProviders(a.ctx, tx, true)
	if err != nil {
		return nil, err
	}
	paths, err := tx.Query(a.ctx, `SELECT a.id,a.name,d.name FROM apps a
 JOIN domains d ON d.name=ANY(a.domains) AND d.enabled WHERE a.enabled ORDER BY a.name,d.name`)
	if err != nil {
		return nil, err
	}
	defer paths.Close()
	proposal := VersionedRules{Rules: in.Rules}
	now := time.Now()
	var total, changed, blocked int
	details := make([]affectedPath, 0, 10)
	warnings := make([]affectedPath, 0, 10)
	for paths.Next() {
		var appID, appName, domain string
		if err := paths.Scan(&appID, &appName, &domain); err != nil {
			return nil, err
		}
		total++
		old, rule := current.match(appID, domain), proposal.match(appID, domain)
		different := old.Name != rule.Name || old.AppID != rule.AppID || old.Domain != rule.Domain || old.Strategy != rule.Strategy || old.TTL != rule.TTL || !slices.Equal(old.Targets, rule.Targets)
		if different {
			changed++
		}
		path := affectedPath{App: appName, Domain: domain, Previous: old.Name, Next: rule.Name}
		for _, p := range rule.ordered(providers, "preview") {
			if p.reason(now, domain, domain, false) == "ready" {
				path.Ready++
			}
		}
		if path.Ready == 0 {
			blocked++
			if len(warnings) < 10 {
				warnings = append(warnings, path)
			}
		} else if different && len(details) < 10 {
			details = append(details, path)
		}
	}
	if err := paths.Err(); err != nil {
		return nil, err
	}
	examples := append(warnings, details...)
	return M{"total": total, "changed": changed, "blocked": blocked, "examples": examples[:min(len(examples), 10)]}, nil
}
