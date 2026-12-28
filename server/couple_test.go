package main

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCoupleToolsPermissionsDatesAndDailyUniqueness(t *testing.T) {
	_, api := newTestAPI(t)
	a := token(t, api, "a")
	b := token(t, api, "b")
	c := token(t, api, "c")
	d := token(t, api, "d")
	pair := func(x, y string) {
		_, out := call(t, api, "POST", "/api/invites", x, nil)
		s, out := call(t, api, "POST", "/api/invites/accept", y, map[string]interface{}{"code": out["invite"].(map[string]interface{})["code"]})
		if s != 200 {
			t.Fatal(s, out)
		}
	}
	pair(a, b)
	pair(c, d)
	fixed := time.Date(2026, 12, 31, 15, 59, 0, 0, time.UTC)
	api.service.now = func() time.Time { return fixed }
	day := civilToday(fixed.UnixMilli())
	if day != "2026-12-31" {
		t.Fatal(day)
	}
	for _, kind := range []string{"todos", "anniversaries"} {
		path := "/api/couple/" + kind
		body := map[string]interface{}{"text": "couple test"}
		if kind == "anniversaries" {
			body["date"] = "2024-02-29"
		}
		s, out := call(t, api, "POST", path, a, body)
		if s != 200 {
			t.Fatal(s, out)
		}
		id := int(out["item"].(map[string]interface{})["id"].(float64))
		target := fmt.Sprintf("%s/%d", path, id)
		s, out = call(t, api, "GET", path, b, nil)
		if s != 200 || len(out["items"].([]interface{})) != 1 {
			t.Fatal("member read", s)
		}
		s, out = call(t, api, "GET", path, c, nil)
		if s != 200 || len(out["items"].([]interface{})) != 0 {
			t.Fatal("space isolation", s)
		}
		s, _ = call(t, api, "DELETE", target, c, map[string]int{"version": 1})
		if s != 404 {
			t.Fatal(s)
		}
		s, _ = call(t, api, "DELETE", target, b, map[string]int{"version": 1})
		if s != 403 {
			t.Fatal(s)
		}
		body["version"] = 1
		s, _ = call(t, api, "PUT", target, b, body)
		if s != 403 {
			t.Fatal(s)
		}
		if kind == "todos" {
			s, out = call(t, api, "PATCH", target, b, map[string]interface{}{"version": 1, "done": true})
			if s != 200 || out["item"].(map[string]interface{})["done"] != true {
				t.Fatal(s, out)
			}
			s, _ = call(t, api, "PATCH", target, a, map[string]interface{}{"version": 1, "done": false})
			if s != 409 {
				t.Fatal(s)
			}
			s, _ = call(t, api, "DELETE", target, a, map[string]int{"version": 2})
			if s != 200 {
				t.Fatal(s)
			}
		} else {
			s, _ = call(t, api, "POST", path, a, map[string]interface{}{"text": "invalid", "date": "2025-02-29"})
			if s != 400 {
				t.Fatal(s)
			}
		}
	}
	var ownID int
	for _, tok := range []string{a, b} {
		s, out := call(t, api, "POST", "/api/couple/moods", tok, map[string]interface{}{"text": "happy", "date": day})
		if s != 200 {
			t.Fatal(s, out)
		}
		if tok == a {
			ownID = int(out["item"].(map[string]interface{})["id"].(float64))
		}
	}
	s, _ := call(t, api, "POST", "/api/couple/moods", a, map[string]interface{}{"text": "calm", "date": day})
	if s != 409 {
		t.Fatal(s)
	}
	target := fmt.Sprintf("/api/couple/moods/%d", ownID)
	s, _ = call(t, api, "PUT", target, b, map[string]interface{}{"text": "calm", "date": day, "version": 1})
	if s != 403 {
		t.Fatal(s)
	}
	s, out := call(t, api, "GET", "/api/couple/moods?day="+day, a, nil)
	if s != 200 || len(out["items"].([]interface{})) != 2 {
		t.Fatal(s, out)
	}
	fixed = fixed.Add(2 * time.Minute)
	next := civilToday(fixed.UnixMilli())
	if next != "2027-01-01" {
		t.Fatal(next)
	}
	s, _ = call(t, api, "PUT", target, a, map[string]interface{}{"text": "calm", "date": next, "version": 1})
	if s != 409 {
		t.Fatal(s)
	}
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := httptest.NewRequest("POST", "/api/couple/moods", strings.NewReader(`{"text":"calm","date":"2027-01-01"}`))
			r.Header.Set("Authorization", "Bearer "+a)
			r.RemoteAddr = "203.0.113.10:1"
			w := httptest.NewRecorder()
			api.ServeHTTP(w, r)
			codes <- w.Code
		}()
	}
	wg.Wait()
	close(codes)
	results := map[int]int{}
	for code := range codes {
		results[code]++
	}
	if results[200] != 1 || results[409] != 1 {
		t.Fatal(results)
	}
	s, out = call(t, api, "GET", "/api/overview", a, nil)
	if s != 200 || out["stats"].(map[string]interface{})["anniversaries"] != float64(1) {
		t.Fatal(s, out)
	}
	for _, bad := range []string{"1900-02-29", "2101-01-01", "2025-2-1", "2026-13-01"} {
		if validCivilDate(bad) {
			t.Fatal(bad)
		}
	}
	if !validCivilDate("2000-02-29") {
		t.Fatal("leap date")
	}
}
