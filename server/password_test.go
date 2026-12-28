package main

import (
	"golang.org/x/crypto/bcrypt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestPasswordAccounts(t *testing.T) {
	db, api := newTestAPI(t)
	body := map[string]string{"username": "Test_account", "password": "test-password-long", "confirmation": "test-password-long"}
	status, out := call(t, api, "POST", "/api/auth/password/register", "", body)
	if status != 200 {
		t.Fatal(status, out)
	}
	user := out["user"].(map[string]interface{})
	id := user["id"]
	token := out["token"].(string)
	if user["username"] != "test_account" || user["personalSpaceId"] == "" {
		t.Fatal("account state")
	}
	var hash []byte
	var noWechat bool
	db.QueryRow("SELECT password_hash FROM password_accounts WHERE username='test_account'").Scan(&hash)
	cost, e := bcrypt.Cost(hash)
	if e != nil || cost != 12 || string(hash) == body["password"] {
		t.Fatal("invalid storage")
	}
	db.QueryRow("SELECT openid IS NULL FROM users WHERE id=?", id).Scan(&noWechat)
	if !noWechat {
		t.Fatal("fake WeChat")
	}
	status, _ = call(t, api, "POST", "/api/auth/password/register", "", body)
	if status != 409 {
		t.Fatal(status)
	}
	status, out = call(t, api, "POST", "/api/auth/password/login", "", body)
	if status != 200 || out["user"].(map[string]interface{})["id"] != id {
		t.Fatal(status)
	}
	status, _ = call(t, api, "POST", "/api/auth/password/login", "", map[string]string{"username": "test_account", "password": "wrong-password-long"})
	if status != 401 {
		t.Fatal(status)
	}
	status, _ = call(t, api, "POST", "/api/auth/password/login", "", map[string]string{"username": "no_such_user", "password": "wrong-password-long"})
	if status != 401 {
		t.Fatal(status)
	}
	call(t, api, "POST", "/api/auth/logout", token, nil)
	status, _ = call(t, api, "GET", "/api/me", token, nil)
	if status != 401 {
		t.Fatal(status)
	}
	old, e := api.service.Login("old-wechat")
	if e != nil {
		t.Fatal(e)
	}
	db.Exec("INSERT INTO user_emails VALUES(?,?)", "old@example.invalid", old.User.ID)
	body["username"] = "old_bound"
	status, _ = call(t, api, "POST", "/api/auth/password/bind", "", body)
	if status != 401 {
		t.Fatal(status)
	}
	status, out = call(t, api, "POST", "/api/auth/password/bind", old.Token, body)
	if status != 200 || out["user"].(map[string]interface{})["id"] != old.User.ID {
		t.Fatal(status)
	}
	status, out = call(t, api, "POST", "/api/auth/password/login", "", body)
	if status != 200 || out["user"].(map[string]interface{})["personalSpaceId"] != old.User.PersonalSpaceID {
		t.Fatal(status)
	}
}
func TestPasswordValidationAtomicityAndLimits(t *testing.T) {
	db, api := newTestAPI(t)
	for _, password := range []string{"short", strings.Repeat("a", 73), strings.Repeat("字", 25)} {
		status, _ := call(t, api, "POST", "/api/auth/password/register", "", map[string]string{"username": "invalid_user", "password": password, "confirmation": password})
		if status != 400 {
			t.Fatal(status)
		}
	}
	s, _ := call(t, api, "POST", "/api/auth/password/register", "", map[string]string{"username": "mismatch", "password": "long-password-test", "confirmation": "different-password"})
	if s != 400 {
		t.Fatal(s)
	}
	var n int
	db.QueryRow("SELECT COUNT(*) FROM users").Scan(&n)
	if n != 0 {
		t.Fatal("partial account")
	}
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := httptest.NewRequest("POST", "/api/auth/password/register", strings.NewReader(`{"username":"race_user","password":"long-password-test","confirmation":"long-password-test"}`))
			r.RemoteAddr = "192.0.2.99:1"
			w := httptest.NewRecorder()
			api.ServeHTTP(w, r)
			codes <- w.Code
		}()
	}
	wg.Wait()
	close(codes)
	counts := map[int]int{}
	for code := range codes {
		counts[code]++
	}
	if counts[200] != 1 || counts[409] != 1 {
		t.Fatal(counts)
	}
	db.QueryRow("SELECT COUNT(*) FROM users").Scan(&n)
	if n != 1 {
		t.Fatal("duplicate user")
	}
	for i := 0; i < 9; i++ {
		s, _ = call(t, api, "POST", "/api/auth/password/login", "", map[string]string{"username": "limited_user", "password": "long-password-test"})
	}
	if s != 429 {
		t.Fatal("rate limit", s)
	}
}

func TestPasswordLoginDoesNotReuseNewAccountRules(t *testing.T) {
	_, api := newTestAPI(t)
	for _, input := range []map[string]string{
		{"username": "existing_user", "password": "short"},
		{"username": "123legacy", "password": "short"},
	} {
		status, out := call(t, api, "POST", "/api/auth/password/login", "", input)
		if status != 401 || out["code"] != "BAD_CREDENTIALS" {
			t.Fatal("Login incorrectly enforces registration format", status, out["code"])
		}
	}
	status, _ := call(t, api, "POST", "/api/auth/password/register", "", map[string]string{"username": "123legacy", "password": "short", "confirmation": "short"})
	if status != 400 {
		t.Fatal("Registration policy was weakened", status)
	}
	// An imported/existing identity may predate current registration formatting.
	legacy, e := api.service.Login("legacy-auth-identity")
	if e != nil {
		t.Fatal(e)
	}
	hash, e := bcrypt.GenerateFromPassword([]byte("short"), passwordCost)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = api.db.Exec("INSERT INTO password_accounts VALUES(?,?,?,?)", "123legacy", legacy.User.ID, hash, 1); e != nil {
		t.Fatal(e)
	}
	status, out := call(t, api, "POST", "/api/auth/password/login", "", map[string]string{"username": "123legacy", "password": "short"})
	if status != 200 || out["user"].(map[string]interface{})["id"] != legacy.User.ID {
		t.Fatal("Legacy login rejected", status)
	}
}
