package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

type CodeExchanger interface {
	ExchangeCode(context.Context, string) (string, error)
}
type API struct {
	mediaDir    string
	mediaMu     sync.Mutex
	service     *Service
	db          *sql.DB
	exchanger   CodeExchanger
	email       *EmailAuth
	loginLimit  *Limiter
	globalLimit *Limiter
}
type Limiter struct {
	db          *sql.DB
	mu          sync.Mutex
	lastCleanup time.Time
}

func (l *Limiter) Allow(key string, max int, window time.Duration) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now().UnixMilli()
	expires := now + window.Milliseconds()
	var count int
	err := l.db.QueryRow("INSERT INTO rate_limits(key,count,expires_at) VALUES(?,1,?) ON CONFLICT(key) DO UPDATE SET count=CASE WHEN rate_limits.expires_at<=? THEN 1 ELSE rate_limits.count+1 END,expires_at=CASE WHEN rate_limits.expires_at<=? THEN excluded.expires_at ELSE rate_limits.expires_at END RETURNING count", key, expires, now, now).Scan(&count)
	if err != nil {
		return false, err
	}
	if time.Since(l.lastCleanup) > time.Minute {
		_, _ = l.db.Exec("DELETE FROM rate_limits WHERE expires_at<=?", now)
		l.lastCleanup = time.Now()
	}
	return count <= max, nil
}
func NewAPI(db *sql.DB, exchanger CodeExchanger) *API {
	return &API{service: NewService(db), db: db, exchanger: exchanger, loginLimit: &Limiter{db: db}, globalLimit: &Limiter{db: db}}
}

var inviteCodePattern = regexp.MustCompile("^[a-f0-9]{32}$")

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("panic handling %s %s", r.Method, r.URL.Path)
			writeJSON(w, 500, map[string]interface{}{"ok": false, "code": "INTERNAL", "message": "服务暂时不可用，请稍后重试"})
		}
	}()
	if r.URL.Path == "/health" && r.Method == http.MethodGet {
		if err := a.db.PingContext(r.Context()); err != nil {
			writeJSON(w, 503, map[string]interface{}{"ok": false})
			return
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true})
		return
	}
	if r.URL.Path != "/api/auth/wechat" && r.URL.Path != "/health" && r.Method != http.MethodOptions {
		if ok, err := a.globalLimit.Allow("global:"+clientIP(r), 120, time.Minute); err != nil {
			writeError(w, err)
			return
		} else if !ok {
			writeError(w, apiError(429, "RATE_LIMITED", "请求过于频繁，请稍后重试"))
			return
		}
	}
	if r.URL.Path == "/api/auth/wechat" && r.Method == http.MethodPost {
		a.login(w, r)
		return
	}
	if a.password(w, r) {
		return
	}
	if r.Method == http.MethodPost && a.handleEmail(w, r) {
		return
	}
	if r.URL.Path == "/health" {
		writeError(w, apiError(405, "METHOD_NOT_ALLOWED", "请求方法不正确"))
		return
	}
	if a.modules(w, r) || a.preferences(w, r) || a.media(w, r) || a.couple(w, r) || a.overview(w, r) {
		return
	}
	if a.content(w, r) {
		return
	}
	if r.URL.Path == "/api/me" && r.Method == http.MethodGet {
		userID, _, ok := a.authenticate(w, r)
		if !ok {
			return
		}
		state, err := a.service.GetMe(userID)
		if err != nil {
			writeError(w, err)
			return
		}
		result := map[string]interface{}{"ok": true, "user": state.User, "invite": state.Invite}
		writeJSON(w, 200, result)
		return
	}
	if r.URL.Path == "/api/auth/logout" && r.Method == http.MethodPost {
		_, token, ok := a.authenticate(w, r)
		if !ok {
			return
		}
		if err := a.service.Logout(token); err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true})
		return
	}
	if r.URL.Path == "/api/invites" && r.Method == http.MethodPost {
		userID, _, ok := a.authenticate(w, r)
		if !ok {
			return
		}
		state, err := a.service.CreateInvite(userID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "user": state.User, "invite": state.Invite})
		return
	}
	if r.URL.Path == "/api/invites/current" && r.Method == http.MethodDelete {
		userID, _, ok := a.authenticate(w, r)
		if !ok {
			return
		}
		state, err := a.service.CancelInvite(userID)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "user": state.User, "invite": state.Invite})
		return
	}
	if r.URL.Path == "/api/invites/accept" && r.Method == http.MethodPost {
		userID, _, ok := a.authenticate(w, r)
		if !ok {
			return
		}
		var input struct {
			Code string `json:"code"`
		}
		if !decodeJSON(w, r, &input) {
			return
		}
		input.Code = strings.ToLower(strings.TrimSpace(input.Code))
		if !inviteCodePattern.MatchString(input.Code) {
			writeError(w, apiError(400, "BAD_REQUEST", "请求格式不正确"))
			return
		}
		state, err := a.service.AcceptInvite(userID, input.Code)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "user": state.User, "invite": state.Invite})
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeError(w, apiError(405, "METHOD_NOT_ALLOWED", "请求方法不正确"))
		return
	}
	writeError(w, apiError(404, "NOT_FOUND", "接口不存在"))
}
func (a *API) login(w http.ResponseWriter, r *http.Request) {
	if ok, err := a.loginLimit.Allow("login:"+clientIP(r), 10, time.Minute); err != nil {
		writeError(w, err)
		return
	} else if !ok {
		writeError(w, apiError(429, "RATE_LIMITED", "请求过于频繁，请稍后重试"))
		return
	}
	var input struct {
		Code string `json:"code"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	if len(input.Code) < 1 || len(input.Code) > 256 {
		writeError(w, apiError(400, "BAD_REQUEST", "请求格式不正确"))
		return
	}
	openid, err := a.exchanger.ExchangeCode(r.Context(), input.Code)
	if err != nil {
		writeError(w, err)
		return
	}
	result, err := a.service.Login(openid)
	if err != nil {
		writeError(w, err)
		return
	}
	writeLogin(w, result)
}

func writeLogin(w http.ResponseWriter, result LoginResult) {
	writeJSON(w, 200, map[string]interface{}{"ok": true, "user": result.User, "invite": result.Invite, "token": result.Token, "expiresAt": result.ExpiresAt})
}
func (a *API) authenticate(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		writeError(w, apiError(401, "UNAUTHENTICATED", "请先登录"))
		return "", "", false
	}
	token := strings.TrimPrefix(header, "Bearer ")
	userID, err := a.service.Authenticate(token)
	if err != nil {
		writeError(w, err)
		return "", "", false
	}
	return userID, token, true
}
func decodeJSON(w http.ResponseWriter, r *http.Request, target interface{}) bool {
	return decodeJSONLimit(w, r, target, 8192)
}
func decodeJSONLimit(w http.ResponseWriter, r *http.Request, target interface{}, limit int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, apiError(400, "BAD_REQUEST", "请求格式不正确"))
		return false
	}
	var extra interface{}
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		writeError(w, apiError(400, "BAD_REQUEST", "请求格式不正确"))
		return false
	}
	return true
}
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}
func writeJSON(w http.ResponseWriter, status int, value interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func writeError(w http.ResponseWriter, err error) {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		writeJSON(w, apiErr.Status, map[string]interface{}{"ok": false, "code": apiErr.Code, "message": apiErr.Message})
		return
	}
	log.Printf("api internal failure: %T", err)
	writeJSON(w, 500, map[string]interface{}{"ok": false, "code": "INTERNAL", "message": "服务暂时不可用，请稍后重试"})
}
