package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/http"
	"net/mail"
	"net/netip"
	"net/textproto"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

type apiError struct {
	Status int
	Code   string
}

func (e *apiError) Error() string        { return e.Code }
func fail(status int, code string) error { return &apiError{status, code} }
func invalid(code string) error          { return fail(http.StatusBadRequest, code) }
func denied() error                      { return fail(http.StatusForbidden, "forbidden") }
func conflict(code string) error         { return fail(http.StatusConflict, code) }
func notFound() error                    { return fail(http.StatusNotFound, "not_found") }

type submitInput struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Text    string   `json:"text"`
	HTML    string   `json:"html"`
}
type submission struct {
	AppID       string
	Source      string
	IP          netip.Addr
	KeyHash     []byte
	From        string
	To          []string
	MIME        []byte
	UTF8        bool
	Idempotency string
	RequestHash []byte
}
type queued struct {
	ID     string `json:"id"`
	Replay bool   `json:"replay"`
}

func emailDomain(addr string) string {
	_, dm, _ := strings.Cut(addr, "@")
	return domain(dm)
}
func mailbox(v string) (string, error) {
	if v == "" || len(v) > 320 || strings.ContainsAny(v, "\x00\r\n<> \t") || !utf8.ValidString(v) {
		return "", invalid("invalid_email")
	}
	a, err := mail.ParseAddress(v)
	if err != nil || a.Address != v || a.Name != "" {
		return "", invalid("invalid_email")
	}
	local, dm, ok := strings.Cut(v, "@")
	if !ok || len(local) > 64 || domain(dm) == "" {
		return "", invalid("invalid_email")
	}
	return local + "@" + domain(dm), nil
}
func hasUTF8(s string) bool {
	for _, r := range s {
		if r > 127 {
			return true
		}
	}
	return false
}

func (m submitInput) compose(host string) ([]byte, error) {
	if len(m.Subject) > 800 || strings.ContainsAny(m.Subject, "\r\n\x00") || (!utf8.ValidString(m.Subject)) ||
		(m.Text == "" && m.HTML == "") || len(m.To) < 1 || len(m.To) > maxRecipients {
		return nil, invalid("invalid_message")
	}
	sender, err := mailbox(m.From)
	if err != nil {
		return nil, err
	}
	recipients := make([]string, 0, len(m.To))
	for _, to := range m.To {
		address, err := mailbox(to)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(recipients, address) {
			recipients = append(recipients, address)
		}
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: <%s>\r\nTo: <%s>\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%s@%s>\r\nMIME-Version: 1.0\r\n",
		sender, strings.Join(recipients, ">,\r\n <"), mime.QEncoding.Encode("UTF-8", m.Subject), time.Now().UTC().Format(time.RFC1123Z), id(), host)
	write := func(w io.Writer, body string) error {
		qp := quotedprintable.NewWriter(w)
		if _, err := io.WriteString(qp, body); err != nil {
			return err
		}
		return qp.Close()
	}
	if m.Text != "" && m.HTML != "" {
		mw := multipart.NewWriter(&b)
		fmt.Fprintf(&b, "Content-Type: multipart/alternative; boundary=%q\r\n\r\n", mw.Boundary())
		for _, part := range []struct{ kind, body string }{{"plain", m.Text}, {"html", m.HTML}} {
			w, err := mw.CreatePart(textproto.MIMEHeader{"Content-Type": {"text/" + part.kind + "; charset=UTF-8"}, "Content-Transfer-Encoding": {"quoted-printable"}})
			if err != nil {
				return nil, err
			}
			if err := write(w, part.body); err != nil {
				return nil, err
			}
		}
		if err := mw.Close(); err != nil {
			return nil, err
		}
	} else {
		kind, body := "plain", m.Text
		if m.HTML != "" {
			kind, body = "html", m.HTML
		}
		fmt.Fprintf(&b, "Content-Type: text/%s; charset=UTF-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n", kind)
		if err := write(&b, body); err != nil {
			return nil, err
		}
	}
	b.WriteString("\r\n")
	return b.Bytes(), nil
}

// Preserve encoded MIME and original header folding while removing blind-recipient
// fields and any sender-supplied internal tracking identifiers.
func cleanMIME(data []byte) ([]byte, string, bool, error) {
	if len(data) > maxBytes {
		return nil, "", false, fail(413, "message_too_large")
	}
	head, body, ok := bytes.Cut(data, []byte("\r\n\r\n"))
	if !ok || len(head) > 128<<10 || !utf8.Valid(head) || bytes.IndexByte(head, 0) >= 0 {
		return nil, "", false, invalid("invalid_message")
	}
	msg, err := mail.ReadMessage(bytes.NewReader(data))
	if err != nil {
		return nil, "", false, invalid("invalid_message")
	}
	if len(msg.Header["From"]) != 1 {
		return nil, "", false, invalid("invalid_email")
	}
	from, err := msg.Header.AddressList("From")
	if err != nil || len(from) != 1 {
		return nil, "", false, invalid("invalid_email")
	}
	addr, err := mailbox(from[0].Address)
	if err != nil {
		return nil, "", false, err
	}
	var b bytes.Buffer
	var skip bool
	for line := range bytes.SplitSeq(head, []byte("\r\n")) {
		if len(line) == 0 || bytes.ContainsAny(line, "\r\n") {
			return nil, "", false, invalid("invalid_message")
		}
		if line[0] != ' ' && line[0] != '\t' {
			key, _, ok := strings.Cut(string(line), ":")
			if !ok || strings.TrimSpace(key) != key {
				return nil, "", false, invalid("invalid_message")
			}
			key = strings.ToLower(key)
			skip = key == "bcc" || key == "resent-bcc" || strings.HasPrefix(key, "x-mailhelm-")
		}
		if !skip {
			b.Write(line)
			b.WriteString("\r\n")
		}
	}
	b.WriteString("\r\n")
	b.Write(body)
	return b.Bytes(), emailDomain(addr), hasUTF8(string(head)), nil
}

const appSelect = `SELECT id,name,domains,cidrs,enabled,per_day,priority FROM apps`

func loadApp(ctx context.Context, q dbtx, key string) (App, error) {
	var app App
	err := q.QueryRow(ctx, appSelect+" WHERE id=$1", key).Scan(&app.ID, &app.Name, &app.Domains, &app.CIDRs, &app.Enabled, &app.PerDay, &app.Priority)
	return app, err
}
func authorizeSender(ctx context.Context, q dbtx, appID, sender, header string) (App, error) {
	a, err := loadApp(ctx, q, appID)
	if err != nil {
		return a, err
	}
	if !a.Enabled || !slices.Contains(a.Domains, sender) || !slices.Contains(a.Domains, header) {
		return a, fail(403, "domain_denied")
	}
	var allowed bool
	err = q.QueryRow(ctx, `SELECT EXISTS(SELECT FROM domains WHERE name=$1 AND enabled) AND EXISTS(SELECT FROM domains WHERE name=$2 AND enabled)`, sender, header).Scan(&allowed)
	if err != nil {
		return a, err
	}
	if !allowed {
		return a, fail(403, "domain_denied")
	}
	return a, nil
}

func (s *Server) enqueue(ctx context.Context, in submission) (queued, error) {
	var result queued
	if len(in.To) < 1 || len(in.To) > maxRecipients || len(in.Idempotency) > 160 || strings.ContainsAny(in.Idempotency, "\r\n\x00") {
		return result, invalid("invalid_message")
	}
	sender, err := mailbox(in.From)
	if err != nil {
		return result, err
	}
	data, header, needsUTF8, err := cleanMIME(in.MIME)
	if err != nil {
		return result, err
	}
	needsUTF8 = needsUTF8 || in.UTF8 || hasUTF8(sender)
	recipients := make([]string, 0, len(in.To))
	for _, to := range in.To {
		addr, err := mailbox(to)
		if err != nil {
			return result, err
		}
		needsUTF8 = needsUTF8 || hasUTF8(addr)
		if !slices.Contains(recipients, addr) {
			recipients = append(recipients, addr)
		}
	}
	messageID := id()
	encrypted := s.seal("body:"+messageID, data)
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		// Serialize submissions for each app across API and SMTP, including credential rotation.
		var smtpHash, apiHash []byte
		err := tx.QueryRow(ctx, "SELECT smtp_hash,api_hash FROM apps WHERE id=$1 FOR UPDATE", in.AppID).Scan(&smtpHash, &apiHash)
		if err != nil {
			return err
		}
		if in.Source == "smtp" && !matches(smtpHash, in.KeyHash) || in.Source == "api" && !matches(apiHash, in.KeyHash) {
			return denied()
		}
		app, err := authorizeSender(ctx, tx, in.AppID, emailDomain(sender), header)
		if err != nil {
			return err
		}
		if in.Source != "console" && !clientAllowed(in.IP, app.CIDRs) {
			return denied()
		}
		if in.Idempotency != "" {
			var hash []byte
			err := tx.QueryRow(ctx, "SELECT id,request_hash FROM messages WHERE app_id=$1 AND idem_key=$2", in.AppID, in.Idempotency).Scan(&result.ID, &hash)
			if err == nil {
				if !matches(hash, in.RequestHash) {
					return conflict("idempotency_conflict")
				}
				result.Replay = true
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		if app.PerDay > 0 {
			var used int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM messages m JOIN deliveries d ON d.message_id=m.id WHERE app_id=$1 AND m.created_at>=date_trunc('day',now())`, app.ID).Scan(&used); err != nil {
				return err
			}
			if used+len(recipients) > app.PerDay {
				return fail(429, "app_limit")
			}
		}
		var full bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM deliveries WHERE status IN ('queued','waiting','retry') OFFSET $1)`, maxQueue-len(recipients)).Scan(&full); err != nil {
			return err
		}
		if full {
			return fail(503, "queue_full")
		}
		rules, err := currentRules(ctx, tx)
		if err != nil {
			return err
		}
		rule := rules.match(app.ID, emailDomain(sender))
		if rule.TTL < 60 {
			return invalid("invalid_rules")
		}
		_, err = tx.Exec(ctx, `INSERT INTO messages(id,app_id,source,sender,header_domain,size_bytes,utf8,version,rule,idem_key,request_hash,expires_at)
   VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,NULLIF($10,''),$11,now()+$12::int*interval '1 second')`,
			messageID, app.ID, in.Source, sender, header, len(data), needsUTF8, rules.Version, rule, in.Idempotency, in.RequestHash, rule.TTL)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO bodies(message_id,mime) VALUES($1,$2)", messageID, encrypted); err != nil {
			return err
		}
		for _, addr := range recipients {
			delivery := id()
			var status string
			err := tx.QueryRow(ctx, `INSERT INTO deliveries(id,message_id,recipient,status,priority)
    VALUES ($1,$2,$3,CASE WHEN EXISTS(SELECT FROM suppressions WHERE address=lower($3)) THEN 'suppressed' ELSE 'queued' END,$4) RETURNING status`, delivery, messageID, addr, app.Priority).Scan(&status)
			if err != nil {
				return err
			}
			if err := record(ctx, tx, delivery, status, "", in.Source, 0); err != nil {
				return err
			}
		}
		result.ID = messageID
		return nil
	})
	if err == nil && !result.Replay {
		for range min(s.cfg.Workers, len(recipients)) {
			s.kick()
		}
		s.notify()
	}
	return result, err
}
