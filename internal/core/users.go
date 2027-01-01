package core

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image/png"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/pquerna/otp/totp"
	"golang.org/x/crypto/bcrypt"
)

type User struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
	MFA   bool   `json:"mfa"`
}

const demoID = "demo-admin"

func (s *Server) session(ctx context.Context, token string) (User, error) {
	if s.cfg.Demo {
		return User{demoID, "林晓", "demo@example.net", "admin", false}, nil
	}
	var user User
	if len(token) < 32 || len(token) > 100 {
		return user, fail(401, "unauthorized")
	}
	err := s.db.QueryRow(ctx, `SELECT u.id,u.name,u.email,u.role,u.totp IS NOT NULL FROM users u JOIN sessions s ON u.id=s.user_id WHERE s.token=$1 AND expires_at>now() AND u.enabled`, digest(token)).Scan(&user.ID, &user.Name, &user.Email, &user.Role, &user.MFA)
	if errors.Is(err, pgx.ErrNoRows) {
		return user, fail(401, "unauthorized")
	}
	return user, err
}
func (s *Server) sessionInfo(a request) (any, error) {
	first, err := s.NeedsSetup(a.ctx)
	if err != nil {
		return nil, err
	}
	result := M{"setup": first, "version": Version, "demo": s.cfg.Demo, "user": nil}
	user, err := s.session(a.ctx, a.token())
	if err == nil {
		result["user"] = user
	} else {
		var problem *apiError
		if !errors.As(err, &problem) {
			return nil, err
		}
	}
	return result, nil
}
func (s *Server) cookie(a request, token string) {
	maxAge := 43200
	if token == "" {
		maxAge = -1
	}
	http.SetCookie(a.w, &http.Cookie{Name: "mh_session", Path: "/", Value: token, HttpOnly: true, Secure: s.cfg.SecureCookies || a.r.TLS != nil, SameSite: http.SameSiteStrictMode, MaxAge: maxAge})
}
func startSession(ctx context.Context, q dbtx, u User) (string, error) {
	value := randomToken()
	if _, err := q.Exec(ctx, "INSERT INTO sessions(token,user_id,expires_at) VALUES ($1,$2,now()+interval '12 hours')", digest(value), u.ID); err != nil {
		return "", err
	}
	if _, err := q.Exec(ctx, "UPDATE users SET last_login=now() WHERE id=$1", u.ID); err != nil {
		return "", err
	}
	return value, audit(ctx, q, u.Email, "user.login", u.ID)
}

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Code     string `json:"code,omitempty"`
}

func hashPassword(value string) ([]byte, error) {
	if len(value) < 12 || len(value) > 72 || strings.TrimSpace(value) == "" {
		return nil, invalid("weak_password")
	}
	return bcrypt.GenerateFromPassword([]byte(value), bcrypt.DefaultCost)
}
func (s *Server) setup(a request) (any, error) {
	if s.cfg.Demo || !s.allow("setup:"+clientAddr(a.r.RemoteAddr).String(), 3*time.Second, 8) {
		return nil, denied()
	}
	var input struct {
		credentials
		Name  string `json:"name"`
		Token string `json:"token"`
	}
	if err := a.decode(&input); err != nil {
		return nil, err
	}
	if !matches(digest(s.cfg.SetupToken), digest(input.Token)) {
		return nil, invalid("invalid_setup_token")
	}
	email, err := mailbox(strings.ToLower(input.Email))
	if err != nil {
		return nil, err
	}
	if !validName(input.Name) {
		return nil, invalid("invalid_name")
	}
	password, err := hashPassword(input.Password)
	if err != nil {
		return nil, err
	}
	u := User{ID: id(), Name: input.Name, Email: email, Role: "admin"}
	var token string
	err = pgx.BeginFunc(a.ctx, s.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(a.ctx, "LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE"); err != nil {
			return err
		}
		tag, err := tx.Exec(a.ctx, `INSERT INTO users(id,name,email,role,password) SELECT $1,$2,$3,'admin',$4 WHERE NOT EXISTS(SELECT FROM users)`, u.ID, u.Name, u.Email, password)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return conflict("initialized")
		}
		if err := audit(a.ctx, tx, email, "instance.setup", u.ID); err != nil {
			return err
		}
		token, err = startSession(a.ctx, tx, u)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.cookie(a, token)
	return u, nil
}
func verifyOTP(secret []byte, code string, last int64) (int64, error) {
	if len(code) != 6 {
		return 0, invalid("totp_required")
	}
	now := time.Now().Unix() / 30
	for _, counter := range []int64{now, now - 1, now + 1} {
		if counter <= last {
			continue
		}
		expected, err := totp.GenerateCode(string(secret), time.Unix(counter*30, 0))
		if err == nil && matches([]byte(code), []byte(expected)) {
			return counter, nil
		}
	}
	return 0, invalid("invalid_totp")
}
func (s *Server) login(a request) (any, error) {
	if s.cfg.Demo {
		return nil, denied()
	}
	if !s.allow("login:"+clientAddr(a.r.RemoteAddr).String(), 2*time.Second, 10) {
		return nil, fail(429, "rate_limited")
	}
	var in credentials
	if err := a.decode(&in); err != nil {
		return nil, err
	}
	var u User
	var password, cipher []byte
	var previous int64
	err := s.db.QueryRow(a.ctx, "SELECT id,name,email,role,password,totp,last_totp FROM users WHERE email=$1 AND enabled", strings.ToLower(strings.TrimSpace(in.Email))).Scan(&u.ID, &u.Name, &u.Email, &u.Role, &password, &cipher, &previous)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if err != nil || bcrypt.CompareHashAndPassword(password, []byte(in.Password)) != nil {
		return nil, fail(401, "invalid_login")
	}
	var token string
	err = pgx.BeginFunc(a.ctx, s.db, func(tx pgx.Tx) error {
		var counter int64
		u.MFA = len(cipher) > 0
		if u.MFA {
			secret, err := s.open("totp:"+u.ID, cipher)
			if err != nil {
				return err
			}
			counter, err = verifyOTP(secret, in.Code, previous)
			if err != nil {
				return err
			}
		}
		tag, err := tx.Exec(a.ctx, `UPDATE users SET last_totp=$2 WHERE id=$1 AND enabled AND password=$3 AND last_totp=$4 AND totp IS NOT DISTINCT FROM $5::bytea`, u.ID, counter, password, previous, cipher)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return fail(401, "invalid_login")
		}
		token, err = startSession(a.ctx, tx, u)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.cookie(a, token)
	return u, nil
}
func (s *Server) logout(a request) (any, error) {
	if _, err := s.db.Exec(a.ctx, "DELETE FROM sessions WHERE token=$1", digest(a.token())); err != nil {
		return nil, err
	}
	s.cookie(a, "")
	return M{"ok": true}, nil
}
func (s *Server) account(a request) (any, error) {
	if s.cfg.Demo {
		return nil, invalid("demo_restricted")
	}
	var in struct {
		Action      string `json:"action"`
		Password    string `json:"password"`
		NewPassword string `json:"new_password"`
		Code        string `json:"code"`
		Name        string `json:"name"`
	}
	if err := a.decode(&in); err != nil {
		return nil, err
	}
	if !s.allow("profile:"+a.user.ID, 2*time.Second, 12) {
		return nil, fail(429, "rate_limited")
	}
	result := M{"ok": true}
	err := pgx.BeginFunc(a.ctx, s.db, func(tx pgx.Tx) error {
		var old, cipher, pending []byte
		var last int64
		err := tx.QueryRow(a.ctx, `SELECT u.password,u.totp,u.last_totp,s.pending_totp FROM users u JOIN sessions s ON u.id=s.user_id WHERE u.id=$1 AND s.token=$2 FOR UPDATE OF u,s`, a.user.ID, digest(a.token())).Scan(&old, &cipher, &last, &pending)
		if err != nil {
			return err
		}
		if in.Action != "profile" && bcrypt.CompareHashAndPassword(old, []byte(in.Password)) != nil {
			return invalid("invalid_login")
		}
		switch in.Action {
		case "profile":
			if !validName(in.Name) {
				return invalid("invalid_name")
			}
			_, err = tx.Exec(a.ctx, "UPDATE users SET name=$2 WHERE id=$1", a.user.ID, in.Name)
		case "password":
			hash, e := hashPassword(in.NewPassword)
			if e != nil {
				return e
			}
			_, err = tx.Exec(a.ctx, "UPDATE users SET password=$2 WHERE id=$1", a.user.ID, hash)
		case "begin":
			if len(cipher) > 0 {
				return conflict("already_exists")
			}
			key, e := totp.Generate(totp.GenerateOpts{Issuer: "MailHelm", AccountName: a.user.Email})
			if e != nil {
				return e
			}
			img, e := key.Image(220, 220)
			if e != nil {
				return e
			}
			var b bytes.Buffer
			if e := png.Encode(&b, img); e != nil {
				return e
			}
			result["secret"] = key.Secret()
			result["qr"] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
			_, err = tx.Exec(a.ctx, "UPDATE sessions SET pending_totp=$2 WHERE token=$1", digest(a.token()), s.seal("totp:"+a.user.ID, []byte(key.Secret())))
		case "enable", "disable":
			chosen := cipher
			if in.Action == "enable" {
				if cipher != nil {
					return conflict("already_exists")
				}
				chosen = pending
			}
			if len(chosen) == 0 {
				return invalid("invalid_totp")
			}
			raw, e := s.open("totp:"+a.user.ID, chosen)
			if e != nil {
				return e
			}
			counter, e := verifyOTP(raw, in.Code, last)
			if e != nil {
				return e
			}
			if in.Action == "disable" {
				chosen = nil
				counter = 0
			}
			if _, e := tx.Exec(a.ctx, "UPDATE sessions SET pending_totp=NULL WHERE token=$1", digest(a.token())); e != nil {
				return e
			}
			_, err = tx.Exec(a.ctx, "UPDATE users SET totp=$2,last_totp=$3 WHERE id=$1", a.user.ID, chosen, counter)
		default:
			return invalid("invalid_action")
		}
		if err != nil {
			return err
		}
		if in.Action != "profile" && in.Action != "begin" {
			if _, err = tx.Exec(a.ctx, "DELETE FROM sessions WHERE user_id=$1 AND token<>$2", a.user.ID, digest(a.token())); err != nil {
				return err
			}
		}
		return audit(a.ctx, tx, a.user.Email, "user."+in.Action, a.user.ID)
	})
	return result, err
}

func (s *Server) members(a request) (any, error) {
	return readRows(a.ctx, s.db, `SELECT id,name,email,role,totp IS NOT NULL AS mfa,enabled,created_at,last_login FROM users ORDER BY created_at`)
}
func (s *Server) saveMember(a request) (any, error) {
	if s.cfg.Demo {
		return nil, invalid("demo_restricted")
	}
	var input struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Email    string `json:"email"`
		Role     string `json:"role"`
		Enabled  bool   `json:"enabled"`
		Password string `json:"password"`
	}
	if err := a.decode(&input); err != nil {
		return nil, err
	}
	if !validName(input.Name) || !permitted(input.Role, viewer) || input.ID == a.user.ID {
		return nil, invalid("invalid_member")
	}
	email, err := mailbox(strings.ToLower(input.Email))
	if err != nil {
		return nil, err
	}
	var hash []byte
	if input.ID == "" || input.Password != "" {
		hash, err = hashPassword(input.Password)
		if err != nil {
			return nil, err
		}
	}
	err = pgx.BeginFunc(a.ctx, s.db, func(tx pgx.Tx) error {
		if input.ID == "" {
			input.ID = id()
			if _, err := tx.Exec(a.ctx, "INSERT INTO users(id,name,email,role,password,enabled) VALUES($1,$2,$3,$4,$5,$6)", input.ID, input.Name, email, input.Role, hash, input.Enabled); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(a.ctx, "LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE"); err != nil {
				return err
			}
			tag, err := tx.Exec(a.ctx, "UPDATE users SET name=$2,email=$3,role=$4,enabled=$5,password=COALESCE($6,password) WHERE id=$1", input.ID, input.Name, email, input.Role, input.Enabled, hash)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return notFound()
			}
			var adminExists bool
			if err := tx.QueryRow(a.ctx, "SELECT EXISTS(SELECT FROM users WHERE role='admin' AND enabled)").Scan(&adminExists); err != nil {
				return err
			}
			if !adminExists {
				return conflict("invalid_member")
			}
			if _, err := tx.Exec(a.ctx, "DELETE FROM sessions WHERE user_id=$1", input.ID); err != nil {
				return err
			}
		}
		return audit(a.ctx, tx, a.user.Email, "member.save", input.ID)
	})
	return M{"id": input.ID}, err
}
func (s *Server) audits(a request) (any, error) {
	return readRows(a.ctx, s.db, "SELECT id,actor,action,target,created_at FROM audits ORDER BY id DESC LIMIT 200")
}
