package core

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"
)

func TestLocalTransportBoundary(t *testing.T) {
	s := &Server{cfg: Config{AllowedNetworks: []netip.Prefix{netip.MustParsePrefix("10.4.0.0/16"), netip.MustParsePrefix("2001:db8::/32")}}}
	for host, want := range map[string]bool{"::1": true, "127.0.0.1": true, "::ffff:127.0.0.1": true, "10.4.3.2": true, "10.7.3.2": false, "2001:db8::1": false, "169.254.1.1": false} {
		if got := s.networkAllowed(netip.MustParseAddr(host)); got != want {
			t.Errorf("%s allowed=%v", host, got)
		}
	}
}

func TestAuthenticatedSTARTTLS(t *testing.T) {
	h := fixture(t)
	// The standard library test certificate is valid for the loopback IP only.
	cert := httptest.NewTLSServer(nil)
	defer cert.Close()
	roots := x509.NewCertPool()
	roots.AddCert(cert.Certificate())
	h.s.cfg.AllowLocalSMTP = false
	h.s.cfg.TLS = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: cert.TLS.Certificates}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := h.s.SMTPServer()
	go srv.Serve(l)
	defer srv.Close()
	address := l.Addr().String()
	plain, err := smtp.Dial(address)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := plain.Extension("AUTH"); ok {
		t.Fatal("AUTH before TLS")
	}
	if err := plain.Close(); err != nil {
		t.Fatal(err)
	}
	host, port, _ := net.SplitHostPort(address)
	number, _ := strconv.Atoi(port)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	provider := Provider{ID: id(), Config: ProviderConfig{Host: host, Port: number, TLS: "starttls"}}
	if conn, failure := h.s.connect(ctx, provider, nil); conn != nil || failure.stage != "tls" {
		t.Fatal("untrusted no-auth certificate did not fail at TLS")
	}
	h.s.cfg.SMTPRoots = roots
	provider.Config.Username = h.app
	conn, failure := h.s.connect(ctx, provider, h.s.seal("provider:"+provider.ID, []byte(h.password)))
	if conn == nil {
		t.Fatalf("authenticated TLS connection failed at %s", failure.stage)
	}
	if state, ok := conn.c.TLSConnectionState(); !ok || !state.HandshakeComplete || len(state.VerifiedChains) == 0 {
		t.Fatal("missing verified connection")
	}
	conn.raw.Close()
	client, err := smtp.DialStartTLS(address, &tls.Config{RootCAs: roots, ServerName: host, MinVersion: tls.VersionTLS12})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if err := client.Auth(sasl.NewLoginClient(h.app, h.password)); err != nil {
		t.Fatal(err)
	}
	if err := client.Mail("notify@team.example", nil); err != nil {
		t.Fatal(err)
	}
	if err := client.Rcpt("local@sink.example", nil); err != nil {
		t.Fatal(err)
	}
	writer, err := client.Data()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write([]byte("From: notify@team.example\r\nSubject: secure\r\n\r\nok\r\n")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := h.s.claim(ctx, false); err != nil {
		t.Fatal(err)
	}
}

func TestQueueSurvivesRestart(t *testing.T) {
	h := fixture(t)
	ctx := t.Context()
	dst := startSink(t, "normal")
	h.addProvider(dst, 1, 0)
	message := h.send("local@sink.example")
	var raw []byte
	if err := h.s.db.QueryRow(ctx, "SELECT mime FROM bodies WHERE message_id=$1", message).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte("sensitive example")) {
		t.Fatal("unencrypted raw body")
	}
	if _, err := h.s.open("body:other-message", raw); err == nil {
		t.Fatal("body attached to wrong message")
	}
	cfg := h.s.cfg
	h.http.Close()
	h.s.Close()
	wrong := cfg
	wrong.Key = digest(randomToken())
	if srv, err := Open(ctx, wrong); err == nil {
		srv.Close()
		t.Fatal("old queue accepted a different master key")
	}
	wrong = cfg
	wrong.Demo = true
	if srv, err := Open(ctx, wrong); err == nil {
		srv.Close()
		t.Fatal("live workspace opened in demo mode")
	}
	restarted, err := Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.Close()
	h.s = restarted
	j := h.runOne()
	h.status(j, "accepted")
	if j.MessageID != message || dst.count.Load() != 1 || !strings.Contains(dst.last.Load().(string), "sensitive example") {
		t.Fatal("recovered body differs")
	}
}

func TestRetentionRevocationAndTTL(t *testing.T) {
	h := fixture(t)
	dst := startSink(t, "normal")
	h.addProvider(dst, 1, 0)
	ctx := t.Context()
	prefs := defaults()
	prefs.BodyHours = 0
	prefs.ErrorDays = 0
	h.call("POST", "settings", M{"settings": prefs}, 200)
	active := h.send("one@sink.example")
	if err := h.s.cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	accepted := h.runOne()
	h.status(accepted, "accepted")
	if accepted.MessageID != active {
		t.Fatal("unexpected task")
	}
	if err := h.s.cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	h.call("GET", "messages/"+accepted.ID+"/eml", nil, 404)
	h.call("GET", "messages/"+accepted.ID, nil, 200)
	expired := h.send("two@sink.example")
	if _, err := h.s.db.Exec(ctx, "UPDATE messages SET expires_at=now()-interval '1 second' WHERE id=$1", expired); err != nil {
		t.Fatal(err)
	}
	j := h.runOne()
	h.status(j, "expired")
	h.call("POST", "messages/action", M{"ids": []string{j.ID}, "action": "retry"}, 409)
	h.send("three@sink.example")
	h.call("POST", "domains", M{"name": "team.example", "enabled": false, "selector": "default"}, 200)
	h.status(h.runOne(), "suppressed")
	h.call("POST", "v1/send", submitInput{From: "orders@team.example", To: []string{"last@sink.example"}, Text: "Hello"}, 403, "Authorization", "Bearer "+h.key)
	if dst.count.Load() != 1 {
		t.Fatal("expired or revoked mail sent")
	}
}

func TestIdempotentConcurrencyAndLimits(t *testing.T) {
	h := fixture(t)
	ctx := t.Context()
	h.call("POST", "apps", M{"id": h.app, "name": "Shop", "enabled": true, "domains": []string{"team.example"}, "per_day": 1}, 200)
	input := submitInput{From: "notify@team.example", To: []string{"x@to.example", "x@to.example"}, Subject: "Hello", Text: "Test"}
	raw, err := input.compose("relay.example")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(raw, []byte("x@to.example")) != 1 {
		t.Fatal("duplicate To header")
	}
	data := submission{AppID: h.app, Source: "api", From: input.From, To: input.To, KeyHash: digest(h.key), MIME: raw, Idempotency: "unique-event", RequestHash: digest(string(jsonBytes(input)))}
	type result struct {
		entry queued
		err   error
	}
	const requests = 20
	results := make(chan result, requests)
	for range requests {
		go func() { v, err := h.s.enqueue(ctx, data); results <- result{v, err} }()
	}
	initial, replays := 0, 0
	var key string
	for range requests {
		r := <-results
		if r.err != nil {
			t.Fatal(r.err)
		}
		if key == "" {
			key = r.entry.ID
		}
		if r.entry.ID != key {
			t.Fatal("idempotency race")
		}
		if r.entry.Replay {
			replays++
		} else {
			initial++
		}
	}
	if initial != 1 || replays != requests-1 {
		t.Fatalf("%d original, %d replays", initial, replays)
	}
	h.call("POST", "v1/send", input, 429, "Authorization", "Bearer "+h.key)
}

func TestManualRetryAndCircuitRecovery(t *testing.T) {
	h := fixture(t)
	ctx := t.Context()
	busy := startSink(t, "busy")
	provider := h.addProvider(busy, 1, 0)
	prefs := defaults()
	prefs.MaxAttempts = 1
	prefs.FailureThreshold = 1
	h.call("POST", "settings", M{"settings": prefs}, 200)
	h.send("user@to.example")
	first := h.runOne()
	h.status(first, "dead")
	sim := h.call("POST", "simulate", M{"app_id": h.app, "domain": "team.example", "scenario": "live"}, 200)
	if sim["outcome"] != "waiting" {
		t.Fatal("provider not isolated")
	}
	h.call("POST", "messages/action", M{"ids": []string{first.ID}, "action": "retry"}, 200)
	waiting := h.runOne()
	h.status(waiting, "waiting")
	if waiting.Attempts != 0 {
		t.Fatal("wait consumed attempts")
	}
	target := startSink(t, "normal")
	_, port, _ := net.SplitHostPort(target.addr)
	n, _ := strconv.Atoi(port)
	if _, err := h.s.db.Exec(ctx, "UPDATE providers SET config=jsonb_set(config,'{port}',to_jsonb($2::int)),cooldown_until=now()-interval '1 second' WHERE id=$1", provider, n); err != nil {
		t.Fatal(err)
	}
	h.call("POST", "messages/action", M{"ids": []string{waiting.ID}, "action": "retry"}, 200)
	h.status(h.runOne(), "accepted")
	var recovered bool
	if err := h.s.db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM alerts WHERE kind='recovered' AND subject=$1)", provider).Scan(&recovered); err != nil || !recovered {
		t.Fatal("missing recovery alert", err)
	}
}

func TestMetricsAndPrivacy(t *testing.T) {
	h := fixture(t)
	h.send("hidden@to.example")
	t.Setenv("MAILHELM_METRICS_TOKEN", randomToken())
	req, err := http.NewRequest("GET", h.http.URL+"/metrics", nil)
	if err != nil {
		t.Fatal(err)
	}
	check := func(status int) {
		t.Helper()
		res, err := h.browser.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		buf := new(bytes.Buffer)
		if _, err := buf.ReadFrom(res.Body); err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != status || strings.Contains(buf.String(), "hidden@to.example") || status == 200 && !strings.Contains(buf.String(), "mailhelm_deliveries") {
			t.Fatal("unexpected metrics response", res.StatusCode)
		}
	}
	check(401)
	req.Header.Set("Authorization", "Bearer "+os.Getenv("MAILHELM_METRICS_TOKEN"))
	check(200)
	if data := jsonBytes(h.call("GET", "messages", nil, 200)); bytes.Contains(data, []byte("hidden@to.example")) {
		t.Fatal("unmasked address")
	}
}

func TestRuleImpactIsReadOnly(t *testing.T) {
	h := fixture(t)
	provider := h.addProvider(startSink(t, "normal"), 1, 0)
	draft := []Rule{{Name: "Priority", AppID: h.app, TTL: 300, Strategy: "priority", Targets: []Target{{ID: provider, Weight: 1}}}, {Name: "Default", TTL: 86400, Strategy: "priority"}}
	review := func() M { return h.call("POST", "rules/impact", M{"base": 1, "rules": draft}, 200) }
	first := review()
	if first["changed"] != float64(1) || first["total"] != float64(1) || first["blocked"] != float64(0) {
		t.Fatal(first)
	}
	h.call("POST", "providers/"+provider+"/disable", M{}, 200)
	blocked := review()
	if blocked["blocked"] != float64(1) {
		t.Fatal(blocked)
	}
	h.call("POST", "rules/impact", M{"base": 2, "rules": draft}, 409)
	var untouched bool
	if err := h.s.db.QueryRow(t.Context(), "SELECT (SELECT max(version) FROM versions)=1 AND NOT EXISTS(SELECT FROM reservations) AND NOT EXISTS(SELECT FROM messages)").Scan(&untouched); err != nil || !untouched {
		t.Fatal(err, "review created side effects")
	}
}

func TestActionReviewAndQuotaTrace(t *testing.T) {
	h := fixture(t)
	dst := startSink(t, "normal")
	h.addProvider(dst, 1, 1)
	h.send("first@sink.example")
	first := h.runOne()
	h.status(first, "accepted")
	h.send("next@sink.example")
	next := h.runOne()
	h.status(next, "waiting")
	for _, check := range []struct {
		task job
		kind string
		used float64
	}{{first, "attempt", 0}, {next, "skipped", 1}} {
		detail := h.call("GET", "messages/"+check.task.ID, nil, 200)
		found := false
		for _, item := range detail["events"].([]any) {
			event := item.(map[string]any)
			if event["kind"] != check.kind {
				continue
			}
			for _, q := range event["quota"].([]any) {
				window := q.(map[string]any)
				if window["name"] == "per_minute" && window["limit"] == float64(1) && window["used"] == check.used {
					found = true
				}
			}
		}
		if !found {
			t.Fatalf("missing quota snapshot for %s", check.kind)
		}
	}
	filtered := h.call("GET", "messages?reason=per_minute&status=waiting", nil, 200)
	if filtered["count"] != float64(1) {
		t.Fatal(filtered)
	}
	body := M{"ids": []string{first.ID, next.ID, next.ID, "removed-record"}, "action": "retry"}
	check := h.call("POST", "messages/preview", body, 200)
	if check["affected"] != float64(1) || check["skipped"] != float64(2) || check["eligible"].([]any)[0] != next.ID {
		t.Fatal(check)
	}
	h.status(next, "waiting")
	h.status(first, "accepted")
	h.call("POST", "messages/action", body, 200)
	h.status(first, "accepted")
	h.status(next, "queued")
	if dst.count.Load() != 1 {
		t.Fatal("duplicate acceptance")
	}
}

// A real transaction must roll back even if the last event insert fails.
// Inject SQLSTATE disk_full in a private test schema instead of filling a disk.
func TestStorageErrorDoesNotAcknowledge(t *testing.T) {
	h := fixture(t)
	ctx := t.Context()
	if _, err := h.s.db.Exec(ctx, `CREATE FUNCTION refuse_event() RETURNS trigger LANGUAGE plpgsql AS $$
    BEGIN
       RAISE EXCEPTION 'simulated storage exhaustion' USING ERRCODE='53100';
    END
    $$;
    CREATE TRIGGER reject_insert BEFORE INSERT ON events FOR EACH ROW EXECUTE FUNCTION refuse_event();`); err != nil {
		t.Fatal(err)
	}
	input := submitInput{From: "orders@team.example", To: []string{"local@to.example"}, Text: "hello"}
	headers := []string{"Authorization", "Bearer " + h.key, "Idempotency-Key", "storage-error"}
	h.call("POST", "v1/send", input, 415, append(headers, "Content-Type", "application/jsonp")...)
	result := h.call("POST", "v1/send", input, 503, headers...)
	if result["error"] != "storage_unavailable" {
		t.Fatal(result)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := h.s.SMTPServer()
	go server.Serve(listener)
	defer server.Close()
	client, err := smtp.Dial(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if err := client.Auth(sasl.NewPlainClient("", h.app, h.password)); err != nil {
		t.Fatal(err)
	}
	data := strings.NewReader("From: orders@team.example\r\nSubject: test\r\n\r\nlocal\r\n")
	err = client.SendMail(input.From, input.To, data)
	var reply *smtp.SMTPError
	if !errors.As(err, &reply) || reply.Code != 451 {
		t.Fatalf("expected temporary SMTP failure, got %v", err)
	}
	var count int
	err = h.s.db.QueryRow(ctx, `SELECT (SELECT count(*) FROM messages)+(SELECT count(*) FROM bodies)+
       (SELECT count(*) FROM deliveries)+(SELECT count(*) FROM events)`).Scan(&count)
	if err != nil || count != 0 {
		t.Fatalf("partial state after rollback: %d, %v", count, err)
	}
	if _, err = h.s.db.Exec(ctx, "DROP TRIGGER reject_insert ON events"); err != nil {
		t.Fatal(err)
	}
	saved := h.call("POST", "v1/send", input, 202, append(headers, "Content-Type", "application/json; charset=utf-8")...)
	replayed := h.call("POST", "v1/send", input, 202, headers...)
	if saved["replay"] != false || replayed["replay"] != true || saved["id"] != replayed["id"] {
		t.Fatal("retry after recovery failed")
	}
}
