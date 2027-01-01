package core

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"
)

// SMTP AUTH is mandatory even for loopback clients. Plaintext is an explicit
// exception for private development networks and has no effect on public peers.
func (s *Server) SMTPServer() *smtp.Server {
	server := smtp.NewServer(smtp.BackendFunc(func(conn *smtp.Conn) (smtp.Session, error) {
		return &smtpSession{server: s, client: clientAddr(conn.Conn().RemoteAddr().String()), conn: conn}, nil
	}))
	server.Domain = s.cfg.SMTPDomain
	server.Addr = s.cfg.SMTPAddr
	server.TLSConfig = s.cfg.TLS
	server.ReadTimeout = 60 * time.Second
	server.WriteTimeout = 30 * time.Second
	server.MaxRecipients = maxRecipients
	server.MaxMessageBytes = maxBytes
	server.AllowInsecureAuth = s.cfg.AllowLocalSMTP
	server.EnableSMTPUTF8 = true
	return server
}

type smtpSession struct {
	server     *Server
	client     netip.Addr
	conn       *smtp.Conn
	app        string
	secretHash []byte
	from       string
	recipients []string
	utf8       bool
}

func (s *smtpSession) Reset()        { s.from = ""; s.recipients = nil; s.utf8 = false }
func (s *smtpSession) Logout() error { s.Reset(); s.app = ""; s.secretHash = nil; return nil }
func (s *smtpSession) secure() bool {
	_, secure := s.conn.TLSConnectionState()
	return secure || s.server.cfg.AllowLocalSMTP && s.server.networkAllowed(s.client)
}
func (s *smtpSession) AuthMechanisms() []string {
	if !s.secure() {
		return nil
	}
	return []string{"PLAIN", "LOGIN"}
}

type loginAuth struct {
	session *smtpSession
	step    int
	user    string
}

func (a *loginAuth) Next(value []byte) ([]byte, bool, error) {
	if a.step == 0 && value == nil {
		a.step = 1
		return []byte("Username:"), false, nil
	}
	if a.step < 2 {
		a.user = string(value)
		a.step = 2
		return []byte("Password:"), false, nil
	}
	return nil, true, a.session.authenticate("", a.user, string(value))
}
func (s *smtpSession) Auth(mech string) (sasl.Server, error) {
	if !s.secure() {
		return nil, smtp.ErrAuthFailed
	}
	switch mech {
	case "PLAIN":
		return sasl.NewPlainServer(s.authenticate), nil
	case "LOGIN":
		return &loginAuth{session: s}, nil
	default:
		return nil, smtp.ErrAuthUnknownMechanism
	}
}
func (s *smtpSession) authenticate(identity, user, password string) error {
	if identity != "" && identity != user || !s.server.allow("smtp:"+s.client.String(), 100*time.Millisecond, 100) {
		return smtp.ErrAuthFailed
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var passwordHash []byte
	var networks []string
	err := s.server.db.QueryRow(ctx, "SELECT smtp_hash,cidrs FROM apps WHERE enabled AND id=$1", user).Scan(&passwordHash, &networks)
	if err != nil || !matches(passwordHash, digest(password)) || !clientAllowed(s.client, networks) {
		return smtp.ErrAuthFailed
	}
	s.app = user
	s.secretHash = passwordHash
	return nil
}
func (s *smtpSession) Mail(from string, opts *smtp.MailOptions) error {
	if s.app == "" {
		return smtp.ErrAuthRequired
	}
	addr, err := mailbox(from)
	if err != nil {
		return smtpFailure(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := authorizeSender(ctx, s.server.db, s.app, emailDomain(addr), emailDomain(addr)); err != nil {
		return smtpFailure(err)
	}
	s.from = addr
	s.utf8 = opts != nil && opts.UTF8
	return nil
}
func (s *smtpSession) Rcpt(to string, _ *smtp.RcptOptions) error {
	addr, err := mailbox(to)
	if err != nil {
		return smtpFailure(err)
	}
	s.recipients = append(s.recipients, addr)
	return nil
}
func (s *smtpSession) Data(r io.Reader) error {
	raw, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if errors.Is(err, smtp.ErrDataTooLarge) || len(raw) > maxBytes {
		return smtp.ErrDataTooLarge
	}
	if err != nil {
		return smtpFailure(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	result, err := s.server.enqueue(ctx, submission{AppID: s.app, KeyHash: s.secretHash, IP: s.client, Source: "smtp", From: s.from, To: s.recipients, UTF8: s.utf8, MIME: raw})
	if err != nil {
		return smtpFailure(err)
	}
	// go-smtp accepts SMTPError for a custom successful response as well.
	return &smtp.SMTPError{Code: 250, EnhancedCode: smtp.EnhancedCode{2, 0, 0}, Message: "queued as " + result.ID}
}
func smtpFailure(err error) error {
	var e *apiError
	if errors.As(err, &e) {
		switch e.Status {
		case 429:
			return &smtp.SMTPError{Code: 452, EnhancedCode: smtp.EnhancedCode{4, 5, 3}, Message: "Application quota reached"}
		case 413:
			return smtp.ErrDataTooLarge
		case 400, 403:
			return &smtp.SMTPError{Code: 550, EnhancedCode: smtp.EnhancedCode{5, 7, 1}, Message: e.Code}
		}
	}
	return &smtp.SMTPError{Code: 451, EnhancedCode: smtp.EnhancedCode{4, 3, 0}, Message: "Submission temporarily unavailable"}
}

// Outbound sockets connect directly to the checked address. Private smarthosts
// require explicit network configuration. TLS still verifies the original name.
func (s *Server) dial(ctx context.Context, network, address string, allowPrivate, requirePrivate bool) (net.Conn, error) {
	if s.cfg.Demo {
		return nil, errors.New("offline demo")
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	dialer := net.Dialer{Timeout: 6 * time.Second}
	for _, ip := range ips {
		ip = ip.Unmap()
		local := s.networkAllowed(ip)
		public := ip.IsGlobalUnicast() && !ip.IsPrivate() && !ip.IsLoopback() && !sharedNetwork.Contains(ip)
		if requirePrivate && !local || !public && !(allowPrivate && local) || ip.IsLinkLocalUnicast() || ip.IsMulticast() || ip.IsUnspecified() {
			continue
		}
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
	}
	return nil, errors.New("no reachable authorized address")
}

var sharedNetwork = netip.MustParsePrefix("100.64.0.0/10")

type smtpConn struct {
	raw      net.Conn
	c        *smtp.Client
	revision time.Time
	used     time.Time
}
type smtpPool struct {
	mu   sync.Mutex
	idle map[string][]*smtpConn
}

func newSMTPPool() *smtpPool { return &smtpPool{idle: map[string][]*smtpConn{}} }
func (pool *smtpPool) pop(p Provider) *smtpConn {
	pool.mu.Lock()
	defer pool.mu.Unlock()
	for len(pool.idle[p.ID]) > 0 {
		all := pool.idle[p.ID]
		sc := all[len(all)-1]
		pool.idle[p.ID] = all[:len(all)-1]
		if !sc.revision.Equal(p.Revision) || time.Since(sc.used) > 25*time.Second {
			sc.raw.Close()
			continue
		}
		return sc
	}
	return nil
}
func (pool *smtpPool) put(p Provider, sc *smtpConn) {
	pool.mu.Lock()
	defer pool.mu.Unlock()
	if len(pool.idle[p.ID]) >= min(p.Config.Concurrency, 16) {
		sc.raw.Close()
		return
	}
	sc.used = time.Now()
	pool.idle[p.ID] = append(pool.idle[p.ID], sc)
}
func (pool *smtpPool) prune(all bool) {
	pool.mu.Lock()
	defer pool.mu.Unlock()
	for key, conns := range pool.idle {
		remaining := conns[:0]
		for _, sc := range conns {
			if all || time.Since(sc.used) > 25*time.Second {
				sc.raw.Close()
			} else {
				remaining = append(remaining, sc)
			}
		}
		if len(remaining) == 0 {
			delete(pool.idle, key)
		} else {
			pool.idle[key] = remaining
		}
	}
}
func (pool *smtpPool) close() { pool.prune(true) }

type outcome struct {
	status, stage   string
	code            int
	providerFailure bool
	latency         int
}

func classify(stage string, err error) outcome {
	r := outcome{status: "retry", stage: stage, providerFailure: true}
	var se *smtp.SMTPError
	if errors.As(err, &se) {
		r.code = se.Code
		if se.Code >= 500 && (stage == "recipient" || stage == "data" || stage == "reply" || stage == "sender") {
			r.status = "dead"
			r.providerFailure = false
		} else if stage == "recipient" && se.Code != 421 && se.Code != 451 {
			r.providerFailure = false
		}
		if stage == "reply" && (se.Code < 400 || se.Code >= 600) {
			r.status = "unknown"
		}
	} else if stage == "reply" {
		r.status = "unknown"
	}
	return r
}
func (s *Server) connect(ctx context.Context, p Provider, secret []byte) (*smtpConn, outcome) {
	cfg := p.Config
	if cfg.TLS == "plain" && !s.cfg.AllowLocalSMTP {
		return nil, classify("tls", errors.New("plain disabled"))
	}
	raw, err := s.dial(ctx, "tcp", net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)), true, cfg.TLS == "plain")
	if err != nil {
		return nil, classify("connect", err)
	}
	stop := context.AfterFunc(ctx, func() { raw.Close() })
	defer stop()
	ok := false
	defer func() {
		if !ok {
			raw.Close()
		}
	}()
	var c *smtp.Client
	tlsCfg := &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12, RootCAs: s.cfg.SMTPRoots}
	switch cfg.TLS {
	case "starttls":
		c, err = smtp.NewClientStartTLS(raw, tlsCfg)
	case "tls":
		conn := tls.Client(raw, tlsCfg)
		err = conn.HandshakeContext(ctx)
		if err == nil {
			c = smtp.NewClient(conn)
		}
	case "plain":
		c = smtp.NewClient(raw)
	default:
		return nil, classify("tls", errors.New("unsupported transport"))
	}
	if err != nil {
		return nil, classify("tls", err)
	}
	c.CommandTimeout = 12 * time.Second
	c.SubmissionTimeout = 30 * time.Second
	// NewClientStartTLS wraps the socket but leaves the handshake lazy.
	// EHLO over the new transport also verifies certificates on no-auth probes.
	if err := c.Hello(s.cfg.SMTPDomain); err != nil {
		if cfg.TLS == "starttls" {
			return nil, classify("tls", err)
		}
		return nil, classify("greeting", err)
	}
	if cfg.Username != "" {
		password, err := s.open("provider:"+p.ID, secret)
		if err != nil {
			return nil, classify("auth", err)
		}
		auth, mechanisms := c.Extension("AUTH")
		if !auth {
			return nil, classify("auth", errors.New("authentication unavailable"))
		}
		var client sasl.Client
		if strings.Contains(" "+strings.ToUpper(mechanisms)+" ", " PLAIN ") {
			client = sasl.NewPlainClient("", cfg.Username, string(password))
		} else if strings.Contains(" "+strings.ToUpper(mechanisms)+" ", " LOGIN ") {
			client = sasl.NewLoginClient(cfg.Username, string(password))
		} else {
			return nil, classify("auth", errors.New("unsupported authentication mechanism"))
		}
		if err := c.Auth(client); err != nil {
			return nil, classify("auth", err)
		}
	}
	ok = true
	return &smtpConn{raw: raw, c: c, revision: p.Revision}, outcome{}
}
func (s *Server) relay(ctx context.Context, j job, p Provider, secret, mime []byte) (result outcome) {
	start := time.Now()
	defer func() { result.latency = max(1, int(time.Since(start).Milliseconds())) }()
	if s.cfg.Demo {
		if err := s.markUncertain(ctx, j); err != nil {
			return classify("storage", err)
		}
		return outcome{status: "accepted", stage: "sandbox", code: 250}
	}
	sc := s.transport.pop(p)
	if sc == nil {
		var failure outcome
		sc, failure = s.connect(ctx, p, secret)
		if sc == nil {
			return failure
		}
	}
	stop := context.AfterFunc(ctx, func() { sc.raw.Close() })
	reuse := false
	defer func() {
		if stop() && reuse && ctx.Err() == nil {
			s.transport.put(p, sc)
		} else {
			sc.raw.Close()
		}
	}()
	msg := append([]byte("X-MailHelm-ID: "+j.ID+"\r\n"), mime...)
	if err := sc.c.Mail(j.Sender, &smtp.MailOptions{Size: int64(len(msg)), UTF8: j.UTF8}); err != nil {
		return classify("sender", err)
	}
	if err := sc.c.Rcpt(j.Recipient, nil); err != nil {
		return classify("recipient", err)
	}
	w, err := sc.c.Data()
	if err != nil {
		return classify("data", err)
	}
	if _, err = w.Write(msg); err != nil {
		return classify("body", err)
	}
	// The end-of-DATA marker is the point of no safe automatic replay.
	// Persist intent first. If the commit fails, disconnect without sending the marker.
	if err := s.markUncertain(ctx, j); err != nil {
		return classify("storage", err)
	}
	if _, err := w.CloseWithResponse(); err != nil {
		return classify("reply", err)
	}
	reuse = true
	return outcome{status: "accepted", stage: "reply", code: 250}
}
