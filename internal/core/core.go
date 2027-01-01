// Package core implements MailHelm's submission, delivery and management services.
package core

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/time/rate"
)

//go:embed schema.sql
var schema string

const Version = "1.0.0"
const maxRecipients = 50
const maxBytes = 10 << 20
const maxQueue = 100000
const maxHTTPBody = (maxBytes * 2) + 4096
const leaseLength = 2 * time.Minute

type Config struct {
	DatabaseURL     string
	DataDir         string
	HTTPAddr        string
	SMTPAddr        string
	SMTPDomain      string
	TLS             *tls.Config
	SMTPRoots       *x509.CertPool
	Key             []byte
	SetupToken      string
	Demo            bool
	SecureCookies   bool
	AllowLocalSMTP  bool
	AllowedNetworks []netip.Prefix
	Workers         int
}

func env(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

func LoadConfig() (Config, error) {
	cfg := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"), DataDir: env("MAILHELM_DATA_DIR", "data"),
		HTTPAddr: env("MAILHELM_HTTP_ADDR", "127.0.0.1:8080"), SMTPAddr: env("MAILHELM_SMTP_ADDR", "127.0.0.1:2525"),
		SMTPDomain: env("MAILHELM_SMTP_DOMAIN", "mailhelm.local"),
		Demo:       os.Getenv("MAILHELM_DEMO") == "1", SecureCookies: os.Getenv("MAILHELM_SECURE_COOKIES") == "1",
		AllowLocalSMTP: os.Getenv("MAILHELM_ALLOW_PLAIN_LOCAL") == "1",
	}
	cfg.Workers, _ = strconv.Atoi(env("MAILHELM_WORKERS", "6"))
	if cfg.Workers < 1 || cfg.Workers > 64 {
		return cfg, errors.New("MAILHELM_WORKERS must be 1..64")
	}
	if cfg.DatabaseURL == "" {
		return cfg, errors.New("DATABASE_URL is required")
	}
	if strings.ContainsAny(cfg.SMTPDomain, " \t\r\n") {
		return cfg, errors.New("invalid SMTP server name")
	}
	for _, network := range strings.FieldsFunc(os.Getenv("MAILHELM_TRUSTED_NETWORKS"), func(r rune) bool { return r == ',' || r == ' ' }) {
		prefix, err := netip.ParsePrefix(network)
		if err != nil {
			return cfg, err
		}
		cfg.AllowedNetworks = append(cfg.AllowedNetworks, prefix)
	}
	if cert, key := os.Getenv("MAILHELM_TLS_CERT"), os.Getenv("MAILHELM_TLS_KEY"); cert != "" || key != "" {
		pair, err := tls.LoadX509KeyPair(cert, key)
		if err != nil {
			return cfg, err
		}
		cfg.TLS = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}}
	}
	if path := os.Getenv("MAILHELM_SMTP_CA"); path != "" {
		pem, err := os.ReadFile(path)
		if err != nil {
			return cfg, err
		}
		cfg.SMTPRoots, err = x509.SystemCertPool()
		if err != nil {
			return cfg, err
		}
		if !cfg.SMTPRoots.AppendCertsFromPEM(pem) {
			return cfg, errors.New("MAILHELM_SMTP_CA must contain at least one PEM certificate")
		}
	}
	if err := os.MkdirAll(cfg.DataDir, 0700); err != nil {
		return cfg, err
	}
	secret, err := loadSecret(cfg.DataDir, "master.key", os.Getenv("MAILHELM_MASTER_KEY"))
	if err != nil {
		return cfg, err
	}
	cfg.Key, err = base64.RawURLEncoding.DecodeString(secret)
	if err != nil || len(cfg.Key) != 32 {
		return cfg, errors.New("master key must be 32 bytes in unpadded URL-safe base64")
	}
	cfg.SetupToken, err = loadSecret(cfg.DataDir, "setup.token", os.Getenv("MAILHELM_SETUP_TOKEN"))
	if err != nil {
		return cfg, err
	}
	if len(cfg.SetupToken) < 16 {
		return cfg, errors.New("setup token must contain at least 16 characters")
	}
	if cfg.Demo {
		host, _, _ := net.SplitHostPort(cfg.HTTPAddr)
		if ip, err := netip.ParseAddr(host); err != nil || !ip.IsLoopback() {
			return cfg, errors.New("demo HTTP must bind to loopback")
		}
	}
	return cfg, nil
}
func loadSecret(dir, name, value string) (string, error) {
	if value != "" {
		return value, nil
	}
	file := filepath.Join(dir, name)
	existing, err := os.ReadFile(file)
	if err == nil {
		return strings.TrimSpace(string(existing)), nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	defer f.Close()
	value = randomToken()
	if _, err := io.WriteString(f, value+"\n"); err != nil {
		return "", err
	}
	return value, f.Sync()
}
func randomToken() string {
	var raw [32]byte
	_, _ = rand.Read(raw[:])
	return base64.RawURLEncoding.EncodeToString(raw[:])
}
func id() string                 { return uuid.NewString() }
func digest(value string) []byte { h := sha256.Sum256([]byte(value)); return h[:] }
func matches(a, b []byte) bool   { return subtle.ConstantTimeCompare(a, b) == 1 }

type Settings struct {
	Name             string `json:"name"`
	Timezone         string `json:"timezone"`
	MaxAttempts      int    `json:"max_attempts"`
	RetryBase        int    `json:"retry_base"`
	FailureThreshold int    `json:"failure_threshold"`
	Cooldown         int    `json:"cooldown"`
	BodyHours        int    `json:"body_hours"`
	ErrorDays        int    `json:"error_days"`
	HistoryDays      int    `json:"history_days"`
	QueueWarning     int    `json:"queue_warning"`
	BudgetUSD        int    `json:"budget_usd"`
	WebhookType      string `json:"webhook_type"`
}

func defaults() Settings {
	return Settings{
		Name: "MailHelm", Timezone: "UTC", MaxAttempts: 8, RetryBase: 30, FailureThreshold: 4, Cooldown: 90,
		BodyHours: 24, ErrorDays: 7, HistoryDays: 30, QueueWarning: 300, WebhookType: "generic",
	}
}
func (s Settings) valid() bool {
	_, err := time.LoadLocation(s.Timezone)
	return err == nil && s.Timezone != "" && validName(s.Name) && s.MaxAttempts >= 1 && s.MaxAttempts <= 40 && s.RetryBase >= 1 && s.RetryBase <= 3600 &&
		s.FailureThreshold > 0 && s.FailureThreshold <= 50 && s.Cooldown >= 5 && s.Cooldown <= 86400 && s.BodyHours >= 0 && s.BodyHours <= 720 &&
		s.ErrorDays >= 0 && s.ErrorDays <= s.HistoryDays && s.HistoryDays >= 1 && s.HistoryDays <= 3650 && s.QueueWarning >= 10 && s.QueueWarning <= 86400 && s.BudgetUSD >= 0 && s.BudgetUSD <= 10000000 &&
		(s.WebhookType == "generic" || s.WebhookType == "slack")
}

type Server struct {
	cfg      Config
	db       *pgxpool.Pool
	aead     cipher.AEAD
	wake     chan struct{}
	limiters sync.Map
	// A buffered signal is enough. Clients always refetch the authoritative state.
	subsMu     sync.Mutex
	subs       map[chan struct{}]bool
	lastSignal time.Time
	transport  *smtpPool
}
type dbtx interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func Open(ctx context.Context, cfg Config) (*Server, error) {
	block, err := aes.NewCipher(cfg.Key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, errors.New("malformed DATABASE_URL")
	}
	poolCfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	poolCfg.MaxConns = int32(cfg.Workers + 12)
	db, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, err
	}
	s := &Server{cfg: cfg, db: db, aead: aead, wake: make(chan struct{}, max(cfg.Workers, 1)), subs: make(map[chan struct{}]bool), transport: newSMTPPool()}
	if err = s.migrate(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("database initialization: %w", err)
	}
	if cfg.Demo {
		if err := s.seedDemo(ctx); err != nil {
			db.Close()
			return nil, err
		}
	}
	return s, nil
}
func (s *Server) Close() { s.transport.close(); s.db.Close() }
func (s *Server) seal(key string, data []byte) []byte {
	return s.aead.Seal(nil, nil, data, []byte(key))
}
func (s *Server) open(key string, data []byte) ([]byte, error) {
	return s.aead.Open(nil, nil, data, []byte(key))
}
func (s *Server) migrate(ctx context.Context) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(90987001)"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, schema); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO instance(key_check,settings,demo) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", s.seal("instance", []byte("mailhelm")), defaults(), s.cfg.Demo); err != nil {
			return err
		}
		var check []byte
		var demo bool
		var version int
		if err := tx.QueryRow(ctx, "SELECT key_check,demo,schema_version FROM instance").Scan(&check, &demo, &version); err != nil {
			return err
		}
		if version != 1 {
			return errors.New("unsupported schema version")
		}
		if demo != s.cfg.Demo {
			return errors.New("demo and live modes require separate databases")
		}
		if value, err := s.open("instance", check); err != nil || string(value) != "mailhelm" {
			return errors.New("database master key mismatch; restore the original master.key")
		}
		return nil
	})
}
func (s *Server) NeedsSetup(ctx context.Context) (bool, error) {
	var first bool
	err := s.db.QueryRow(ctx, "SELECT NOT EXISTS(SELECT FROM users)").Scan(&first)
	return first, err
}
func settings(ctx context.Context, q dbtx) (Settings, error) {
	var v Settings
	err := q.QueryRow(ctx, "SELECT settings FROM instance").Scan(&v)
	return v, err
}
func (s *Server) notify() {
	s.subsMu.Lock()
	defer s.subsMu.Unlock()
	if time.Since(s.lastSignal) < 500*time.Millisecond {
		return
	}
	s.lastSignal = time.Now()
	for ch := range s.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}
func (s *Server) kick() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
func validName(v string) bool {
	return strings.TrimSpace(v) != "" && len(v) <= 100 && !strings.ContainsAny(v, "\r\n\x00")
}

type limiterEntry struct {
	limiter *rate.Limiter
	expiry  time.Time
}

func (s *Server) allow(key string, period time.Duration, burst int) bool {
	entry, _ := s.limiters.LoadOrStore(key, &limiterEntry{rate.NewLimiter(rate.Every(period), burst), time.Now().Add(15 * time.Minute)})
	return entry.(*limiterEntry).limiter.Allow()
}
func (s *Server) networkAllowed(ip netip.Addr) bool {
	ip = ip.Unmap()
	if ip.IsLoopback() {
		return true
	}
	if !ip.IsPrivate() {
		return false
	}
	for _, network := range s.cfg.AllowedNetworks {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}
func clientAddr(remote string) netip.Addr {
	host, _, _ := net.SplitHostPort(remote)
	ip, _ := netip.ParseAddr(host)
	return ip.Unmap()
}
func clientAllowed(ip netip.Addr, networks []string) bool {
	if len(networks) == 0 {
		return true
	}
	for _, cidr := range networks {
		if p, err := netip.ParsePrefix(cidr); err == nil && p.Contains(ip) {
			return true
		}
	}
	return false
}

type M map[string]any

func readRows(ctx context.Context, q dbtx, sql string, args ...any) ([]map[string]any, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToMap)
}
func audit(ctx context.Context, q dbtx, actor, action, target string) error {
	_, err := q.Exec(ctx, "INSERT INTO audits(actor,action,target) VALUES($1,$2,$3)", actor, action, target)
	return err
}
func record(ctx context.Context, q dbtx, delivery, kind, provider, detail string, code int) error {
	_, err := q.Exec(ctx, `INSERT INTO events(delivery_id,kind,provider_id,detail,smtp_code) VALUES($1,$2,NULLIF($3,''),$4,$5)`, delivery, kind, provider, detail, code)
	return err
}
func alert(ctx context.Context, q dbtx, kind, subject string) error {
	_, err := q.Exec(ctx, `INSERT INTO alerts(kind,subject,notify_at) VALUES($1,$2,now())
 ON CONFLICT (kind,subject) WHERE acknowledged_at IS NULL DO UPDATE SET count=alerts.count+1, updated_at=now()`, kind, subject)
	return err
}
func safeError(task string, err error) {
	if err == nil || errors.Is(err, context.Canceled) {
		return
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		slog.Error(task, "db_code", pe.Code, "message", pe.Message)
		return
	}
	slog.Error(task, "error_type", fmt.Sprintf("%T", err))
}
func jsonBytes(v any) []byte { b, _ := json.Marshal(v); return b }
