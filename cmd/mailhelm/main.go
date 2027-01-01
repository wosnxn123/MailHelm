package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/wosnxn123/MailHelm/internal/core"
	console "github.com/wosnxn123/MailHelm/web"
)

func run() error {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "version", "--version":
			fmt.Println("MailHelm", core.Version)
			return nil
		case "health":
			target := os.Getenv("MAILHELM_HEALTH_URL")
			if target == "" {
				target = "http://127.0.0.1:8080/healthz"
			}
			c := http.Client{Timeout: 4 * time.Second}
			resp, err := c.Get(target)
			if err != nil {
				return err
			}
			resp.Body.Close()
			if resp.StatusCode != 200 {
				return fmt.Errorf("HTTP %d", resp.StatusCode)
			}
			return nil
		case "migrate":
		default:
			return fmt.Errorf("usage: mailhelm [health|version|migrate]")
		}
	}
	cfg, err := core.LoadConfig()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	boot, cancel := context.WithTimeout(ctx, 60*time.Second)
	srv, err := core.Open(boot, cfg)
	cancel()
	if err != nil {
		return err
	}
	defer srv.Close()
	if len(os.Args) > 1 {
		return nil
	}
	first, err := srv.NeedsSetup(ctx)
	if err != nil {
		return err
	}
	if first {
		slog.Info("Initialize the first administrator using your setup token", "token_file", filepath.Join(cfg.DataDir, "setup.token"))
	}
	listener, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		return err
	}
	defer listener.Close()
	smtp := srv.SMTPServer()
	var smtpListener net.Listener
	if !cfg.Demo {
		if cfg.TLS == nil && !cfg.AllowLocalSMTP {
			slog.Warn("SMTP AUTH unavailable until TLS is configured or local development is enabled")
		}
		smtpListener, err = net.Listen("tcp", cfg.SMTPAddr)
		if err != nil {
			return err
		}
		defer smtpListener.Close()
	}
	web := &http.Server{Handler: srv.Handler(console.Files()), ReadHeaderTimeout: 8 * time.Second, ReadTimeout: 45 * time.Second, IdleTimeout: 90 * time.Second,
		BaseContext: func(net.Listener) context.Context { return ctx }}
	done := make(chan struct{})
	go func() { srv.RunWorkers(ctx); close(done) }()
	shutdown := make(chan error, 2)
	go func() { shutdown <- web.Serve(listener) }()
	if smtpListener != nil {
		go func() { shutdown <- smtp.Serve(smtpListener) }()
	}
	slog.Info("MailHelm ready", "version", core.Version, "http", cfg.HTTPAddr, "demo", cfg.Demo, "workers", cfg.Workers)
	select {
	case <-ctx.Done():
	case err = <-shutdown:
		stop()
	}
	grace, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if smtpListener != nil {
		if smtp.Shutdown(grace) != nil {
			smtp.Close()
		}
	}
	if web.Shutdown(grace) != nil {
		web.Close()
	}
	<-done
	return err
}
func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	if err := run(); err != nil {
		slog.Error("MailHelm terminated", "error", err)
		os.Exit(1)
	}
}
