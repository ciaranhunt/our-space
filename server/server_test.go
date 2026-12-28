package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeWechat struct{}

func (fakeWechat) ExchangeCode(_ context.Context, code string) (string, error) {
	if code == "bad" {
		return "", apiError(401, "WECHAT_CODE_INVALID", "微信登录凭证已失效")
	}
	return "openid-" + code, nil
}
func testDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := openDatabase(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}
func newTestAPI(t *testing.T) (*sql.DB, *API) { db := testDB(t); return db, NewAPI(db, fakeWechat{}) }
func call(t *testing.T, h http.Handler, method, path, token string, body interface{}) (int, map[string]interface{}) {
	t.Helper()
	var in io.Reader
	if body != nil {
		b, e := json.Marshal(body)
		if e != nil {
			t.Fatal(e)
		}
		in = strings.NewReader(string(b))
	}
	r := httptest.NewRequest(method, path, in)
	r.RemoteAddr = "192.0.2.10:1234"
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	out := map[string]interface{}{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}
func login(t *testing.T, h http.Handler, code string) map[string]interface{} {
	t.Helper()
	status, out := call(t, h, http.MethodPost, "/api/auth/wechat", "", map[string]interface{}{"code": code})
	if status != 200 {
		t.Fatalf("login %d %v", status, out)
	}
	return out
}
func token(t *testing.T, h http.Handler, code string) string {
	return login(t, h, code)["token"].(string)
}

func TestLoginCreatesPersonalSpaceAndOnlyStoresTokenHash(t *testing.T) {
	db, api := newTestAPI(t)
	a := login(t, api, "a")
	b := login(t, api, "a")
	ua := a["user"].(map[string]interface{})
	ub := b["user"].(map[string]interface{})
	if ua["id"] != ub["id"] {
		t.Fatal("duplicate user")
	}
	if a["token"] == b["token"] {
		t.Fatal("token reused")
	}
	var users, spaces int
	_ = db.QueryRow("SELECT count(*) FROM users").Scan(&users)
	_ = db.QueryRow("SELECT count(*) FROM spaces").Scan(&spaces)
	if users != 1 || spaces != 1 {
		t.Fatalf("users=%d spaces=%d", users, spaces)
	}
	var saved string
	_ = db.QueryRow("SELECT token_hash FROM sessions LIMIT 1").Scan(&saved)
	if saved == a["token"] {
		t.Fatal("plain token stored")
	}
}
func TestPairingIsAtomicTwoMemberAndSingleUse(t *testing.T) {
	db, api := newTestAPI(t)
	a, b, c := token(t, api, "a"), token(t, api, "b"), token(t, api, "c")
	_, out := call(t, api, http.MethodPost, "/api/invites", a, nil)
	code := out["invite"].(map[string]interface{})["code"].(string)
	if len(code) != 32 {
		t.Fatal(code)
	}
	if status, _ := call(t, api, http.MethodPost, "/api/invites/accept", a, map[string]string{"code": code}); status != 409 {
		t.Fatal("self invite accepted")
	}
	status, accepted := call(t, api, http.MethodPost, "/api/invites/accept", b, map[string]string{"code": code})
	if status != 200 {
		t.Fatalf("accept: %d %v", status, accepted)
	}
	if accepted["user"].(map[string]interface{})["couple"].(map[string]interface{})["memberCount"] != float64(2) {
		t.Fatal(accepted)
	}
	status, again := call(t, api, http.MethodPost, "/api/invites/accept", c, map[string]string{"code": code})
	if status != 409 || again["code"] != "INVALID_INVITE" {
		t.Fatalf("reused invite %d %v", status, again)
	}
	_, paired := call(t, api, http.MethodPost, "/api/invites", a, nil)
	if paired["code"] != "ALREADY_PAIRED" {
		t.Fatal(paired)
	}
	var count int
	_ = db.QueryRow("SELECT count(*) FROM space_members WHERE type='couple'").Scan(&count)
	if count != 2 {
		t.Fatal(count)
	}
}
func TestInviteCooldownCancelReplacementAndExpiry(t *testing.T) {
	_, api := newTestAPI(t)
	now := time.Now()
	api.service.now = func() time.Time { return now }
	a, b := token(t, api, "a"), token(t, api, "b")
	_, one := call(t, api, http.MethodPost, "/api/invites", a, nil)
	code1 := one["invite"].(map[string]interface{})["code"].(string)
	status, out := call(t, api, http.MethodPost, "/api/invites", a, nil)
	if status != 429 || out["code"] != "INVITE_RATE_LIMITED" {
		t.Fatal(status, out)
	}
	now = now.Add(30 * time.Second)
	_, two := call(t, api, http.MethodPost, "/api/invites", a, nil)
	code2 := two["invite"].(map[string]interface{})["code"].(string)
	if code1 == code2 {
		t.Fatal("code unchanged")
	}
	status, _ = call(t, api, http.MethodPost, "/api/invites/accept", b, map[string]string{"code": code1})
	if status != 409 {
		t.Fatal(status)
	}
	_, _ = call(t, api, http.MethodDelete, "/api/invites/current", a, nil)
	status, _ = call(t, api, http.MethodPost, "/api/invites/accept", b, map[string]string{"code": code2})
	if status != 409 {
		t.Fatal(status)
	}
	now = now.Add(30 * time.Second)
	_, three := call(t, api, http.MethodPost, "/api/invites", a, nil)
	now = now.Add(inviteTTL)
	status, _ = call(t, api, http.MethodPost, "/api/invites/accept", b, map[string]string{"code": three["invite"].(map[string]interface{})["code"].(string)})
	if status != 409 {
		t.Fatal(status)
	}
}
func TestAuthValidationLogoutAndHeaders(t *testing.T) {
	_, api := newTestAPI(t)
	if status, _ := call(t, api, http.MethodGet, "/api/me", "", nil); status != 401 {
		t.Fatal(status)
	}
	a := login(t, api, "a")
	tok := a["token"].(string)
	r := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	r.Header.Set("Authorization", "Bearer "+tok)
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(w.Code, w.Header())
	}
	status, _ := call(t, api, http.MethodPost, "/api/auth/logout", tok, nil)
	if status != 200 {
		t.Fatal(status)
	}
	status, _ = call(t, api, http.MethodGet, "/api/me", tok, nil)
	if status != 401 {
		t.Fatal(status)
	}
	status, _ = call(t, api, http.MethodPost, "/api/auth/wechat", "", map[string]interface{}{"code": 123})
	if status != 400 {
		t.Fatal(status)
	}
	status, _ = call(t, api, http.MethodPost, "/api/auth/wechat", "", map[string]interface{}{"code": "a", "openid": "forged"})
	if status != 400 {
		t.Fatal(status)
	}
}
func TestTransactionFailureRollsBack(t *testing.T) {
	db, api := newTestAPI(t)
	a, b := token(t, api, "a"), token(t, api, "b")
	_, out := call(t, api, http.MethodPost, "/api/invites", a, nil)
	code := out["invite"].(map[string]interface{})["code"].(string)
	_, err := db.Exec("CREATE TRIGGER fail_second BEFORE INSERT ON space_members WHEN NEW.type='couple' AND NEW.position=2 BEGIN SELECT RAISE(ABORT,'test'); END")
	if err != nil {
		t.Fatal(err)
	}
	status, _ := call(t, api, http.MethodPost, "/api/invites/accept", b, map[string]string{"code": code})
	if status != 500 {
		t.Fatal(status)
	}
	var count int
	var state string
	_ = db.QueryRow("SELECT count(*) FROM spaces WHERE type='couple'").Scan(&count)
	_ = db.QueryRow("SELECT status FROM invites WHERE code=?", code).Scan(&state)
	if count != 0 || state != "pending" {
		t.Fatalf("rollback failed: %d %s", count, state)
	}
}
func TestConcurrentConnectionsCannotConsumeSameInvite(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "data.sqlite")
	aDB, err := openDatabase(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer aDB.Close()
	bDB, err := openDatabase(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer bDB.Close()
	aSvc, bSvc := NewService(aDB), NewService(bDB)
	a, _ := aSvc.Login("a")
	b, _ := aSvc.Login("b")
	c, _ := aSvc.Login("c")
	invite, _ := aSvc.CreateInvite(a.User.ID)
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, job := range []struct {
		s  *Service
		id string
	}{{aSvc, b.User.ID}, {bSvc, c.User.ID}} {
		wg.Add(1)
		go func(s *Service, id string) {
			defer wg.Done()
			<-start
			_, e := s.AcceptInvite(id, invite.Invite.Code)
			results <- e
		}(job.s, job.id)
	}
	close(start)
	wg.Wait()
	close(results)
	ok, invalid := 0, 0
	for e := range results {
		if e == nil {
			ok++
		} else {
			var ae *APIError
			if errors.As(e, &ae) && ae.Code == "INVALID_INVITE" {
				invalid++
			} else {
				t.Fatal(e)
			}
		}
	}
	if ok != 1 || invalid != 1 {
		t.Fatalf("ok=%d invalid=%d", ok, invalid)
	}
}
func TestRestartPersistenceAndMigration(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "data.sqlite")
	db, err := openDatabase(filename)
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(db)
	a, _ := svc.Login("a")
	b, _ := svc.Login("b")
	invite, _ := svc.CreateInvite(a.User.ID)
	_, err = svc.AcceptInvite(b.User.ID, invite.Invite.Code)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = db.Exec("DROP TABLE rate_limits; DROP TABLE email_codes; DROP TABLE user_emails; PRAGMA user_version=1")
	_ = db.Close()
	db, err = openDatabase(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	restored := NewService(db)
	id, err := restored.Authenticate(a.Token)
	if err != nil {
		t.Fatal(err)
	}
	state, err := restored.GetMe(id)
	if err != nil || !state.User.Couple.IsPaired {
		t.Fatal(state, err)
	}
	var table string
	if err = db.QueryRow("SELECT name FROM sqlite_master WHERE name='rate_limits'").Scan(&table); err != nil {
		t.Fatal(err)
	}
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestWeChatExchangeAndConfig(t *testing.T) {
	var target *url.URL
	wechat := &Wechat{AppID: "id", AppSecret: "secret", Client: &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		target = r.URL
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("{\"openid\":\"wx-id\",\"session_key\":\"private\"}"))}, nil
	})}}
	id, err := wechat.ExchangeCode(context.Background(), "temporary")
	if err != nil || id != "wx-id" || target.Host != "api.weixin.qq.com" || target.Query().Get("secret") != "secret" {
		t.Fatal(id, err, target)
	}
	_ = os.Unsetenv("WECHAT_APP_ID")
	_ = os.Unsetenv("WECHAT_APP_SECRET")
	if _, err = loadConfig(); err == nil {
		t.Fatal("missing config accepted")
	}
}
func TestHealthLimiterAndWechatRateLimit(t *testing.T) {
	db, api := newTestAPI(t)
	status, _ := call(t, api, http.MethodGet, "/health", "", nil)
	if status != 200 {
		t.Fatal(status)
	}
	limiter := &Limiter{db: db}
	ok, err := limiter.Allow("ip", 1, time.Minute)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	ok, err = limiter.Allow("ip", 1, time.Minute)
	if err != nil || ok {
		t.Fatal(ok, err)
	}
	_, e := api.exchanger.ExchangeCode(context.Background(), "bad")
	var ae *APIError
	if !errors.As(e, &ae) || ae.Status != 401 {
		t.Fatal(e)
	}
}
