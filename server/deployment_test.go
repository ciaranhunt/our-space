package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// Opt-in deployment rehearsal: a consistent backup is copied, never mutated in place.
func TestDeploymentBackupHTTPIntegration(t *testing.T) {
	source := os.Getenv("OURSPACE_DEPLOYMENT_BACKUP")
	if source == "" {
		t.Skip("set OURSPACE_DEPLOYMENT_BACKUP to a consistent SQLite backup")
	}
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "migration-copy.sqlite")
	if err = os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	db, err := openDatabase(file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	api := NewAPI(db, fakeWechat{})
	sender := make(captureEmail, 4)
	api.email = newEmailAuth(api.service, "isolated-test-secret", sender)
	server := httptest.NewServer(api)
	defer server.Close()
	request := func(method, path, token string, body interface{}) (int, map[string]interface{}) {
		var reader io.Reader
		if body != nil {
			data, _ := json.Marshal(body)
			reader = bytes.NewReader(data)
		}
		req, _ := http.NewRequest(method, server.URL+path, reader)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		response, e := server.Client().Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer response.Body.Close()
		out := map[string]interface{}{}
		json.NewDecoder(response.Body).Decode(&out)
		return response.StatusCode, out
	}
	tokens := []string{}
	for _, code := range []string{"deployment-test-a", "deployment-test-b", "deployment-test-outsider"} {
		status, out := request("POST", "/api/auth/wechat", "", map[string]string{"code": code})
		if status != 200 {
			t.Fatal(status, out)
		}
		tokens = append(tokens, out["token"].(string))
	}

	status, _ := request("POST", "/api/auth/email/register/request", "", map[string]string{"email": "deployment-new@example.invalid"})
	if status != 202 {
		t.Fatal(status)
	}
	newCode := sender.receive(t, "deployment-new@example.invalid", "register")
	status, newAccount := request("POST", "/api/auth/email/register", "", map[string]string{"email": "deployment-new@example.invalid", "code": newCode})
	if status != 200 {
		t.Fatal(status)
	}
	status, newMe := request("GET", "/api/me", newAccount["token"].(string), nil)
	if status != 200 || newMe["user"].(map[string]interface{})["personalSpaceId"] == "" {
		t.Fatal("registration personal space")
	}
	status, _ = request("POST", "/api/auth/email/bind/request", tokens[0], map[string]string{"email": "deployment-test@example.invalid"})
	if status != 202 {
		t.Fatal(status)
	}
	codeMail := sender.receive(t, "deployment-test@example.invalid", "bind")
	status, _ = request("POST", "/api/auth/email/bind", tokens[0], map[string]string{"email": "deployment-test@example.invalid", "code": codeMail})
	if status != 200 {
		t.Fatal(status)
	}
	status, _ = request("POST", "/api/auth/email/login/request", "", map[string]string{"email": "deployment-test@example.invalid"})
	if status != 202 {
		t.Fatal(status)
	}
	loginCode := sender.receive(t, "deployment-test@example.invalid", "login")
	status, emailLogin := request("POST", "/api/auth/email/login", "", map[string]string{"email": "deployment-test@example.invalid", "code": loginCode})
	if status != 200 {
		t.Fatal(status)
	}
	status, original := request("GET", "/api/me", tokens[0], nil)
	if status != 200 || emailLogin["user"].(map[string]interface{})["id"] != original["user"].(map[string]interface{})["id"] {
		t.Fatal("email identity mismatch")
	}

	status, _ = request("GET", "/api/me", "invalid", nil)
	if status != 401 {
		t.Fatal(status)
	}
	_, out := request("POST", "/api/invites", tokens[0], nil)
	code := out["invite"].(map[string]interface{})["code"]
	status, out = request("POST", "/api/invites/accept", tokens[1], map[string]interface{}{"code": code})
	if status != 200 {
		t.Fatal(status, out)
	}
	for _, kind := range []string{"records", "todos", "notes"} {
		path := "/api/content/" + kind
		status, out = request("POST", path, tokens[0], map[string]interface{}{"text": "deployment-test-private"})
		if status != 200 {
			t.Fatal(status, out)
		}
		item := out["item"].(map[string]interface{})
		id := json.Number("")
		raw, _ := json.Marshal(item["id"])
		id = json.Number(string(raw))
		target := path + "/" + id.String()
		status, out = request("GET", path, tokens[1], nil)
		if status != 200 {
			t.Fatal(status, out)
		}
		want := 0
		if kind == "records" {
			want = 1
		}
		if len(out["items"].([]interface{})) != want {
			t.Fatal("isolation")
		}
		status, _ = request("PUT", target, tokens[1], map[string]interface{}{"text": "forbidden", "version": 1})
		if status != 403 && status != 404 {
			t.Fatal(status)
		}
		status, _ = request("DELETE", target, tokens[2], map[string]int{"version": 1})
		if status != 403 && status != 404 {
			t.Fatal(status)
		}
		status, out = request("PUT", target, tokens[0], map[string]interface{}{"text": "deployment-test-updated", "done": kind == "todos", "version": 1})
		if status != 200 {
			t.Fatal(status, out)
		}
		status, _ = request("PUT", target, tokens[0], map[string]interface{}{"text": "stale", "version": 1})
		if status != 409 {
			t.Fatal(status)
		}
		status, _ = request("DELETE", target, tokens[0], map[string]int{"version": 2})
		if status != 200 {
			t.Fatal(status)
		}
	}
	status, _ = request("POST", "/api/auth/logout", tokens[0], nil)
	if status != 200 {
		t.Fatal(status)
	}
	status, _ = request("GET", "/api/me", tokens[0], nil)
	if status != 401 {
		t.Fatal(status)
	}
	var version int
	db.QueryRow("PRAGMA user_version").Scan(&version)
	if version != 9 {
		t.Fatal(version)
	}
	t.Log("Actual backup copy migrated to v9; real loopback HTTP used with fake WeChat exchanger only, not production authentication")
}
