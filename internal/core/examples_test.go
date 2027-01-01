package core

import (
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Each client runs unmodified against the public HTTP or SMTP endpoint. The
// only recipient is a loopback SMTP sink. No application secret is persisted.
func TestClientExamples(t *testing.T) {
	if os.Getenv("MAILHELM_EXAMPLES") != "1" {
		t.Skip("use make examples to exercise installed client runtimes")
	}
	if os.Getenv("MAILHELM_TEST_DATABASE_URL") == "" {
		t.Fatal("MAILHELM_TEST_DATABASE_URL is required")
	}
	h := fixture(t)
	dst := startSink(t, "normal")
	h.addProvider(dst, 1, 0)
	run := func(t *testing.T, args []string, env ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), args[0], args[1:]...)
		cmd.Dir = "../.."
		cmd.Env = append([]string{
			"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"),
			"MAILHELM_URL=" + h.http.URL, "MAILHELM_API_KEY=" + h.key,
			"MAILHELM_FROM=orders@team.example", "MAILHELM_TO=client@sink.example",
		}, env...)
		out, err := cmd.Output()
		if err != nil {
			if failure, ok := err.(*exec.ExitError); ok {
				t.Logf("%s: %s", args[0], failure.Stderr)
			}
			t.Fatalf("%s: %v", args[0], err)
		}
		return strings.TrimSpace(string(out))
	}
	clients := [][]string{
		{"sh", "examples/send.sh"}, {"python3", "examples/send.py"},
		{"node", "examples/send.mjs"}, {"go", "run", "./examples/go"},
		{"java", "examples/Send.java"}, {"php", "examples/send.php"},
	}
	var first, delivery string
	for _, args := range clients {
		t.Run(args[0], func(t *testing.T) {
			key := "MAILHELM_IDEMPOTENCY_KEY=examples-" + args[0]
			var result queued
			if err := json.Unmarshal([]byte(run(t, args, key)), &result); err != nil || result.ID == "" || result.Replay {
				t.Fatalf("unexpected submission %v: %v", result, err)
			}
			if first == "" {
				first = result.ID
			}
			if err := json.Unmarshal([]byte(run(t, args, "MAILHELM_IDEMPOTENCY_KEY=examples-sh")), &result); err != nil || result.ID != first || !result.Replay {
				t.Fatalf("different clients must agree on the payload: %v, %v", result, err)
			}
			j := h.runOne()
			h.status(j, "accepted")
			delivery = j.ID
		})
	}
	t.Run("STARTTLS", func(t *testing.T) {
		cert := httptest.NewTLSServer(nil)
		defer cert.Close()
		ca := filepath.Join(t.TempDir(), "test-ca.crt")
		if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate().Raw}), 0600); err != nil {
			t.Fatal(err)
		}
		server := h.s.SMTPServer()
		server.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: cert.TLS.Certificates}
		server.AllowInsecureAuth = false
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		go server.Serve(listener)
		defer server.Close()
		host, port, _ := net.SplitHostPort(listener.Addr().String())
		if result := run(t, []string{"python3", "examples/smtp_send.py"}, "MAILHELM_APP_ID="+h.app, "MAILHELM_SMTP_PASSWORD="+h.password, "MAILHELM_CLIENT_CA="+ca, "MAILHELM_SMTP_HOST="+host, "MAILHELM_SMTP_PORT="+port); result != "Queued" {
			t.Fatal("unexpected SMTP submission result")
		}
		h.status(h.runOne(), "accepted")
	})
	t.Run("signed_receipt", func(t *testing.T) {
		key := h.call("POST", "settings/callback", M{}, 200)["secret"].(string)
		for range 2 {
			out := run(t, []string{"python3", "examples/receipt.py"}, "MAILHELM_RECEIPT_KEY="+key, "MAILHELM_EVENT_ID=test:1", "MAILHELM_DELIVERY_ID="+delivery, "MAILHELM_OUTCOME=delivered")
			if out != `{"ok":true}` {
				t.Fatal("unexpected receipt response")
			}
		}
		h.status(job{ID: delivery}, "delivered")
	})
	if n := dst.count.Load(); n != int64(len(clients)+1) {
		t.Fatalf("expected exactly %d submissions at the sink, got %d", len(clients)+1, n)
	}
}
