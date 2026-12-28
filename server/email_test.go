package main

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
	"time"
)

type sentCode struct{ email, purpose, code string }
type captureEmail chan sentCode

func (c captureEmail) SendCode(_ context.Context, email, purpose, code string) error {
	c <- sentCode{email, purpose, code}
	return nil
}

func (c captureEmail) receive(t *testing.T, email, purpose string) string {
	t.Helper()
	select {
	case got := <-c:
		if got.email != email || got.purpose != purpose || !emailCodePattern.MatchString(got.code) {
			t.Fatal("unexpected verification email")
		}
		return got.code
	case <-time.After(2 * time.Second):
		t.Fatal("verification email was not sent")
		return ""
	}
}

func TestEmailBindingAndLoginPreserveMigratedAccount(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "our-space.sqlite")
	db, err := openDatabase(filename)
	if err != nil {
		t.Fatal(err)
	}
	api := NewAPI(db, fakeWechat{})
	first := login(t, api, "existing-account")
	firstToken := first["token"].(string)
	partnerToken := token(t, api, "partner")
	status, out := call(t, api, http.MethodPost, "/api/invites", firstToken, nil)
	if status != 200 {
		t.Fatalf("create invite: %d %v", status, out)
	}
	invite := out["invite"].(map[string]interface{})["code"].(string)
	if status, out := call(t, api, http.MethodPost, "/api/invites/accept", partnerToken, map[string]string{"code": invite}); status != 200 {
		t.Fatalf("accept invite: %d %v", status, out)
	}
	_, original := call(t, api, http.MethodGet, "/api/me", firstToken, nil)
	if _, err := db.Exec("DROP TABLE email_codes; DROP TABLE user_emails; PRAGMA user_version=2"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = openDatabase(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	api = NewAPI(db, fakeWechat{})
	sender := make(captureEmail, 4)
	api.email = newEmailAuth(api.service, "test secret", sender)
	const email = "first@example.com"
	if status, _ := call(t, api, http.MethodPost, "/api/auth/email/bind/request", "", map[string]string{"email": email}); status != 401 {
		t.Fatalf("anonymous bind request: %d", status)
	}
	if status, out := call(t, api, http.MethodPost, "/api/auth/email/bind/request", firstToken, map[string]string{"email": " FIRST@example.com "}); status != 202 {
		t.Fatalf("bind request: %d %v", status, out)
	}
	proof := map[string]string{"email": email, "code": sender.receive(t, email, "bind")}
	if status, _ := call(t, api, http.MethodPost, "/api/auth/email/login", "", proof); status != 401 {
		t.Fatalf("bind code used to log in: %d", status)
	}
	if status, _ := call(t, api, http.MethodPost, "/api/auth/email/bind", partnerToken, proof); status != 401 {
		t.Fatalf("bind code used by a different account: %d", status)
	}
	if status, out := call(t, api, http.MethodPost, "/api/auth/email/bind", firstToken, proof); status != 200 {
		t.Fatalf("bind: %d %v", status, out)
	}
	if status, _ := call(t, api, http.MethodPost, "/api/auth/email/bind", firstToken, proof); status != 401 {
		t.Fatalf("bind code replay: %d", status)
	}
	if status, out := call(t, api, http.MethodPost, "/api/auth/email/login/request", "", map[string]string{"email": email}); status != 202 {
		t.Fatalf("request login: %d %v", status, out)
	}
	proof["code"] = sender.receive(t, email, "login")
	status, out = call(t, api, http.MethodPost, "/api/auth/email/login", "", proof)
	if status != 200 || out["token"] == firstToken {
		t.Fatalf("email login: %d %v", status, out)
	}
	user := out["user"].(map[string]interface{})
	previous := original["user"].(map[string]interface{})
	if user["id"] != previous["id"] || user["personalSpaceId"] != previous["personalSpaceId"] ||
		user["couple"].(map[string]interface{})["spaceId"] != previous["couple"].(map[string]interface{})["spaceId"] || user["email"] != email {
		t.Fatal("email login changed account or space")
	}
	if status, _ := call(t, api, http.MethodPost, "/api/auth/email/login", "", proof); status != 401 {
		t.Fatalf("login code replay: %d", status)
	}
	wechat := login(t, api, "existing-account")
	if wechat["user"].(map[string]interface{})["id"] != user["id"] {
		t.Fatal("WeChat login changed after binding")
	}
}

func TestEmailCodeAttemptsExpiryAndBindingConflict(t *testing.T) {
	_, api := newTestAPI(t)
	userToken := token(t, api, "email-owner")
	otherToken := token(t, api, "other")
	sender := make(captureEmail, 4)
	api.email = newEmailAuth(api.service, "test secret", sender)
	now := time.Now()
	api.service.now = func() time.Time { return now }
	request := func(token, email string) string {
		t.Helper()
		status, out := call(t, api, http.MethodPost, "/api/auth/email/bind/request", token, map[string]string{"email": email})
		if status != 202 {
			t.Fatalf("bind request: %d %v", status, out)
		}
		return sender.receive(t, email, "bind")
	}
	bind := func(token, email, code string, want int) {
		t.Helper()
		if status, out := call(t, api, http.MethodPost, "/api/auth/email/bind", token, map[string]string{"email": email, "code": code}); status != want {
			t.Fatalf("bind: got %d, want %d (%v)", status, want, out)
		}
	}

	const email = "shared@example.com"
	code := request(userToken, email)
	if status, _ := call(t, api, http.MethodPost, "/api/auth/email/bind/request", userToken, map[string]string{"email": email}); status != 429 {
		t.Fatalf("resend during cooldown: %d", status)
	}
	wrong := "000000"
	if code == wrong {
		wrong = "000001"
	}
	for i := 0; i < emailCodeAttempts; i++ {
		bind(userToken, email, wrong, 401)
	}
	bind(userToken, email, code, 401)

	const expired = "expired@example.com"
	expiredCode := request(userToken, expired)
	now = now.Add(emailCodeTTL)
	bind(userToken, expired, expiredCode, 401)

	const alreadyBound = "bound@example.com"
	bind(userToken, alreadyBound, request(userToken, alreadyBound), 200)
	// Insert another challenge through the service to test ownership independently of the send cooldown.
	challenge := emailChallenge{email: alreadyBound, purpose: "bind"}
	challenge.requester, _ = api.service.Authenticate(otherToken)
	if err := api.email.requestCode(context.Background(), challenge); err != nil {
		t.Fatal(err)
	}
	bind(otherToken, alreadyBound, sender.receive(t, alreadyBound, "bind"), 409)
	bind(userToken, "different@example.com", request(userToken, "different@example.com"), 409)
}
