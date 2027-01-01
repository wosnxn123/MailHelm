package core

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-smtp"
)

func TestRateAndBillingWindows(t *testing.T) {
	p := Provider{Enabled: true, Config: ProviderConfig{ResetDay: 15, Timezone: "Asia/Shanghai", Concurrency: 2, PerMinute: 5, PerMonth: 10, Domains: []string{"site.example"}}}
	now := time.Date(2027, 1, 14, 15, 59, 59, 0, time.UTC)
	day, month := p.windows(now)
	if day.Format(time.DateOnly) != "2027-01-14" || month.Format(time.DateOnly) != "2026-12-15" {
		t.Fatal(day, month)
	}
	_, next := p.windows(now.Add(time.Second))
	if next.Format(time.DateOnly) != "2027-01-15" {
		t.Fatal(next)
	}
	cases := []struct {
		usage  Usage
		domain string
		utf8   bool
		want   string
	}{
		{Usage{Minute: 4}, "site.example", false, "ready"},
		{Usage{Minute: 5}, "site.example", false, "per_minute"},
		{Usage{Month: 10}, "site.example", false, "per_month"},
		{Usage{Concurrent: 2}, "site.example", false, "concurrency"},
		{Usage{}, "other.example", false, "domain_denied"},
		{Usage{}, "site.example", true, "utf8_required"},
	}
	for _, c := range cases {
		p.Used = c.usage
		if got := p.reason(now, c.domain, c.domain, c.utf8); got != c.want {
			t.Errorf("got %s want %s", got, c.want)
		}
	}
}
func TestRuleSelection(t *testing.T) {
	list := []Provider{{ID: "a", Config: ProviderConfig{CostMicros: 12}}, {ID: "b", Config: ProviderConfig{CostMicros: 3}}, {ID: "c"}}
	rules := VersionedRules{Rules: []Rule{{AppID: "shop", Domain: "shop.example", Strategy: "cost", Targets: []Target{{"a", 9}, {"b", 1}}}, {Strategy: "priority"}}}
	if r := rules.match("shop", "other.example"); r.Strategy != "priority" {
		t.Fatal(r)
	}
	rule := rules.match("shop", "shop.example")
	if got := rule.ordered(list, "seed"); len(got) != 2 || got[0].ID != "b" {
		t.Fatal(got)
	}
	rule.Strategy = "weighted"
	var a int
	for range 1000 {
		seed := id()
		p := rule.ordered(list, seed)
		if p[0].ID != rule.ordered(list, seed)[0].ID {
			t.Fatal("unstable order")
		}
		if p[0].ID == "a" {
			a++
		}
	}
	if a < 820 || a > 970 {
		t.Fatalf("unexpected 9:1 weight distribution %d", a)
	}
}
func TestMIME(t *testing.T) {
	input := submitInput{From: "me@site.example", To: []string{"test@to.example"}, Subject: "欢迎", Text: "Hello\nworld", HTML: "<b>Hi</b>"}
	raw, err := input.compose("relay.example")
	if err != nil {
		t.Fatal(err)
	}
	raw = append([]byte("Bcc: hidden@site.example\r\n\t,hidden2@site.example\r\nX-MailHelm-ID: other\r\n"), raw...)
	cleaned, sender, _, err := cleanMIME(raw)
	if err != nil || sender != "site.example" || bytes.Contains(cleaned, []byte("hidden")) || bytes.Contains(cleaned, []byte("X-MailHelm")) {
		t.Fatal(err, string(cleaned))
	}
	msg, err := mail.ReadMessage(bytes.NewReader(cleaned))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(msg.Header.Get("Content-Type"), "multipart/alternative") {
		t.Fatal(msg.Header)
	}
	input.Subject = "hi\r\nBad: value"
	if _, err := input.compose("relay.example"); err == nil {
		t.Fatal("accepted multiline subject")
	}
	if _, _, _, err := cleanMIME([]byte("From: a@test.example\r\nFrom: b@test.example\r\n\r\nbody")); err == nil {
		t.Fatal("accepted duplicate From")
	}
	if domain("例子.测试") != "xn--fsqu00a.xn--0zwm56d" {
		t.Fatal("IDN normalization")
	}
}
func TestFailures(t *testing.T) {
	cases := []struct {
		stage   string
		err     error
		status  string
		breaker bool
	}{
		{"auth", &smtp.SMTPError{Code: 535}, "retry", true},
		{"recipient", &smtp.SMTPError{Code: 550}, "dead", false},
		{"recipient", &smtp.SMTPError{Code: 450}, "retry", false},
		{"reply", io.EOF, "unknown", true},
		{"reply", &smtp.SMTPError{Code: 451}, "retry", true},
		{"body", errors.New("connection closed"), "retry", true},
		{"connect", context.DeadlineExceeded, "retry", true},
	}
	for _, c := range cases {
		r := classify(c.stage, c.err)
		if r.status != c.status || c.breaker != r.providerFailure {
			t.Errorf("%+v => %+v", c, r)
		}
	}
}
