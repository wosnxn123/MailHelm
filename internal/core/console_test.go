package core

import (
	"context"
	"io/fs"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	console "github.com/wosnxn123/MailHelm/web"
)

// A real empty workspace, a seeded simulator and an in-process SMTP sink.
// No account, URL or provider credentials from a running installation are used.
func TestBrowserConsole(t *testing.T) {
	if os.Getenv("MAILHELM_E2E") != "1" {
		t.Skip("use make e2e to run the browser suite")
	}
	if os.Getenv("MAILHELM_TEST_DATABASE_URL") == "" {
		t.Fatal("MAILHELM_TEST_DATABASE_URL is required")
	}
	frontend := console.Files()
	index, err := fs.ReadFile(frontend, "index.html")
	if err != nil || !strings.Contains(string(index), "/assets/") {
		t.Fatal("build the web console first")
	}
	live := testServer(t)
	demo := openTestWorkspace(t, true)
	sandbox := httptest.NewServer(demo.Handler(frontend))
	defer sandbox.Close()
	svc := httptest.NewServer(live.Handler(frontend))
	defer svc.Close()
	dst := startSink(t, "normal")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { live.RunWorkers(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	path, err := filepath.Abs("../../web")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), filepath.Join(path, "node_modules/.bin/playwright"), "test")
	cmd.Dir = path
	cmd.Env = append(os.Environ(), "MH_TEST_LIVE="+svc.URL, "MH_TEST_DEMO="+sandbox.URL, "MH_TEST_TOKEN="+live.cfg.SetupToken, "MH_TEST_SINK="+dst.addr)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err = cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if n := dst.count.Load(); n != 1 {
		t.Fatalf("expected one test email at the local SMTP sink, got %d", n)
	}
	if !strings.Contains(dst.last.Load().(string), "X-MailHelm-ID:") {
		t.Fatal("missing delivery identifier")
	}
}
