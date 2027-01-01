package core

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"
	"github.com/jackc/pgx/v5"
	"github.com/pquerna/otp/totp"
)

// Each integration test owns a distinct PostgreSQL schema. Never truncate an
// operator's database or depend on the order in which tests execute.
func testServer(t testing.TB) *Server {
	t.Helper()
	return openTestWorkspace(t, false)
}

func openTestWorkspace(t testing.TB, demo bool) *Server {
	t.Helper()
	urlString := os.Getenv("MAILHELM_TEST_DATABASE_URL")
	if urlString == "" {
		t.Skip("set MAILHELM_TEST_DATABASE_URL to run the PostgreSQL integration suite")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, urlString)
	if err != nil {
		t.Fatal(err)
	}
	schemaName := "test_" + strings.ReplaceAll(id(), "-", "")
	if _, err := conn.Exec(ctx, "CREATE SCHEMA "+schemaName); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, err := conn.Exec(ctx, "DROP SCHEMA "+schemaName+" CASCADE")
		if err != nil {
			t.Error(err)
		}
		conn.Close(ctx)
	})
	dbURL, err := url.Parse(urlString)
	if err != nil {
		t.Fatal(err)
	}
	v := dbURL.Query()
	v.Set("search_path", schemaName)
	dbURL.RawQuery = v.Encode()
	cfg := Config{Key: digest(randomToken()), SetupToken: randomToken(), DatabaseURL: dbURL.String(), Workers: 8, SMTPDomain: "relay.example", SMTPAddr: "127.0.0.1:2525", AllowLocalSMTP: !demo, Demo: demo}
	s, err := Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

type harness struct {
	t                  testing.TB
	s                  *Server
	http               *httptest.Server
	browser            *http.Client
	app, key, password string
}

func fixture(t testing.TB) *harness {
	t.Helper()
	s := testServer(t)
	srv := httptest.NewServer(s.Handler(nil))
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	h := &harness{t: t, s: s, http: srv, browser: &http.Client{Jar: jar, Timeout: 10 * time.Second}}
	h.call("POST", "setup", M{"email": "admin@team.example", "name": "Test admin", "password": "my test admin password", "token": s.cfg.SetupToken}, 200)
	h.call("POST", "domains", M{"name": "team.example", "selector": "default", "enabled": true}, 200)
	created := h.call("POST", "apps", M{"name": "Shop", "domains": []string{"team.example"}, "enabled": true}, 200)
	h.app = created["id"].(string)
	h.key = created["api_key"].(string)
	h.password = created["smtp_password"].(string)
	return h
}
func (h *harness) call(method, path string, in any, status int, headers ...string) M {
	h.t.Helper()
	req, err := http.NewRequest(method, h.http.URL+"/api/"+path, bytes.NewReader(jsonBytes(in)))
	if err != nil {
		h.t.Fatal(err)
	}
	req.Header.Set("X-MailHelm", "console")
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := h.browser.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		h.t.Fatal(err)
	}
	if res.StatusCode != status {
		h.t.Fatalf("%s %s got %d, wanted %d (%s)", method, path, res.StatusCode, status, data)
	}
	var out M
	if len(data) > 0 && data[0] == '{' {
		if err := json.Unmarshal(data, &out); err != nil {
			h.t.Fatal(err)
		}
	}
	return out
}
func (h *harness) send(to ...string) string {
	h.t.Helper()
	response := h.call("POST", "v1/send", submitInput{From: "orders@team.example", To: to, Subject: "订单提醒", Text: "sensitive example"}, 202, "Authorization", "Bearer "+h.key)
	return response["id"].(string)
}
func (h *harness) runOne() job {
	h.t.Helper()
	ctx := context.Background()
	j, err := h.s.claim(ctx, false)
	if err != nil {
		h.t.Fatal(err)
	}
	if err := h.s.dispatch(ctx, j); err != nil {
		h.t.Fatal(err)
	}
	return j
}

type sink struct {
	addr  string
	count atomic.Int64
	last  atomic.Value
}
type sinkSession struct {
	sink *sink
	mode string
	conn *smtp.Conn
}

func (*sinkSession) Reset()                               {}
func (*sinkSession) Logout() error                        { return nil }
func (*sinkSession) Mail(string, *smtp.MailOptions) error { return nil }
func (s *sinkSession) Rcpt(to string, _ *smtp.RcptOptions) error {
	if strings.HasPrefix(to, "refused") {
		return &smtp.SMTPError{Code: 550, Message: "recipient rejected"}
	}
	if s.mode == "busy" {
		return &smtp.SMTPError{Code: 451, Message: "temporarily unavailable"}
	}
	return nil
}
func (s *sinkSession) Data(r io.Reader) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	s.sink.count.Add(1)
	s.sink.last.Store(string(data))
	if s.mode == "unknown" {
		s.conn.Conn().Close()
	}
	return nil
}
func startSink(t testing.TB, mode string) *sink {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dst := &sink{addr: l.Addr().String()}
	srv := smtp.NewServer(smtp.BackendFunc(func(c *smtp.Conn) (smtp.Session, error) { return &sinkSession{dst, mode, c}, nil }))
	srv.Domain = "sink.example"
	srv.EnableSMTPUTF8 = true
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close(); l.Close() })
	return dst
}
func (h *harness) addProvider(dst *sink, priority, perMinute int) string {
	h.t.Helper()
	host, port, _ := net.SplitHostPort(dst.addr)
	num, _ := strconv.Atoi(port)
	cfg := ProviderConfig{Host: host, Port: num, TLS: "plain", Priority: priority, PerMinute: perMinute, Concurrency: 20, ResetDay: 1, Timezone: "UTC", UTF8: true}
	response := h.call("POST", "providers", M{"config": cfg, "name": fmt.Sprint("Provider ", priority), "enabled": true}, 200)
	return response["id"].(string)
}
func (h *harness) status(j job, want string) {
	h.t.Helper()
	var state string
	if err := h.s.db.QueryRow(context.Background(), "SELECT status FROM deliveries WHERE id=$1", j.ID).Scan(&state); err != nil || state != want {
		h.t.Fatalf("delivery status %s want %s: %v", state, want, err)
	}
}

func TestSMTPFailover(t *testing.T) {
	h := fixture(t)
	primary, secondary := startSink(t, "busy"), startSink(t, "normal")
	h.addProvider(primary, 1, 100)
	p2 := h.addProvider(secondary, 2, 100)
	sim := h.call("POST", "simulate", M{"app_id": h.app, "domain": "team.example", "scenario": "capped"}, 200)
	if sim["choice"] != p2 {
		t.Fatal(sim)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := h.s.SMTPServer()
	go srv.Serve(l)
	defer srv.Close()
	c, err := smtp.Dial(l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Mail("me@team.example", nil); err == nil {
		t.Fatal("missing credentials accepted")
	}
	if err := c.Auth(sasl.NewPlainClient("", h.app, h.password)); err != nil {
		t.Fatal(err)
	}
	if err := c.Mail("me@team.example", nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Rcpt("me@to.example", nil); err != nil {
		t.Fatal(err)
	}
	w, err := c.Data()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, "From: sender@team.example\r\nBcc: hidden@example.net\r\nSubject: Test\r\n\r\nHello\r\n"); err != nil {
		t.Fatal(err)
	}
	resp, err := w.CloseWithResponse()
	if err != nil {
		t.Fatal(err)
	}
	j := h.runOne()
	h.status(j, "accepted")
	if !strings.Contains(resp.StatusText, j.MessageID) {
		t.Fatalf("missing queued ID %s", resp.StatusText)
	}
	got := secondary.last.Load().(string)
	if strings.Contains(got, "Bcc:") || !strings.Contains(got, j.ID) || !strings.Contains(got, "Hello") || secondary.count.Load() != 1 {
		t.Fatal(got)
	}
	row := h.call("GET", "messages/"+j.ID, nil, 200)
	if len(row["events"].([]any)) != 5 || row["item"].(map[string]any)["provider_id"] != p2 {
		t.Fatal(row)
	}
	h.call("GET", "messages/"+j.ID+"/eml", nil, 200)
	h.call("GET", "overview", nil, 200)
	h.call("GET", "messages?status=accepted&q=me%40to.example", nil, 200)
}

func TestUnknownAndRecovery(t *testing.T) {
	h := fixture(t)
	first, backup := startSink(t, "unknown"), startSink(t, "normal")
	h.addProvider(first, 1, 10)
	h.addProvider(backup, 2, 10)
	h.send("john@example.net")
	j := h.runOne()
	h.status(j, "unknown")
	if backup.count.Load() != 0 || first.count.Load() != 1 {
		t.Fatal("automatic duplicate")
	}
	h.call("POST", "messages/action", M{"action": "retry", "ids": []string{j.ID}}, 409)
	h.call("POST", "messages/action", M{"action": "confirm", "ids": []string{j.ID}, "confirm": true}, 200)
	h.status(j, "accepted")
	ctx := context.Background()
	for _, danger := range []bool{false, true} {
		h.send("jay@example.net")
		task, err := h.s.claim(ctx, false)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = h.s.db.Exec(ctx, "UPDATE deliveries SET lease_until=now()-interval '30 seconds',uncertain=$2 WHERE id=$1", task.ID, danger); err != nil {
			t.Fatal(err)
		}
		if err := h.s.recoverLeases(ctx); err != nil {
			t.Fatal(err)
		}
		if danger {
			h.status(task, "unknown")
		} else {
			h.status(task, "queued")
			h.call("POST", "messages/action", M{"action": "cancel", "ids": []string{task.ID}}, 200)
		}
	}
}
func TestHTTPIdempotencyAndReceipt(t *testing.T) {
	h := fixture(t)
	dst := startSink(t, "normal")
	h.addProvider(dst, 1, 0)
	input := submitInput{From: "orders@team.example", To: []string{"user@example.net", "refused@example.net"}, Subject: "Order", Text: "body"}
	call := func(status int) M {
		return h.call("POST", "v1/send", input, status, "Authorization", "Bearer "+h.key, "Idempotency-Key", "order-42")
	}
	first := call(202)
	repeat := call(202)
	if first["id"] != repeat["id"] || repeat["replay"] != true {
		t.Fatal(repeat)
	}
	input.Subject = "Changed"
	call(409)
	j1, j2 := h.runOne(), h.runOne()
	if strings.HasPrefix(j1.Recipient, "refused") {
		j1, j2 = j2, j1
	}
	h.status(j1, "accepted")
	h.status(j2, "dead")
	if dst.count.Load() != 1 {
		t.Fatal("accepted recipient duplicated")
	}
	secret := h.call("POST", "settings/callback", M{}, 200)["secret"].(string)
	post := func(event, outcome string) {
		data := M{"event_id": event, "delivery_id": j1.ID, "outcome": outcome}
		stamp := strconv.FormatInt(time.Now().Unix(), 10)
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(stamp + "."))
		mac.Write(jsonBytes(data))
		h.call("POST", "v1/receipts", data, 200, "X-MailHelm-Timestamp", stamp, "X-MailHelm-Signature", hex.EncodeToString(mac.Sum(nil)))
	}
	post("1", "delivered")
	post("1", "delivered")
	post("2", "bounced")
	post("3", "delivered")
	h.status(j1, "bounced")
	h.send("user@example.net")
	if _, err := h.s.claim(context.Background(), false); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("suppressed task was eligible")
	}
	h.call("POST", "suppressions", M{"address": "user@example.net", "remove": true}, 200)
	h.call("GET", "v1/messages/"+j1.MessageID, nil, 200, "Authorization", "Bearer "+h.key)
	h.call("POST", "apps/"+h.app+"/rotate", M{}, 200)
	h.call("POST", "v1/send", input, 401, "Authorization", "Bearer "+h.key)
}
func TestConcurrentReservations(t *testing.T) {
	h := fixture(t)
	dst := startSink(t, "normal")
	h.addProvider(dst, 1, 3)
	addresses := []string{}
	for n := range 15 {
		addresses = append(addresses, fmt.Sprintf("test%d@to.example", n))
	}
	h.send(addresses...)
	ctx := context.Background()
	var wg sync.WaitGroup
	for range 15 {
		wg.Go(func() {
			j, err := h.s.claim(ctx, false)
			if err == nil {
				err = h.s.dispatch(ctx, j)
			}
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if sent := dst.count.Load(); sent != 3 {
		t.Fatalf("expected 3 sent, got %d", sent)
	}
	var waiting int
	if err := h.s.db.QueryRow(ctx, "SELECT count(*) FROM deliveries WHERE status='waiting' AND attempts=0").Scan(&waiting); err != nil || waiting != 12 {
		t.Fatalf("waiting=%d err=%v", waiting, err)
	}
	state := h.call("GET", "state", nil, 200)
	if len(state["providers"].([]any)) != 1 {
		t.Fatal(state)
	}
}
func TestMembersAndVersions(t *testing.T) {
	h := fixture(t)
	member := M{"email": "viewer@team.example", "name": "Reader", "role": "viewer", "password": "reader password", "enabled": true}
	h.call("POST", "members", member, 200)
	rules := []Rule{{Name: "Default", TTL: 300, Strategy: "cost", Targets: []Target{}}}
	h.call("POST", "rules", M{"base": 1, "rules": rules}, 200)
	h.call("POST", "rules", M{"base": 1, "rules": rules}, 409)
	h.call("POST", "rules", M{"base": 2, "rollback": 1}, 200)
	h.call("POST", "settings", M{"settings": defaults()}, 200)
	h.call("GET", "export", nil, 200)
	key := h.call("POST", "account", M{"action": "begin", "password": "my test admin password"}, 200)
	code, err := totp.GenerateCode(key["secret"].(string), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	h.call("POST", "account", M{"action": "enable", "password": "my test admin password", "code": code}, 200)
	h.call("POST", "logout", M{}, 200)
	h.call("GET", "state", nil, 401)
	h.call("POST", "login", M{"email": "admin@team.example", "password": "my test admin password"}, 400)
	h.call("POST", "login", M{"email": "viewer@team.example", "password": "reader password"}, 200)
	h.call("GET", "state", nil, 200)
	h.call("POST", "rules", M{"base": 3, "rules": rules}, 403)
	h.call("GET", "members", nil, 403)
	h.call("GET", "messages/not-real/eml", nil, 403)
}
