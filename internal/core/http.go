package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type request struct {
	w    http.ResponseWriter
	r    *http.Request
	ctx  context.Context
	user User
}

func (a request) id() string { return a.r.PathValue("id") }
func (a request) token() string {
	c, err := a.r.Cookie("mh_session")
	if err != nil {
		return ""
	}
	return c.Value
}
func (a request) bearer() string {
	value, ok := strings.CutPrefix(a.r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return ""
	}
	return value
}
func (a request) decode(v any) error {
	mediaType, _, _ := strings.Cut(a.r.Header.Get("Content-Type"), ";")
	if !strings.EqualFold(strings.TrimSpace(mediaType), "application/json") {
		return fail(415, "json_required")
	}
	d := json.NewDecoder(a.r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		var size *http.MaxBytesError
		if errors.As(err, &size) {
			return fail(413, "message_too_large")
		}
		return invalid("invalid_json")
	}
	if d.Decode(new(any)) != io.EOF {
		return invalid("invalid_json")
	}
	return nil
}

type handler func(request) (any, error)
type access int

const (
	external access = iota
	public
	viewer
	operator
	admin
)

func permitted(role string, minRole access) bool {
	return role == "admin" || role == "operator" && minRole <= operator || role == "viewer" && minRole <= viewer
}
func sendJSON(w http.ResponseWriter, status int, object any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(object)
}
func sendError(w http.ResponseWriter, err error) {
	var e *apiError
	var p *pgconn.PgError
	switch {
	case errors.As(err, &e):
	case errors.Is(err, pgx.ErrNoRows):
		e = &apiError{404, "not_found"}
	case errors.As(err, &p) && p.Code == "23505":
		e = &apiError{409, "already_exists"}
	case errors.As(err, &p) && p.Code == "23503":
		e = &apiError{409, "in_use"}
	case errors.As(err, &p) && (strings.HasPrefix(p.Code, "53") || p.Code == "25006" || p.Code == "57P03"):
		// PostgreSQL resource exhaustion, a read-only instance, or a server
		// that is still starting. Do not acknowledge an uncommitted submit.
		safeError("storage", err)
		e = &apiError{503, "storage_unavailable"}
	case errors.Is(err, context.DeadlineExceeded):
		e = &apiError{504, "timeout"}
	default:
		safeError("api", err)
		e = &apiError{500, "internal"}
	}
	sendJSON(w, e.Status, M{"error": e.Code})
}
func (s *Server) wrap(level access, fn handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		defer cancel()
		a := request{w: w, r: r, ctx: ctx}
		r.Body = http.MaxBytesReader(w, r.Body, maxHTTPBody)
		if level != external && r.Method != http.MethodGet && r.Method != http.MethodHead {
			if r.Header.Get("X-MailHelm") != "console" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				sendError(w, denied())
				return
			}
			if origin := r.Header.Get("Origin"); origin != "" {
				u, err := url.Parse(origin)
				if err != nil || !strings.EqualFold(u.Host, r.Host) {
					sendError(w, denied())
					return
				}
			}
		}
		if level >= viewer {
			user, err := s.session(ctx, a.token())
			if err != nil {
				sendError(w, err)
				return
			}
			if !permitted(user.Role, level) {
				sendError(w, denied())
				return
			}
			a.user = user
		}
		result, err := fn(a)
		if err != nil {
			sendError(w, err)
			return
		}
		if result == nil {
			return
		}
		readOnly := r.URL.Path == "/api/simulate" || r.URL.Path == "/api/rules/impact" || r.URL.Path == "/api/messages/preview"
		if r.Method == http.MethodPost && level >= viewer && !readOnly {
			s.notify()
		}
		status := 200
		if _, ok := result.(queued); ok {
			status = 202
		}
		sendJSON(w, status, result)
	}
}
func (s *Server) Handler(frontend fs.FS) http.Handler {
	mux := http.NewServeMux()
	route := func(method, path string, l access, fn handler) { mux.HandleFunc(method+" /api/"+path, s.wrap(l, fn)) }
	route("GET", "session", public, s.sessionInfo)
	route("POST", "setup", public, s.setup)
	route("POST", "login", public, s.login)
	route("POST", "logout", viewer, s.logout)
	route("POST", "account", viewer, s.account)
	route("GET", "state", viewer, s.state)
	route("GET", "overview", viewer, s.overview)
	route("GET", "history", viewer, s.history)
	route("GET", "messages", viewer, s.messages)
	route("GET", "messages/{id}", viewer, s.message)
	route("GET", "messages/{id}/eml", admin, s.download)
	route("POST", "messages/action", operator, s.queueAction)
	route("POST", "messages/preview", operator, s.queueAction)
	route("POST", "simulate", viewer, s.simulate)
	route("POST", "rules/impact", operator, s.impact)
	route("POST", "rules", operator, s.publish)
	route("POST", "providers", admin, s.saveProvider)
	route("POST", "providers/{id}/{action}", operator, s.providerAction)
	route("POST", "apps", admin, s.saveApp)
	route("POST", "apps/{id}/rotate", admin, s.rotateApp)
	route("POST", "domains", admin, s.saveDomain)
	route("POST", "domains/{id}/check", operator, s.checkDomain)
	route("POST", "test", admin, s.testMail)
	route("GET", "members", admin, s.members)
	route("POST", "members", admin, s.saveMember)
	route("GET", "audits", admin, s.audits)
	route("GET", "alerts", viewer, s.alerts)
	route("POST", "alerts/{id}/ack", operator, s.acknowledge)
	route("GET", "suppressions", operator, s.suppressions)
	route("POST", "suppressions", operator, s.suppress)
	route("POST", "settings", admin, s.saveSettings)
	route("POST", "settings/callback", admin, s.rotateCallback)
	route("POST", "settings/test", admin, s.testWebhook)
	route("GET", "export", admin, s.export)
	route("POST", "v1/send", external, s.send)
	route("GET", "v1/messages/{id}", external, s.deliveryStatus)
	route("POST", "v1/receipts", external, s.receipt)
	mux.HandleFunc("GET /api/stream", s.stream)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := s.db.Ping(ctx); err != nil {
			sendJSON(w, 503, M{"status": "unavailable"})
			return
		}
		sendJSON(w, 200, M{"status": "ok", "version": Version})
	})
	mux.HandleFunc("GET /metrics", s.metrics)
	mux.HandleFunc("GET /api/", func(w http.ResponseWriter, r *http.Request) { sendError(w, notFound()) })
	if frontend != nil {
		files := http.FileServerFS(frontend)
		mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/assets/") {
				w.Header().Set("Cache-Control", "public,max-age=31536000,immutable")
			}
			if r.URL.Path != "/" && !strings.Contains(r.URL.Path, ".") {
				r.URL.Path = "/"
			}
			files.ServeHTTP(w, r)
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		mux.ServeHTTP(w, r)
	})
}
func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	a := request{w: w, r: r, ctx: r.Context()}
	if _, err := s.session(r.Context(), a.token()); err != nil {
		sendError(w, err)
		return
	}
	f, ok := w.(http.Flusher)
	if !ok {
		sendError(w, invalid("stream"))
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	ch := make(chan struct{}, 1)
	s.subsMu.Lock()
	s.subs[ch] = true
	s.subsMu.Unlock()
	defer func() { s.subsMu.Lock(); delete(s.subs, ch); s.subsMu.Unlock() }()
	tick := time.NewTicker(20 * time.Second)
	defer tick.Stop()
	fmt.Fprint(w, ": ready\nretry: 10000\n\n")
	f.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			if _, err := s.session(r.Context(), a.token()); err != nil {
				return
			}
			if _, err := io.WriteString(w, ": alive\n\n"); err != nil {
				return
			}
		case <-ch:
			if _, err := io.WriteString(w, "data: refresh\n\n"); err != nil {
				return
			}
		}
		f.Flush()
	}
}
func (s *Server) appFromToken(a request) (App, error) {
	key := a.bearer()
	if key == "" || len(key) > 200 {
		return App{}, fail(401, "unauthorized")
	}
	var app App
	err := s.db.QueryRow(a.ctx, appSelect+" WHERE api_hash=$1 AND enabled", digest(key)).Scan(&app.ID, &app.Name, &app.Domains, &app.CIDRs, &app.Enabled, &app.PerDay, &app.Priority)
	if errors.Is(err, pgx.ErrNoRows) {
		return app, fail(401, "unauthorized")
	}
	if err != nil {
		return app, err
	}
	if !clientAllowed(clientAddr(a.r.RemoteAddr), app.CIDRs) {
		return app, denied()
	}
	return app, nil
}
func (s *Server) send(a request) (any, error) {
	app, err := s.appFromToken(a)
	if err != nil {
		return nil, err
	}
	var data submitInput
	if err := a.decode(&data); err != nil {
		return nil, err
	}
	raw, err := data.compose(s.cfg.SMTPDomain)
	if err != nil {
		return nil, err
	}
	return s.enqueue(a.ctx, submission{Source: "api", AppID: app.ID, KeyHash: digest(a.bearer()), IP: clientAddr(a.r.RemoteAddr), From: data.From, To: data.To, MIME: raw, Idempotency: a.r.Header.Get("Idempotency-Key"), RequestHash: digest(string(jsonBytes(data)))})
}
func (s *Server) testMail(a request) (any, error) {
	var input struct {
		AppID string `json:"app_id"`
		submitInput
	}
	if err := a.decode(&input); err != nil {
		return nil, err
	}
	raw, err := input.compose(s.cfg.SMTPDomain)
	if err != nil {
		return nil, err
	}
	if err := audit(a.ctx, s.db, a.user.Email, "message.test", input.AppID); err != nil {
		return nil, err
	}
	return s.enqueue(a.ctx, submission{Source: "console", AppID: input.AppID, From: input.From, To: input.To, MIME: raw})
}
func (s *Server) deliveryStatus(a request) (any, error) {
	app, err := s.appFromToken(a)
	if err != nil {
		return nil, err
	}
	result, err := readRows(a.ctx, s.db, `SELECT d.id,d.recipient,d.status,d.attempts,d.reason,d.updated_at FROM deliveries d JOIN messages m ON m.id=d.message_id WHERE m.app_id=$1 AND m.id=$2 ORDER BY d.id`, app.ID, a.id())
	if err == nil && len(result) == 0 {
		return nil, notFound()
	}
	return M{"id": a.id(), "deliveries": result}, err
}
func (s *Server) metrics(w http.ResponseWriter, r *http.Request) {
	key := os.Getenv("MAILHELM_METRICS_TOKEN")
	a := request{w: w, r: r, ctx: r.Context()}
	if key == "" || !matches(digest(a.bearer()), digest(key)) {
		sendError(w, fail(401, "unauthorized"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	rows, err := readRows(ctx, s.db, "SELECT status,count(*) AS count FROM deliveries GROUP BY status")
	if err != nil {
		sendError(w, err)
		return
	}
	providers, err := loadProviders(ctx, s.db, true)
	if err != nil {
		sendError(w, err)
		return
	}
	var age float64
	if err := s.db.QueryRow(ctx, `SELECT COALESCE(extract(epoch FROM now()-min(created_at)),0) FROM deliveries WHERE status IN ('queued','waiting','retry')`).Scan(&age); err != nil {
		sendError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	fmt.Fprintf(w, "# TYPE mailhelm_oldest_wait_seconds gauge\nmailhelm_oldest_wait_seconds %.3f\n# TYPE mailhelm_deliveries gauge\n", age)
	for _, x := range rows {
		fmt.Fprintf(w, "mailhelm_deliveries{status=%q} %v\n", x["status"], x["count"])
	}
	for _, p := range providers {
		fmt.Fprintf(w, "mailhelm_provider_state{provider=%q,state=%q} 1\n", p.ID, p.State)
		fmt.Fprintf(w, "mailhelm_provider_inflight{provider=%q} %d\n", p.ID, p.Used.Concurrent)
		fmt.Fprintf(w, "mailhelm_provider_latency_ms{provider=%q} %d\n", p.ID, p.Latency)
		fmt.Fprintf(w, "mailhelm_provider_month_used{provider=%q} %d\n", p.ID, p.Used.Month)
	}
}
func (a request) number(name string, def, upper int) int {
	n, err := strconv.Atoi(a.r.URL.Query().Get(name))
	if err != nil || n < 1 {
		return def
	}
	return min(n, upper)
}
