package main

import (
	"context"
	"sync"
	"testing"
)

func TestEmailRegistrationIdentityAndPurposeIsolation(t *testing.T) {
	db, api := newTestAPI(t)
	sender := make(captureEmail, 10)
	api.email = newEmailAuth(api.service, "registration-test-secret", sender)
	email := "new@example.invalid"
	status, out := call(t, api, "POST", "/api/auth/email/register/request", "", map[string]string{"email": email})
	if status != 202 {
		t.Fatal(status, out)
	}
	code := sender.receive(t, email, "register")
	status, _ = call(t, api, "POST", "/api/auth/email/login", "", map[string]string{"email": email, "code": code})
	if status != 401 {
		t.Fatal("purpose isolation", status)
	}
	status, out = call(t, api, "POST", "/api/auth/email/register", "", map[string]string{"email": email, "code": code})
	if status != 200 {
		t.Fatal(status, out)
	}
	user := out["user"].(map[string]interface{})
	id := user["id"].(string)
	tok := out["token"].(string)
	var null bool
	db.QueryRow("SELECT openid IS NULL FROM users WHERE id=?", id).Scan(&null)
	if !null {
		t.Fatal("fabricated WeChat identity")
	}
	status, _ = call(t, api, "POST", "/api/auth/email/register", "", map[string]string{"email": email, "code": code})
	if status != 401 {
		t.Fatal("replay", status)
	}
	status, _ = call(t, api, "GET", "/api/me", tok, nil)
	if status != 200 {
		t.Fatal(status)
	}
	status, _ = call(t, api, "POST", "/api/auth/email/login/request", "", map[string]string{"email": email})
	if status != 202 {
		t.Fatal(status)
	}
	loginCode := sender.receive(t, email, "login")
	status, out = call(t, api, "POST", "/api/auth/email/login", "", map[string]string{"email": email, "code": loginCode})
	if status != 200 || out["user"].(map[string]interface{})["id"] != id {
		t.Fatal("login identity", status)
	}
	// Registering an existing verified mailbox signs into exactly its existing account.
	c := emailChallenge{email: email, purpose: "register"}
	if e := api.email.requestCode(context.Background(), c); e != nil {
		t.Fatal(e)
	}
	code = sender.receive(t, email, "register")
	result, e := api.email.login(context.Background(), c, code)
	if e != nil || result.User.ID != id {
		t.Fatal("duplicate signup", e)
	}
	var count int
	db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
	if count != 1 {
		t.Fatal(count)
	}
	// Existing WeChat-bound mailbox retains its original ID, space and WeChat identity.
	old, e := api.service.Login("real-test-wechat-identity")
	if e != nil {
		t.Fatal(e)
	}
	db.Exec("INSERT INTO user_emails(email,user_id) VALUES(?,?)", "old@example.invalid", old.User.ID)
	c.email = "old@example.invalid"
	api.email.requestCode(context.Background(), c)
	code = sender.receive(t, c.email, "register")
	result, e = api.email.login(context.Background(), c, code)
	if e != nil || result.User.ID != old.User.ID || result.User.PersonalSpaceID != old.User.PersonalSpaceID {
		t.Fatal("old account changed", e)
	}
	oldAgain, e := api.service.Login("real-test-wechat-identity")
	if e != nil || oldAgain.User.ID != old.User.ID {
		t.Fatal(e)
	}
}
func TestRegistrationAtomicConsumptionAndAttemptLimit(t *testing.T) {
	_, api := newTestAPI(t)
	sender := make(captureEmail, 4)
	api.email = newEmailAuth(api.service, "test-secret", sender)
	c := emailChallenge{email: "atomic@example.invalid", purpose: "register"}
	api.email.requestCode(context.Background(), c)
	code := sender.receive(t, c.email, c.purpose)
	var wg sync.WaitGroup
	results := make(chan bool, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := api.email.login(context.Background(), c, code); results <- e == nil }()
	}
	wg.Wait()
	close(results)
	success := 0
	for ok := range results {
		if ok {
			success++
		}
	}
	if success != 1 {
		t.Fatal(success)
	}
	c.email = "attempt@example.invalid"
	api.email.requestCode(context.Background(), c)
	code = sender.receive(t, c.email, c.purpose)
	wrong := "000000"
	if code == wrong {
		wrong = "999999"
	}
	for i := 0; i < 5; i++ {
		if _, e := api.email.login(context.Background(), c, wrong); e == nil {
			t.Fatal("wrong accepted")
		}
	}
	if _, e := api.email.login(context.Background(), c, code); e == nil {
		t.Fatal("attempt limit bypass")
	}
	api.email.requestCode(context.Background(), c)
	code = sender.receive(t, c.email, c.purpose)
	api.service.db.Exec("UPDATE email_codes SET expires_at=0 WHERE email=?", c.email)
	if _, e := api.email.login(context.Background(), c, code); e == nil {
		t.Fatal("expired accepted")
	}
}
