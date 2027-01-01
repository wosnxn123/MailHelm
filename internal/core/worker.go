package core

import (
	"context"
	"errors"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

type job struct {
	ID, MessageID, AppID, Recipient, Sender, HeaderDomain, Lease string
	Status, Reason                                               string
	Attempts                                                     int
	Rule                                                         Rule
	Expires                                                      time.Time
	UTF8                                                         bool
}

var errLease = errors.New("delivery lease lost")

func (s *Server) claim(ctx context.Context, fair bool) (job, error) {
	var j job
	j.Lease = id()
	order := "priority DESC,next_at,id"
	if fair {
		order = "next_at,id"
	}
	err := s.db.QueryRow(ctx, `WITH candidate AS (
   SELECT id,status,reason FROM deliveries
   WHERE status IN ('queued','retry','waiting') AND next_at<=now()
   ORDER BY `+order+` LIMIT 1 FOR UPDATE SKIP LOCKED
  ), taken AS (
   UPDATE deliveries d SET status='sending',lease=$1,lease_until=now()+$2::int*interval '1 second',
   updated_at=now(),provider_id=NULL,uncertain=false
   FROM candidate c WHERE d.id=c.id
   RETURNING d.id,d.message_id,d.recipient,d.attempts,c.status,c.reason
  )
  SELECT d.id,d.message_id,d.recipient,d.attempts,d.status,d.reason,m.app_id,m.sender,m.header_domain,m.utf8,m.rule,m.expires_at
  FROM taken d JOIN messages m ON m.id=d.message_id`, j.Lease, int(leaseLength.Seconds())).Scan(
		&j.ID, &j.MessageID, &j.Recipient, &j.Attempts, &j.Status, &j.Reason, &j.AppID, &j.Sender, &j.HeaderDomain, &j.UTF8, &j.Rule, &j.Expires)
	return j, err
}
func lockJob(ctx context.Context, q dbtx, j job) error {
	var ok bool
	err := q.QueryRow(ctx, `SELECT true FROM deliveries WHERE id=$1 AND lease=$2 AND status='sending' AND lease_until>now() FOR UPDATE`, j.ID, j.Lease).Scan(&ok)
	if errors.Is(err, pgx.ErrNoRows) {
		return errLease
	}
	return err
}
func (s *Server) markUncertain(ctx context.Context, j job) error {
	tag, err := s.db.Exec(ctx, `UPDATE deliveries SET uncertain=true WHERE id=$1 AND lease=$2 AND status='sending' AND lease_until>now()`, j.ID, j.Lease)
	if err == nil && tag.RowsAffected() == 0 {
		return errLease
	}
	return err
}

type reservation struct {
	Provider Provider
	Reason   string
	Secret   []byte
}

// Keep the limits in effect when routing was decided, without storing any
// usernames or server addresses in the event history.
func recordDecision(ctx context.Context, tx pgx.Tx, delivery string, p Provider, kind, reason string) error {
	type window struct {
		Name  string `json:"name"`
		Used  int    `json:"used"`
		Limit int    `json:"limit"`
	}
	cfg, u := p.Config, p.Used
	quota := make([]window, 0, 6)
	for _, w := range []window{
		{"concurrency", u.Concurrent, cfg.Concurrency}, {"per_second", u.Second, cfg.PerSecond},
		{"per_minute", u.Minute, cfg.PerMinute}, {"per_hour", u.Hour, cfg.PerHour},
		{"per_day", u.Day, cfg.PerDay}, {"per_month", u.Month, cfg.PerMonth},
	} {
		if w.Limit > 0 {
			quota = append(quota, w)
		}
	}
	_, err := tx.Exec(ctx, "INSERT INTO events(delivery_id,kind,provider_id,detail,quota) VALUES($1,$2,$3,$4,$5)", delivery, kind, p.ID, reason, quota)
	return err
}

func (s *Server) reserve(ctx context.Context, j job, pid string) (reservation, error) {
	var r reservation
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := lockJob(ctx, tx, j); err != nil {
			return err
		}
		p, err := scanProvider(tx.QueryRow(ctx, providerSelect+" WHERE id=$1 FOR UPDATE", pid))
		if errors.Is(err, pgx.ErrNoRows) {
			// An implicitly selected provider can be removed after the snapshot.
			r.Reason = "no_provider"
			return nil
		}
		if err != nil {
			return err
		}
		now := time.Now()
		if !j.Expires.After(now) {
			r.Reason = "expired"
			return nil
		}
		if _, err := authorizeSender(ctx, tx, j.AppID, emailDomain(j.Sender), j.HeaderDomain); err != nil {
			var e *apiError
			if errors.As(err, &e) && e.Status == 403 {
				r.Reason = "revoked"
				return nil
			}
			return err
		}
		var blocked bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM suppressions WHERE address=lower($1))", j.Recipient).Scan(&blocked); err != nil {
			return err
		}
		if blocked {
			r.Reason = "suppressed"
			return nil
		}
		if err := p.usage(ctx, tx, now, false); err != nil {
			return err
		}
		r.Provider = p
		r.Reason = p.reason(now, emailDomain(j.Sender), j.HeaderDomain, j.UTF8)
		if r.Reason != "ready" {
			if j.Status != "waiting" {
				return recordDecision(ctx, tx, j.ID, p, "skipped", r.Reason)
			}
			return nil
		}
		if err := tx.QueryRow(ctx, "SELECT secret FROM providers WHERE id=$1", pid).Scan(&r.Secret); err != nil {
			return err
		}
		if err := p.take(ctx, tx, j.ID, now); err != nil {
			return err
		}
		if p.Cooldown != nil {
			if _, err := tx.Exec(ctx, "UPDATE providers SET probe_until=now()+interval '120 seconds' WHERE id=$1", pid); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE deliveries SET attempts=attempts+1,provider_id=$2,lease_until=now()+interval '120 seconds' WHERE id=$1`, j.ID, pid); err != nil {
			return err
		}
		return recordDecision(ctx, tx, j.ID, p, "attempt", "")
	})
	return r, err
}

func (s *Server) park(ctx context.Context, j job, status, reason, provider string, delay time.Duration) error {
	if !j.Expires.After(time.Now()) {
		status = "expired"
		reason = "ttl"
	}
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := lockJob(ctx, tx, j); err != nil {
			return err
		}
		next := minTime(time.Now().Add(delay), j.Expires)
		_, err := tx.Exec(ctx, `UPDATE deliveries SET status=$2,reason=$3,provider_id=NULLIF($4,''),next_at=$5,updated_at=now(),
   lease=NULL,lease_until=NULL,uncertain=false WHERE id=$1`, j.ID, status, reason, provider, next)
		if err != nil {
			return err
		}
		if status != j.Status || reason != j.Reason || status == "retry" {
			if err := record(ctx, tx, j.ID, status, provider, reason, 0); err != nil {
				return err
			}
		}
		if status == "dead" || status == "expired" {
			return alert(ctx, tx, status, j.AppID)
		}
		return nil
	})
}
func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func updateHealth(ctx context.Context, tx pgx.Tx, p Provider, r outcome, cfg Settings) error {
	if r.stage == "storage" {
		return nil
	}
	if r.providerFailure {
		var opened bool
		err := tx.QueryRow(ctx, `UPDATE providers SET failures=failures+1,probe_until=NULL,last_error=$2,
   cooldown_until=CASE WHEN failures+1 >= $3 OR cooldown_until IS NOT NULL OR $4::boolean
     THEN now()+$5::int*interval '1 second' ELSE NULL END WHERE id=$1 AND updated_at=$6
   RETURNING cooldown_until IS NOT NULL`, p.ID, r.stage, cfg.FailureThreshold, r.stage == "auth" || r.stage == "tls", cfg.Cooldown, p.Revision).Scan(&opened)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if opened {
			return alert(ctx, tx, "circuit_open", p.ID)
		}
		return nil
	}
	// An older in-flight response must not close a newly opened circuit.
	updated, err := tx.Exec(ctx, `UPDATE providers SET failures=0,last_error='',cooldown_until=NULL,probe_until=NULL,
  latency_ms=CASE WHEN latency_ms=0 THEN $2 ELSE (latency_ms*4+$2)/5 END
  WHERE id=$1 AND updated_at=$3 AND (cooldown_until IS NULL OR cooldown_until<=now())`, p.ID, r.latency, p.Revision)
	if err == nil && updated.RowsAffected() > 0 && p.Cooldown != nil {
		_, err = tx.Exec(ctx, `UPDATE alerts SET acknowledged_at=now() WHERE kind='circuit_open' AND subject=$1 AND acknowledged_at IS NULL`, p.ID)
		if err == nil {
			err = alert(ctx, tx, "recovered", p.ID)
		}
	}
	return err
}
func (s *Server) finishAttempt(ctx context.Context, j job, p Provider, r outcome, cfg Settings) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if err := lockJob(ctx, tx, j); err != nil {
			return err
		}
		if err := updateHealth(ctx, tx, p, r, cfg); err != nil {
			return err
		}
		kind := r.status
		if r.status == "retry" {
			kind = "temporary"
		}
		if err := record(ctx, tx, j.ID, kind, p.ID, r.stage, r.code); err != nil {
			return err
		}
		if r.status == "retry" {
			_, err := tx.Exec(ctx, `UPDATE deliveries SET uncertain=false,provider_id=NULL,latency_ms=$2 WHERE id=$1`, j.ID, r.latency)
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE deliveries SET status=$2,reason=$3,latency_ms=$4,lease=NULL,lease_until=NULL,uncertain=false,
   accepted_at=CASE WHEN $2='accepted' THEN now() ELSE NULL END,
   cost_micros=CASE WHEN $2 IN ('accepted','unknown') THEN $5::bigint ELSE 0 END,updated_at=now() WHERE id=$1`,
			j.ID, r.status, r.stage, r.latency, p.Config.CostMicros)
		if err != nil {
			return err
		}
		if r.status == "unknown" || r.status == "dead" {
			return alert(ctx, tx, r.status, j.AppID)
		}
		return nil
	})
}
func (s *Server) dispatch(ctx context.Context, j job) error {
	defer s.notify()
	if !j.Expires.After(time.Now()) {
		return s.park(ctx, j, "expired", "ttl", "", 0)
	}
	cfg, err := settings(ctx, s.db)
	if err != nil {
		return err
	}
	if j.Attempts >= cfg.MaxAttempts {
		return s.park(ctx, j, "dead", "attempts_exhausted", "", 0)
	}
	providers, err := loadProviders(ctx, s.db, false)
	if err != nil {
		return err
	}
	candidates := j.Rule.ordered(providers, j.MessageID)
	var raw []byte
	var tried int
	var lastProvider, lastStage string
	hold := "no_provider"
	wait := 15 * time.Second
	for _, candidate := range candidates {
		if j.Attempts >= cfg.MaxAttempts || tried >= 3 {
			break
		}
		if !j.Expires.After(time.Now()) {
			break
		}
		reservation, err := s.reserve(ctx, j, candidate.ID)
		if err != nil {
			return err
		}
		switch reservation.Reason {
		case "revoked", "suppressed":
			return s.park(ctx, j, "suppressed", reservation.Reason, "", 0)
		case "expired":
			return s.park(ctx, j, "expired", "ttl", "", 0)
		case "ready":
		default:
			if hold == "no_provider" {
				hold = reservation.Reason
			}
			if reservation.Reason == "per_second" || reservation.Reason == "concurrency" {
				wait = time.Second
			}
			continue
		}
		p := reservation.Provider
		if raw == nil {
			var encrypted []byte
			if err := s.db.QueryRow(ctx, "SELECT mime FROM bodies WHERE message_id=$1", j.MessageID).Scan(&encrypted); err != nil {
				return err
			}
			raw, err = s.open("body:"+j.MessageID, encrypted)
			if err != nil {
				return s.park(ctx, j, "dead", "storage", p.ID, 0)
			}
		}
		j.Attempts++
		tried++
		attempt, cancel := context.WithTimeout(ctx, 50*time.Second)
		result := s.relay(attempt, j, p, reservation.Secret, raw)
		cancel()
		// Give the final acknowledgement its own bounded commit even during shutdown.
		save, done := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		err = s.finishAttempt(save, j, p, result, cfg)
		done()
		if err != nil || result.status != "retry" {
			return err
		}
		lastProvider = p.ID
		lastStage = result.stage
		if !result.providerFailure || result.stage == "storage" {
			break
		}
	}
	if tried == 0 {
		return s.park(ctx, j, "waiting", hold, "", wait+time.Duration(rand.IntN(750))*time.Millisecond)
	}
	if j.Attempts >= cfg.MaxAttempts {
		return s.park(ctx, j, "dead", "attempts_exhausted", lastProvider, 0)
	}
	delay := min(3600, cfg.RetryBase<<min(max(0, j.Attempts-1), 12))
	return s.park(ctx, j, "retry", lastStage, lastProvider, time.Duration(delay)*time.Second+time.Duration(rand.IntN(1000))*time.Millisecond)
}
func (s *Server) worker(ctx context.Context, n int) {
	tick := time.NewTicker(1250 * time.Millisecond)
	defer tick.Stop()
	for ctx.Err() == nil {
		n++
		// Every fourth slot is oldest-first to avoid starving lower priority work.
		j, err := s.claim(ctx, n%4 == 0)
		if err == nil {
			err = s.dispatch(ctx, j)
			if err == nil {
				continue
			}
		}
		if !errors.Is(err, pgx.ErrNoRows) && !errors.Is(err, errLease) {
			safeError("dispatch", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-s.wake:
		}
	}
}
func (s *Server) recoverLeases(ctx context.Context) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `UPDATE deliveries SET status=CASE WHEN uncertain THEN 'unknown' ELSE 'queued' END,
   reason='lease_expired',lease=NULL,lease_until=NULL,uncertain=false,updated_at=now(),next_at=now()
   WHERE status='sending' AND lease_until<now() RETURNING id,status,COALESCE(provider_id,'')`)
		if err != nil {
			return err
		}
		type recovered struct{ ID, Status, Provider string }
		jobs, err := pgx.CollectRows(rows, pgx.RowToStructByPos[recovered])
		if err != nil {
			return err
		}
		for _, j := range jobs {
			if err := record(ctx, tx, j.ID, j.Status, j.Provider, "lease_expired", 0); err != nil {
				return err
			}
			if j.Status == "unknown" {
				if err := alert(ctx, tx, "unknown", j.Provider); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
func (s *Server) maintain(ctx context.Context) error {
	s.transport.prune(false)
	s.limiters.Range(func(k, v any) bool {
		if time.Now().After(v.(*limiterEntry).expiry) {
			s.limiters.Delete(k)
		}
		return true
	})
	cfg, err := settings(ctx, s.db)
	if err != nil {
		return err
	}
	var maxAge, spend int64
	if err := s.db.QueryRow(ctx, `SELECT COALESCE(extract(epoch FROM now()-min(created_at)),0)::bigint FROM deliveries WHERE status IN ('queued','retry','waiting')`).Scan(&maxAge); err != nil {
		return err
	}
	if maxAge > int64(cfg.QueueWarning) {
		if err := alert(ctx, s.db, "queue_delay", "queue"); err != nil {
			return err
		}
	} else {
		if _, err := s.db.Exec(ctx, "UPDATE alerts SET acknowledged_at=now() WHERE kind='queue_delay' AND acknowledged_at IS NULL"); err != nil {
			return err
		}
	}
	if cfg.BudgetUSD > 0 {
		if err := s.db.QueryRow(ctx, `SELECT COALESCE(sum(cost_micros),0) FROM deliveries WHERE accepted_at>=date_trunc('month',now())`).Scan(&spend); err != nil {
			return err
		}
		if spend >= int64(cfg.BudgetUSD)*1_000_000 {
			if err := alert(ctx, s.db, "budget", time.Now().UTC().Format("2006-01")); err != nil {
				return err
			}
		}
	}
	return nil
}
func (s *Server) cleanup(ctx context.Context) error {
	cfg, err := settings(ctx, s.db)
	if err != nil {
		return err
	}
	// Operator retries can make terminal deliveries eligible again. Coordinate
	// retention with manual queue changes, leaving normal dispatch unaffected.
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(90987004)"); err != nil {
			return err
		}
		// Expire bodies only after all recipients are terminal. Retention starts at
		// the last outcome, so waiting messages never lose their body under load.
		_, err := tx.Exec(ctx, `DELETE FROM bodies b USING (
  SELECT message_id FROM deliveries GROUP BY message_id
  HAVING bool_and(status NOT IN ('queued','waiting','retry','sending')) AND
   max(updated_at) < now()-CASE WHEN bool_and(status IN ('accepted','delivered'))
    THEN $1::int*interval '1 hour' ELSE $2::int*interval '1 day' END) m
  WHERE b.message_id=m.message_id`, cfg.BodyHours, cfg.ErrorDays)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM messages m WHERE m.created_at<now()-$1::int*interval '1 day'
  AND NOT EXISTS(SELECT FROM deliveries WHERE message_id=m.id AND (status IN ('queued','waiting','retry','sending') OR updated_at>=now()-$1::int*interval '1 day'))`, cfg.HistoryDays); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx, `DELETE FROM sessions WHERE expires_at<now();
 DELETE FROM reservations WHERE created_at<now()-interval '40 days';
 DELETE FROM quota_totals WHERE starts_at<now()-interval '40 days';
 DELETE FROM audits WHERE created_at<now()-interval '365 days';
 DELETE FROM alerts WHERE acknowledged_at<now()-interval '90 days'`)
	return err
}
func (s *Server) RunWorkers(ctx context.Context) {
	var wg sync.WaitGroup
	for i := range s.cfg.Workers {
		wg.Go(func() { s.worker(ctx, i) })
	}
	for interval, task := range map[time.Duration]func(context.Context) error{
		8 * time.Second: s.recoverLeases, 30 * time.Second: s.maintain, time.Hour: s.cleanup, 5 * time.Second: s.sendAlerts,
	} {
		wg.Go(func() {
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
			for ctx.Err() == nil {
				if err := task(ctx); err != nil {
					safeError("maintenance", err)
				}
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		})
	}
	wg.Wait()
}
