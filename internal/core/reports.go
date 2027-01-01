package core

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const deliveryFields = `SELECT d.id,d.message_id,d.recipient,m.sender,m.source,m.app_id,a.name AS app_name,
 d.status,d.reason,d.attempts,d.created_at,d.updated_at,d.next_at,d.accepted_at,m.expires_at,d.latency_ms,
 d.provider_id,COALESCE(p.name,'') AS provider_name,m.version,m.rule->>'name' AS rule_name,m.size_bytes,d.cost_micros
 FROM deliveries d JOIN messages m ON m.id=d.message_id JOIN apps a ON a.id=m.app_id
 LEFT JOIN providers p ON p.id=d.provider_id `

func masked(s string) string {
	user, dm, ok := strings.Cut(s, "@")
	if !ok || user == "" {
		return "•••"
	}
	return string([]rune(user)[0]) + "•••@" + dm
}
func maskRows(rows []map[string]any) {
	for _, item := range rows {
		item["sender"] = masked(item["sender"].(string))
		item["recipient"] = masked(item["recipient"].(string))
	}
}
func (s *Server) messages(a request) (any, error) {
	page, limit := a.number("page", 1, 100000), a.number("limit", 20, 100)
	filters := a.r.URL.Query()
	where := []string{"true"}
	args := []any{}
	add := func(expr string, arg any) {
		args = append(args, arg)
		where = append(where, strings.ReplaceAll(expr, "?", fmt.Sprintf("$%d", len(args))))
	}
	if f := filters.Get("status"); f != "" {
		switch f {
		case "queue":
			where = append(where, `d.status IN ('waiting','retry','sending','queued')`)
		case "received":
			where = append(where, "d.accepted_at IS NOT NULL")
		case "failed":
			where = append(where, "d.status IN ('dead','expired','bounced','complained')")
		case "issues":
			where = append(where, `d.status IN ('dead','expired','unknown','bounced','complained')`)
		default:
			add("d.status=?", f)
		}
	}
	if f := filters.Get("app"); f != "" {
		add("m.app_id=?", f)
	}
	if f := filters.Get("provider"); f != "" {
		add("d.provider_id=?", f)
	}
	if f := filters.Get("reason"); f != "" {
		add("d.reason=?", f)
	}
	if f := strings.TrimSpace(filters.Get("q")); f != "" {
		if len(f) > 320 {
			return nil, invalid("invalid_name")
		}
		expr := `(strpos(d.id,?)>0 OR strpos(d.message_id,?)>0 OR strpos(lower(a.name),?)>0`
		if a.user.Role != "viewer" {
			expr += ` OR strpos(lower(d.recipient),?)>0 OR strpos(lower(m.sender),?)>0`
		}
		add(expr+")", strings.ToLower(f))
	}
	if since := filters.Get("since"); since != "" {
		value, err := time.Parse(time.RFC3339, since)
		if err != nil {
			return nil, invalid("invalid_date")
		}
		add("d.created_at>=?", value)
	}
	clause := " WHERE " + strings.Join(where, " AND ")
	var count int
	err := s.db.QueryRow(a.ctx, `SELECT count(*) FROM deliveries d JOIN messages m ON m.id=d.message_id JOIN apps a ON a.id=m.app_id`+clause, args...).Scan(&count)
	if err != nil {
		return nil, err
	}
	sql := deliveryFields + clause + fmt.Sprintf(" ORDER BY d.created_at DESC,d.id DESC LIMIT %d OFFSET %d", limit, (page-1)*limit)
	items, err := readRows(a.ctx, s.db, sql, args...)
	if err != nil {
		return nil, err
	}
	maskRows(items)
	return M{"items": items, "count": count, "page": page, "limit": limit}, nil
}
func (s *Server) message(a request) (any, error) {
	rows, err := readRows(a.ctx, s.db, deliveryFields+" WHERE d.id=$1", a.id())
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, notFound()
	}
	maskRows(rows)
	events, err := readRows(a.ctx, s.db, `SELECT e.kind,e.detail,e.smtp_code,e.provider_id,p.name AS provider_name,e.created_at,e.quota
  FROM events e LEFT JOIN providers p ON p.id=e.provider_id WHERE e.delivery_id=$1 ORDER BY e.id`, a.id())
	if err != nil {
		return nil, err
	}
	var exists bool
	if err := s.db.QueryRow(a.ctx, "SELECT EXISTS(SELECT FROM bodies WHERE message_id=$1)", rows[0]["message_id"]).Scan(&exists); err != nil {
		return nil, err
	}
	related, err := readRows(a.ctx, s.db, deliveryFields+" WHERE d.message_id=$1 ORDER BY d.id", rows[0]["message_id"])
	if err != nil {
		return nil, err
	}
	maskRows(related)
	return M{"item": rows[0], "events": events, "has_body": exists, "recipients": related}, nil
}
func (s *Server) download(a request) (any, error) {
	var raw []byte
	var messageID string
	if err := s.db.QueryRow(a.ctx, "SELECT b.message_id,b.mime FROM deliveries d JOIN bodies b ON b.message_id=d.message_id WHERE d.id=$1", a.id()).Scan(&messageID, &raw); err != nil {
		return nil, err
	}
	mime, err := s.open("body:"+messageID, raw)
	if err != nil {
		return nil, err
	}
	if err := audit(a.ctx, s.db, a.user.Email, "message.download", messageID); err != nil {
		return nil, err
	}
	a.w.Header().Set("Content-Disposition", `attachment; filename="mailhelm-`+messageID+`.eml"`)
	a.w.Header().Set("Content-Type", "message/rfc822")
	a.w.WriteHeader(http.StatusOK)
	_, _ = a.w.Write(mime)
	return nil, nil
}

func (s *Server) queueAction(a request) (any, error) {
	var in struct {
		IDs     []string `json:"ids"`
		Action  string   `json:"action"`
		Confirm bool     `json:"confirm"`
	}
	if err := a.decode(&in); err != nil {
		return nil, err
	}
	if !slices.Contains([]string{"cancel", "retry", "confirm", "retry_unknown"}, in.Action) || len(in.IDs) == 0 || len(in.IDs) > 100 {
		return nil, invalid("invalid_action")
	}
	preview := a.r.URL.Path == "/api/messages/preview"
	unknown := in.Action == "retry_unknown" || in.Action == "confirm"
	if unknown && (a.user.Role != "admin" || len(in.IDs) != 1 || !in.Confirm && !preview) {
		return nil, denied()
	}
	slices.Sort(in.IDs)
	ids := slices.Compact(in.IDs)
	affected := 0
	excluded := map[string]int{}
	eligible := make([]string, 0, len(ids))
	err := pgx.BeginFunc(a.ctx, s.db, func(tx pgx.Tx) error {
		lock := ""
		if !preview {
			lock = " FOR UPDATE OF d"
			if _, err := tx.Exec(a.ctx, "SELECT pg_advisory_xact_lock_shared(90987004)"); err != nil {
				return err
			}
		}
		for _, key := range ids {
			var status, reason, provider string
			var valid, body bool
			err := tx.QueryRow(a.ctx, `SELECT d.status,d.reason,COALESCE(d.provider_id,''),m.expires_at>now(),EXISTS(SELECT FROM bodies b WHERE b.message_id=m.id)
    FROM deliveries d JOIN messages m ON m.id=d.message_id WHERE d.id=$1`+lock, key).Scan(&status, &reason, &provider, &valid, &body)
			if err == pgx.ErrNoRows {
				excluded["removed"]++
				continue
			}
			if err != nil {
				return err
			}
			dest := ""
			switch in.Action {
			case "cancel":
				if slices.Contains([]string{"retry", "queued", "waiting"}, status) {
					dest = "cancelled"
				}
			case "retry":
				if status == "retry" || status == "waiting" || status == "dead" && reason == "attempts_exhausted" {
					dest = "queued"
				}
			case "retry_unknown":
				if status == "unknown" {
					dest = "queued"
				}
			case "confirm":
				if status == "unknown" {
					dest = "accepted"
				}
			}
			if dest == "" {
				excluded["unavailableState"]++
				continue
			}
			if dest == "queued" && (!valid || !body) {
				if !valid {
					excluded["expired"]++
				} else {
					excluded["bodyRemoved"]++
				}
				continue
			}
			if preview {
				affected++
				eligible = append(eligible, key)
				continue
			}
			_, err = tx.Exec(a.ctx, `UPDATE deliveries SET status=$2,reason='manual',next_at=now(),updated_at=now(),
    attempts=CASE WHEN $2='queued' AND status='dead' THEN 0 WHEN $2='queued' AND status='unknown' THEN 0 ELSE attempts END,
    accepted_at=CASE WHEN $2='accepted' THEN now() ELSE accepted_at END WHERE id=$1`, key, dest)
			if err != nil {
				return err
			}
			if err := record(a.ctx, tx, key, dest, provider, "manual", 0); err != nil {
				return err
			}
			if err := audit(a.ctx, tx, a.user.Email, "message."+in.Action, key); err != nil {
				return err
			}
			affected++
		}
		if affected == 0 && !preview {
			return conflict("not_actionable")
		}
		return nil
	})
	if err == nil && !preview {
		s.kick()
	}
	return M{"affected": affected, "skipped": len(ids) - affected, "excluded": excluded, "eligible": eligible}, err
}

const totalsSQL = `SELECT count(*) AS total,
 count(*) FILTER(WHERE accepted_at IS NOT NULL) AS accepted,
 count(*) FILTER(WHERE status='delivered') AS delivered,
 count(*) FILTER(WHERE status='dead' AND reason IN ('sender','recipient','data','reply')) AS rejected,
 count(*) FILTER(WHERE status IN ('dead','expired','bounced','complained')) AS failed,
 count(*) FILTER(WHERE status='unknown') AS unknown,
 count(*) FILTER(WHERE status IN ('queued','sending','waiting','retry')) AS pending,
 COALESCE(sum(cost_micros) FILTER(WHERE accepted_at IS NOT NULL),0)::bigint AS cost_micros,
 COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY latency_ms) FILTER(WHERE accepted_at IS NOT NULL),0)::int AS p95
 FROM deliveries WHERE created_at >= $1 AND created_at < $2`

func (s *Server) overview(a request) (any, error) {
	length, points := 24*time.Hour, 24
	switch a.r.URL.Query().Get("range") {
	case "7d":
		length = 7 * 24 * time.Hour
		points = 7
	case "30d":
		length = 30 * 24 * time.Hour
		points = 30
	case "1h":
		length = time.Hour
		points = 12
	}
	now := time.Now().UTC()
	start := now.Add(-length)
	totals, err := readRows(a.ctx, s.db, totalsSQL, start, now)
	if err != nil {
		return nil, err
	}
	previous, err := readRows(a.ctx, s.db, totalsSQL, start.Add(-length), start)
	if err != nil {
		return nil, err
	}
	series, err := readRows(a.ctx, s.db, `WITH bins AS (
    SELECT generate_series(0,$3::int-1) AS slot
  ), buckets AS (
    SELECT floor(extract(epoch FROM created_at-$1::timestamptz)/$4::numeric)::int AS slot,count(*) AS total,
    count(*) FILTER(WHERE accepted_at IS NOT NULL) AS accepted,
    count(*) FILTER(WHERE status IN ('dead','expired','bounced','complained')) AS failed,
    count(*) FILTER(WHERE status IN ('queued','waiting','retry','sending')) AS pending,
    COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY latency_ms) FILTER(WHERE accepted_at IS NOT NULL),0)::int AS latency,
    count(*) FILTER(WHERE status='dead' AND reason IN ('sender','recipient','data','reply')) AS rejected
    FROM deliveries WHERE created_at >=$5 AND created_at<$2 GROUP BY 1
  ) SELECT $1::timestamptz+(b.slot*$4::double precision)*interval '1 second' AS at,
    COALESCE(s.total,0) AS total,COALESCE(s.accepted,0) AS accepted,COALESCE(s.failed,0) AS failed,
    COALESCE(s.pending,0) AS pending,COALESCE(s.latency,0) AS latency,COALESCE(s.rejected,0) AS rejected,
    COALESCE(prior.total,0) AS previous_total, COALESCE(prior.accepted,0) AS previous_accepted,
    COALESCE(prior.failed,0) AS previous_failed
    FROM bins b LEFT JOIN buckets s USING(slot) LEFT JOIN buckets prior ON prior.slot=b.slot-$3::int
    ORDER BY b.slot`, start, now, points, int(length.Seconds())/points, start.Add(-length))
	if err != nil {
		return nil, err
	}
	byProvider, err := readRows(a.ctx, s.db, `SELECT provider_id,count(*) AS total,count(*) FILTER(WHERE accepted_at IS NOT NULL) AS accepted,
   count(*) FILTER(WHERE status IN ('dead','expired','bounced','complained')) AS failed,
   COALESCE(sum(cost_micros) FILTER(WHERE accepted_at IS NOT NULL),0)::bigint AS cost_micros
   FROM deliveries WHERE created_at >=$1 AND created_at<$2 AND provider_id IS NOT NULL GROUP BY provider_id ORDER BY accepted DESC`, start, now)
	if err != nil {
		return nil, err
	}
	latest, err := readRows(a.ctx, s.db, deliveryFields+" ORDER BY d.created_at DESC,d.id DESC LIMIT 6")
	if err != nil {
		return nil, err
	}
	maskRows(latest)
	backlog, err := readRows(a.ctx, s.db, `SELECT status,count(*) AS total,COALESCE(extract(epoch FROM now()-min(created_at)),0)::int AS age
   FROM deliveries WHERE status IN ('queued','retry','waiting','sending','unknown','dead','expired','bounced','complained') GROUP BY status`)
	if err != nil {
		return nil, err
	}
	var monthCost int64
	if err := s.db.QueryRow(a.ctx, `SELECT COALESCE(sum(cost_micros),0) FROM deliveries WHERE accepted_at>=date_trunc('month',now())`).Scan(&monthCost); err != nil {
		return nil, err
	}
	return M{"from": start, "to": now, "current": totals[0], "previous": previous[0], "series": series, "by_provider": byProvider, "recent": latest, "backlog": backlog, "month_cost": monthCost}, nil
}
func (s *Server) alerts(a request) (any, error) {
	return readRows(a.ctx, s.db, `SELECT id,kind,subject,count,acknowledged_at,created_at,updated_at,notify_attempts,notified_at
  FROM alerts ORDER BY (acknowledged_at IS NULL) DESC,updated_at DESC LIMIT 100`)
}
func (s *Server) acknowledge(a request) (any, error) {
	err := pgx.BeginFunc(a.ctx, s.db, func(tx pgx.Tx) error {
		var err error
		if a.id() == "all" {
			_, err = tx.Exec(a.ctx, "UPDATE alerts SET acknowledged_at=now(),notify_at=NULL WHERE acknowledged_at IS NULL")
		} else {
			_, err = tx.Exec(a.ctx, "UPDATE alerts SET acknowledged_at=now(),notify_at=NULL WHERE id::text=$1 AND acknowledged_at IS NULL", a.id())
		}
		if err != nil {
			return err
		}
		return audit(a.ctx, tx, a.user.Email, "alert.ack", a.id())
	})
	return M{"ok": true}, err
}
func (s *Server) suppressions(a request) (any, error) {
	query := a.r.URL.Query().Get("q")
	rows, err := readRows(a.ctx, s.db, "SELECT address,reason,created_at FROM suppressions WHERE strpos(address,lower($1))>0 ORDER BY created_at DESC LIMIT 200", query)
	if err != nil {
		return nil, err
	}
	return rows, nil
}
func (s *Server) suppress(a request) (any, error) {
	var in struct {
		Address string `json:"address"`
		Remove  bool   `json:"remove"`
	}
	if err := a.decode(&in); err != nil {
		return nil, err
	}
	addr, err := mailbox(strings.ToLower(in.Address))
	if err != nil {
		return nil, err
	}
	err = pgx.BeginFunc(a.ctx, s.db, func(tx pgx.Tx) error {
		action := "suppression.add"
		if in.Remove {
			action = "suppression.remove"
			_, err = tx.Exec(a.ctx, "DELETE FROM suppressions WHERE address=$1", addr)
		} else {
			_, err = tx.Exec(a.ctx, "INSERT INTO suppressions(address,reason) VALUES($1,'manual') ON CONFLICT DO NOTHING", addr)
		}
		if err != nil {
			return err
		}
		return audit(a.ctx, tx, a.user.Email, action, masked(addr))
	})
	return M{"ok": true}, err
}
