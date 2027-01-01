package core

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func (s *Server) saveSettings(a request) (any, error) {
	var in struct {
		Settings Settings `json:"settings"`
		Webhook  string   `json:"webhook"`
		Remove   bool     `json:"remove"`
	}
	if err := a.decode(&in); err != nil {
		return nil, err
	}
	if !in.Settings.valid() {
		return nil, invalid("invalid_settings")
	}
	var secret []byte
	if in.Webhook != "" {
		u, err := url.Parse(in.Webhook)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" || len(in.Webhook) > 2048 {
			return nil, invalid("invalid_webhook")
		}
		secret = s.seal("webhook", []byte(in.Webhook))
	}
	err := pgx.BeginFunc(a.ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(a.ctx, "UPDATE instance SET settings=$1,webhook=CASE WHEN $2 THEN NULL ELSE COALESCE($3,webhook) END", in.Settings, in.Remove, secret); err != nil {
			return err
		}
		return audit(a.ctx, tx, a.user.Email, "settings.save", "")
	})
	return M{"ok": true}, err
}
func (s *Server) rotateCallback(a request) (any, error) {
	key := randomToken()
	err := pgx.BeginFunc(a.ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(a.ctx, "UPDATE instance SET callback_key=$1", s.seal("callback", []byte(key))); err != nil {
			return err
		}
		return audit(a.ctx, tx, a.user.Email, "receipts.rotate", "")
	})
	return M{"secret": key}, err
}

// A provider adapter signs the raw event with its timestamp. No provider event
// may initiate an outbound send. Negative outcomes take precedence over delivery.
func (s *Server) receipt(a request) (any, error) {
	if !s.allow("receipts:"+clientAddr(a.r.RemoteAddr).String(), 10*time.Millisecond, 250) {
		return nil, fail(429, "rate_limited")
	}
	stamp := a.r.Header.Get("X-MailHelm-Timestamp")
	sec, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil || sec < time.Now().Unix()-300 || sec > time.Now().Unix()+300 {
		return nil, denied()
	}
	var enc []byte
	if err = s.db.QueryRow(a.ctx, "SELECT callback_key FROM instance").Scan(&enc); err != nil {
		return nil, err
	}
	if len(enc) == 0 {
		return nil, denied()
	}
	key, err := s.open("callback", enc)
	if err != nil {
		return nil, err
	}
	body, err := io.ReadAll(io.LimitReader(a.r.Body, 8193))
	if err != nil || len(body) > 8192 {
		return nil, invalid("invalid_json")
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(stamp + "."))
	mac.Write(body)
	sig, err := hex.DecodeString(a.r.Header.Get("X-MailHelm-Signature"))
	if err != nil || !hmac.Equal(mac.Sum(nil), sig) {
		return nil, denied()
	}
	var input struct {
		ID       string `json:"event_id"`
		Delivery string `json:"delivery_id"`
		Outcome  string `json:"outcome"`
	}
	if err := json.Unmarshal(body, &input); err != nil || !validName(input.ID) || !validName(input.Delivery) {
		return nil, invalid("invalid_json")
	}
	rank := map[string]int{"accepted": 0, "unknown": 0, "delivered": 1, "bounced": 2, "complained": 3}
	if rank[input.Outcome] == 0 {
		return nil, invalid("invalid_action")
	}
	err = pgx.BeginFunc(a.ctx, s.db, func(tx pgx.Tx) error {
		var current, provider, to, app string
		if err := tx.QueryRow(a.ctx, `SELECT d.status,COALESCE(d.provider_id,''),d.recipient,m.app_id FROM deliveries d JOIN messages m ON d.message_id=m.id WHERE d.id=$1 FOR UPDATE OF d`, input.Delivery).Scan(&current, &provider, &to, &app); err != nil {
			return err
		}
		if _, ok := rank[current]; !ok {
			return conflict("not_actionable")
		}
		tag, err := tx.Exec(a.ctx, "INSERT INTO receipts(id,delivery_id,outcome) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", input.ID, input.Delivery, input.Outcome)
		if err != nil || tag.RowsAffected() == 0 || rank[current] >= rank[input.Outcome] {
			return err
		}
		if _, err := tx.Exec(a.ctx, "UPDATE deliveries SET status=$2,reason='receipt',updated_at=now(),accepted_at=COALESCE(accepted_at,now()) WHERE id=$1", input.Delivery, input.Outcome); err != nil {
			return err
		}
		if rank[input.Outcome] > 1 {
			if _, err := tx.Exec(a.ctx, "INSERT INTO suppressions (address,reason) VALUES(lower($1),$2) ON CONFLICT DO NOTHING", to, input.Outcome); err != nil {
				return err
			}
			if err := alert(a.ctx, tx, input.Outcome, app); err != nil {
				return err
			}
		}
		return record(a.ctx, tx, input.Delivery, input.Outcome, provider, "receipt", 0)
	})
	if err == nil {
		s.notify()
	}
	return M{"ok": true}, err
}
func (s *Server) postWebhook(ctx context.Context, enc []byte, format, kind, subject string, count int) error {
	if s.cfg.Demo {
		return nil
	}
	if len(enc) == 0 {
		return invalid("invalid_webhook")
	}
	raw, err := s.open("webhook", enc)
	if err != nil {
		return err
	}
	payload := M{"source": "MailHelm", "type": kind, "subject": subject, "count": count, "time": time.Now().UTC()}
	if format == "slack" {
		payload = M{"text": "MailHelm · " + kind + " · " + subject + " × " + strconv.Itoa(count)}
	}
	req, err := http.NewRequestWithContext(ctx, "POST", string(raw), bytes.NewReader(jsonBytes(payload)))
	if err != nil {
		return invalid("invalid_webhook")
	}
	req.Header.Set("Content-Type", "application/json")
	transport := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		return s.dial(ctx, network, address, false, false)
	}}
	client := http.Client{Transport: transport, Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return invalid("webhook_failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return invalid("webhook_failed")
	}
	return nil
}
func (s *Server) testWebhook(a request) (any, error) {
	var hook []byte
	var format string
	if err := s.db.QueryRow(a.ctx, "SELECT webhook,settings->>'webhook_type' FROM instance").Scan(&hook, &format); err != nil {
		return nil, err
	}
	if err := audit(a.ctx, s.db, a.user.Email, "webhook.test", ""); err != nil {
		return nil, err
	}
	return M{"ok": true}, s.postWebhook(a.ctx, hook, format, "test", "MailHelm", 1)
}
func (s *Server) sendAlerts(ctx context.Context) error {
	if s.cfg.Demo {
		return nil
	}
	var hook []byte
	var format string
	if err := s.db.QueryRow(ctx, "SELECT webhook,settings->>'webhook_type' FROM instance").Scan(&hook, &format); err != nil {
		return err
	}
	if len(hook) == 0 {
		return nil
	}
	for range 5 {
		var num int64
		var kind, subject string
		var count, attempt int
		err := s.db.QueryRow(ctx, `UPDATE alerts SET notify_at=now()+interval '2 minutes',notify_attempts=notify_attempts+1
   WHERE id=(SELECT id FROM alerts WHERE notify_at<=now() AND acknowledged_at IS NULL ORDER BY notify_at,id LIMIT 1 FOR UPDATE SKIP LOCKED)
   RETURNING id,kind,subject,count,notify_attempts`).Scan(&num, &kind, &subject, &count, &attempt)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err = s.postWebhook(ctx, hook, format, kind, subject, count); err == nil {
			_, err = s.db.Exec(ctx, "UPDATE alerts SET notified_at=now(),notify_at=NULL WHERE id=$1", num)
		} else {
			_, err = s.db.Exec(ctx, "UPDATE alerts SET notify_at=CASE WHEN $2::int<5 THEN now()+$3::int*interval '1 second' ELSE NULL END WHERE id=$1", num, attempt, 10<<min(attempt, 5))
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Portable, redacted inventory. Full backups use pg_dump and the master key.
func (s *Server) export(a request) (any, error) {
	state, err := s.state(a)
	if err != nil {
		return nil, err
	}
	if err := audit(a.ctx, s.db, a.user.Email, "settings.export", ""); err != nil {
		return nil, err
	}
	name := "mailhelm-" + strings.ReplaceAll(time.Now().UTC().Format(time.DateOnly), "-", "") + ".json"
	a.w.Header().Set("Content-Disposition", "attachment; filename="+name)
	return state, nil
}
