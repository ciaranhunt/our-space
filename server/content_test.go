package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestContentPrivacyAuthorsAndConflicts(t *testing.T) {
	_, api := newTestAPI(t)
	a := login(t, api, "a")
	b := login(t, api, "b")
	c := login(t, api, "c")
	at := a["token"].(string)
	bt := b["token"].(string)
	ct := c["token"].(string)
	status, _ := call(t, api, "GET", "/api/content/notes", "", nil)
	if status != 401 {
		t.Fatal(status)
	}
	status, _ = call(t, api, "POST", "/api/content/records", at, map[string]interface{}{"text": "hello"})
	if status != 403 {
		t.Fatal(status)
	}
	_, inv := call(t, api, "POST", "/api/invites", at, nil)
	invite := inv["invite"].(map[string]interface{})["code"]
	status, _ = call(t, api, "POST", "/api/invites/accept", bt, map[string]interface{}{"code": invite})
	if status != 200 {
		t.Fatal(status)
	}
	for _, kind := range []string{"notes", "todos", "records"} {
		path := "/api/content/" + kind
		status, out := call(t, api, "POST", path, at, map[string]interface{}{"text": "  第一条  "})
		if status != 200 {
			t.Fatal(status, out)
		}
		item := out["item"].(map[string]interface{})
		id := int(item["id"].(float64))
		target := fmt.Sprintf("%s/%d", path, id)
		status, out = call(t, api, "GET", path, bt, nil)
		if status != 200 {
			t.Fatal(status, out)
		}
		count := len(out["items"].([]interface{}))
		if (kind == "records" && count != 1) || (kind != "records" && count != 0) {
			t.Fatal("privacy", kind, out)
		}
		status, _ = call(t, api, "PUT", target, bt, map[string]interface{}{"text": "stolen", "version": 1})
		want := 404
		if kind == "records" {
			want = 403
		}
		if status != want {
			t.Fatal(status, want)
		}
		status, _ = call(t, api, "DELETE", target, ct, map[string]interface{}{"version": 1})
		if status != 404 && status != 403 {
			t.Fatal(status)
		}
		status, out = call(t, api, "PUT", target, at, map[string]interface{}{"text": "更新", "done": kind == "todos", "version": 1})
		if status != 200 {
			t.Fatal(status, out)
		}
		status, _ = call(t, api, "DELETE", target, at, map[string]interface{}{"version": 1})
		if status != 409 {
			t.Fatal("stale deletion", status)
		}
		status, _ = call(t, api, "PUT", target, at, map[string]interface{}{"text": "过时", "version": 1})
		if status != 409 {
			t.Fatal(status)
		}
		status, _ = call(t, api, "DELETE", target, at, map[string]interface{}{"version": 2})
		if status != 200 {
			t.Fatal(status)
		}
	}
}
func TestContentValidationPaginationAndConcurrentUpdate(t *testing.T) {
	db, api := newTestAPI(t)
	a := login(t, api, "a")
	tok := a["token"].(string)
	user := a["user"].(map[string]interface{})
	space := user["personalSpaceId"].(string)
	for _, text := range []string{" ", strings.Repeat("字", 201)} {
		s, _ := call(t, api, "POST", "/api/content/todos", tok, map[string]interface{}{"text": text})
		if s != 400 {
			t.Fatal(s)
		}
	}
	s, out := call(t, api, "POST", "/api/content/notes", tok, map[string]interface{}{"text": strings.Repeat("字", 5000)})
	if s != 200 {
		t.Fatal(s, out)
	}
	id := int(out["item"].(map[string]interface{})["id"].(float64))
	var wg sync.WaitGroup
	statuses := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := httptest.NewRequest("PUT", fmt.Sprintf("/api/content/notes/%d", id), strings.NewReader(`{"text":"changed","version":1}`))
			r.Header.Set("Authorization", "Bearer "+tok)
			r.RemoteAddr = "198.51.100.1:1000"
			w := httptest.NewRecorder()
			api.ServeHTTP(w, r)
			statuses <- w.Code
		}()
	}
	wg.Wait()
	close(statuses)
	seen := map[int]int{}
	for s := range statuses {
		seen[s]++
	}
	if seen[200] != 1 || seen[409] != 1 {
		t.Fatal(seen)
	}
	for i := 0; i < 55; i++ {
		_, e := db.Exec("INSERT INTO content(space_id,kind,author_id,text,done,version,created_at,updated_at) VALUES(?,'todos',?,'x',0,1,1,1)", space, user["id"])
		if e != nil {
			t.Fatal(e)
		}
	}
	s, out = call(t, api, "GET", "/api/content/todos", tok, nil)
	if s != 200 || len(out["items"].([]interface{})) != 50 {
		t.Fatal(s, out)
	}
	before := int(out["nextBefore"].(float64))
	_, out = call(t, api, "GET", fmt.Sprintf("/api/content/todos?before=%d", before), tok, nil)
	if len(out["items"].([]interface{})) != 5 || out["nextBefore"] != nil {
		t.Fatal(out)
	}
}
func TestContentMigrationPreservesIdentityAndData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.sqlite")
	db, e := openDatabase(path)
	if e != nil {
		t.Fatal(e)
	}
	svc := NewService(db)
	a, e := svc.Login("original")
	if e != nil {
		t.Fatal(e)
	}
	_, e = db.Exec("DROP TABLE content; PRAGMA user_version=3;")
	if e != nil {
		t.Fatal(e)
	}
	db.Close()
	db, e = openDatabase(path)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	id, e := NewService(db).Authenticate(a.Token)
	if e != nil || id != a.User.ID {
		t.Fatal("identity changed", e)
	}
	api := NewAPI(db, fakeWechat{})
	status, out := call(t, api, "POST", "/api/content/notes", a.Token, map[string]interface{}{"text": "persist"})
	if status != 200 {
		t.Fatal(status, out)
	}
	var version int
	db.QueryRow("PRAGMA user_version").Scan(&version)
	if version != 9 {
		t.Fatal(version)
	}
	var raw []byte
	raw, _ = json.Marshal(out)
	if !strings.Contains(string(raw), "persist") {
		t.Fatal(string(raw))
	}
	if e = migrate(db); e != nil {
		t.Fatal(e)
	}
	_, out = call(t, api, "GET", "/api/content/notes", a.Token, nil)
	if len(out["items"].([]interface{})) != 1 {
		t.Fatal(out)
	}
}
