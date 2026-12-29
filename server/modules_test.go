package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func pairModule(t *testing.T, a *API, x, y string) {
	t.Helper()
	_, out := call(t, a, "POST", "/api/invites", x, nil)
	status, out := call(t, a, "POST", "/api/invites/accept", y, map[string]interface{}{"code": out["invite"].(map[string]interface{})["code"]})
	if status != 200 {
		t.Fatal(status, out)
	}
}
func moduleCall(t *testing.T, a *API, method, path, token string, data ModuleData, version int64) (int, map[string]interface{}) {
	t.Helper()
	return call(t, a, method, path, token, map[string]interface{}{"data": data, "version": version})
}
func pngFixture(t *testing.T) []byte {
	t.Helper()
	im := image.NewRGBA(image.Rect(0, 0, 20, 10))
	im.Set(2, 2, color.RGBA{200, 10, 20, 255})
	var out bytes.Buffer
	if e := png.Encode(&out, im); e != nil {
		t.Fatal(e)
	}
	return out.Bytes()
}
func uploadFixture(t *testing.T, a *API, token, kind, key string, data []byte) (int, string) {
	t.Helper()
	r := httptest.NewRequest("POST", "/api/media?kind="+kind, bytes.NewReader(data))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Idempotency-Key", key)
	r.Header.Set("Content-Type", "image/png")
	r.Header.Set("Content-Disposition", `filename="../../evil.png"`)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	var result map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &result)
	id, _ := result["mediaId"].(string)
	return w.Code, id
}
func mediaStatus(a *API, token, id string) int {
	r := httptest.NewRequest("GET", "/api/media/"+id, nil)
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	return w.Code
}
func TestModulesIsolationFiltersVersionsAndSensitiveFields(t *testing.T) {
	_, a := newTestAPI(t)
	x, y, z := token(t, a, "module-x"), token(t, a, "module-y"), token(t, a, "module-z")
	pairModule(t, a, x, y)
	data := ModuleData{Name: "蓝色毛衣", Category: "衣物", Quantity: 2, Location: "卧室 / 衣柜 / 第二层", Notes: "冬天"}
	status, out := moduleCall(t, a, "POST", "/api/modules/inventory", x, data, 0)
	if status != 200 {
		t.Fatal(status, out)
	}
	id := int(out["entry"].(map[string]interface{})["id"].(float64))
	path := fmt.Sprintf("/api/modules/inventory/%d", id)
	for _, tok := range []string{y, z} {
		s, o := call(t, a, "GET", "/api/modules/inventory", tok, nil)
		if s != 200 || len(o["entries"].([]interface{})) != 0 {
			t.Fatal("personal leak", s, o)
		}
		s, _ = moduleCall(t, a, "PUT", path, tok, data, 1)
		if s != 404 {
			t.Fatal("foreign write", s)
		}
	}
	for filter, want := range map[string]int{"?q=毛衣&category=衣物&location=衣柜": 1, "?q=毛衣&location=厨房": 0, "?category=书籍": 0} {
		s, o := call(t, a, "GET", "/api/modules/inventory"+filter, x, nil)
		if s != 200 || len(o["entries"].([]interface{})) != want {
			t.Fatal(s, o)
		}
	}
	var wg sync.WaitGroup
	results := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); s, _ := moduleCall(t, a, "PUT", path, x, data, 1); results <- s }()
	}
	wg.Wait()
	close(results)
	counts := map[int]int{}
	for s := range results {
		counts[s]++
	}
	if counts[200] != 1 || counts[409] != 1 {
		t.Fatal(counts)
	}
	s, _ := moduleCall(t, a, "DELETE", path, x, data, 1)
	if s != 409 {
		t.Fatal(s)
	}
	period := ModuleData{Date: "2026-10-01", EndDate: "2026-10-05"}
	s, out = moduleCall(t, a, "POST", "/api/modules/periods", x, period, 0)
	if s != 200 {
		t.Fatal(s, out)
	}
	pid := int(out["entry"].(map[string]interface{})["id"].(float64))
	for _, tok := range []string{y, z} {
		s, o := call(t, a, "GET", "/api/modules/periods?userId=ignored", tok, nil)
		if s != 200 || len(o["entries"].([]interface{})) != 0 {
			t.Fatal("period leak", s, o)
		}
		s, _ = call(t, a, "GET", fmt.Sprintf("/api/modules/periods/%d", pid), tok, nil)
		if s != 404 {
			t.Fatal(s)
		}
	}
	s, _ = moduleCall(t, a, "POST", "/api/modules/periods", x, ModuleData{Date: "2026-10-03"}, 0)
	if s != 409 {
		t.Fatal("overlap", s)
	}
	for _, invalid := range []ModuleData{{Date: "2026-02-29"}, {Date: "2099-01-01"}, {Date: "2026-10-01", EndDate: "2026-09-01"}, {Date: "2026-01-01", MediaID: "secret"}} {
		s, _ = moduleCall(t, a, "POST", "/api/modules/periods", x, invalid, 0)
		if s != 400 {
			t.Fatal("invalid cycle", s)
		}
	}
	for _, path := range []string{"/api/me", "/api/overview"} {
		s, o := call(t, a, "GET", path, y, nil)
		raw, _ := json.Marshal(o)
		if s != 200 || bytes.Contains(raw, []byte("2026-10-01")) || bytes.Contains(raw, []byte("cycleDays")) || bytes.Contains(raw, []byte("periods")) {
			t.Fatal("summary leak", s, o)
		}
	}
}
func TestPluginAndProfileOwnershipAndPersistence(t *testing.T) {
	db, a := newTestAPI(t)
	x, y := token(t, a, "prefs-x"), token(t, a, "prefs-y")
	pairModule(t, a, x, y)
	s, out := call(t, a, "GET", "/api/plugins", x, nil)
	if s != 200 || out["preferenceVersion"].(float64) != 0 {
		t.Fatal(s, out)
	}
	prefs := defaultPlugins("personal")
	prefs[0].Enabled = false
	prefs[0], prefs[3] = prefs[3], prefs[0]
	s, out = call(t, a, "PUT", "/api/plugins", x, map[string]interface{}{"plugins": prefs, "version": 0})
	if s != 200 {
		t.Fatal(s, out)
	}
	s, _ = call(t, a, "PUT", "/api/plugins", x, map[string]interface{}{"plugins": prefs, "version": 0})
	if s != 409 {
		t.Fatal(s)
	}
	b := NewAPI(db, a.exchanger)
	s, out = call(t, b, "GET", "/api/plugins", x, nil)
	if s != 200 || out["plugins"].([]interface{})[0].(map[string]interface{})["id"] != "inventory" {
		t.Fatal("restart persistence", s, out)
	}
	_, out = call(t, a, "GET", "/api/plugins", y, nil)
	if out["preferenceVersion"].(float64) != 0 {
		t.Fatal("prefs leak")
	}
	couplePrefs := defaultPlugins("couple")
	couplePrefs[0].Enabled = false
	couplePrefs[1], couplePrefs[4] = couplePrefs[4], couplePrefs[1]
	s, out = call(t, a, "GET", "/api/plugins?scope=couple", x, nil)
	if s != 200 || out["preferenceVersion"].(float64) != 0 || out["scope"] != "couple" || len(out["plugins"].([]interface{})) != 6 || out["plugins"].([]interface{})[0].(map[string]interface{})["id"] != "records" {
		t.Fatal("couple defaults", s, out)
	}
	s, out = call(t, a, "PUT", "/api/plugins?scope=couple", x, map[string]interface{}{"plugins": couplePrefs, "version": 0})
	if s != 200 || out["preferenceVersion"].(float64) != 1 {
		t.Fatal("couple save", s, out)
	}
	s, _ = call(t, a, "PUT", "/api/plugins?scope=couple", x, map[string]interface{}{"plugins": couplePrefs, "version": 0})
	if s != 409 {
		t.Fatal("couple stale version", s)
	}
	s, out = call(t, a, "PUT", "/api/plugins?scope=couple", x, map[string]interface{}{"plugins": prefs, "version": 1})
	if s != 400 {
		t.Fatal("cross-space plugins must be rejected", s, out)
	}
	s, _ = call(t, a, "GET", "/api/plugins?scope=unknown", x, nil)
	if s != 400 {
		t.Fatal("unknown plugin scope", s)
	}
	b = NewAPI(db, a.exchanger)
	s, out = call(t, b, "GET", "/api/plugins?scope=couple", x, nil)
	if s != 200 || out["preferenceVersion"].(float64) != 1 || out["plugins"].([]interface{})[0].(map[string]interface{})["id"] != "records" || out["plugins"].([]interface{})[0].(map[string]interface{})["enabled"] != false || out["plugins"].([]interface{})[1].(map[string]interface{})["id"] != "memories" {
		t.Fatal("couple restart persistence", s, out)
	}
	s, out = call(t, b, "GET", "/api/plugins", x, nil)
	if s != 200 || out["preferenceVersion"].(float64) != 1 || out["plugins"].([]interface{})[0].(map[string]interface{})["id"] != "inventory" {
		t.Fatal("personal persistence changed by couple prefs", s, out)
	}
	_, out = call(t, b, "GET", "/api/plugins?scope=couple", y, nil)
	if out["preferenceVersion"].(float64) != 0 {
		t.Fatal("couple prefs leak")
	}
	s, _ = call(t, a, "PUT", "/api/profile", x, map[string]interface{}{"gender": "female", "version": 0, "userId": "another"})
	if s != 400 {
		t.Fatal(s)
	}
	s, _ = call(t, a, "PUT", "/api/profile", x, map[string]interface{}{"gender": "female", "version": 0})
	if s != 200 {
		t.Fatal(s)
	}
	_, out = call(t, a, "GET", "/api/me", y, nil)
	user := out["user"].(map[string]interface{})
	if user["gender"] != "unspecified" {
		t.Fatal("changed partner")
	}
	members := user["couple"].(map[string]interface{})["members"].([]interface{})
	found := false
	for _, v := range members {
		if v.(map[string]interface{})["gender"] == "female" {
			found = true
		}
	}
	if !found {
		t.Fatal("missing public gender")
	}
	s, _ = call(t, a, "PUT", "/api/cycle-settings", x, map[string]interface{}{"days": 31, "version": 0})
	if s != 200 {
		t.Fatal(s)
	}
	_, out = call(t, a, "GET", "/api/cycle-settings", y, nil)
	if out["cycleDays"].(float64) != 28 {
		t.Fatal("cycle settings leak")
	}
}
func TestMediaLifecycleAuthenticatedFiltersRetryAndValidation(t *testing.T) {
	_, a := newTestAPI(t)
	a.mediaDir = t.TempDir()
	x, y, z := token(t, a, "media-x"), token(t, a, "media-y"), token(t, a, "media-z")
	pairModule(t, a, x, y)
	photo := pngFixture(t)
	s, id := uploadFixture(t, a, x, "memories", "valid-retry-key-0001", photo)
	if s != 200 || !mediaIDPattern.MatchString(id) {
		t.Fatal(s, id)
	}
	s, same := uploadFixture(t, a, x, "memories", "valid-retry-key-0001", photo)
	if s != 200 || same != id {
		t.Fatal("retry", s, same)
	}
	if mediaStatus(a, y, id) != 404 || mediaStatus(a, x, id) != 200 || mediaStatus(a, "", id) != 401 {
		t.Fatal("pending privacy")
	}
	d := ModuleData{Name: "雨中散步", Date: "2024-02-29", Location: "上海公园", MediaID: id}
	s, out := moduleCall(t, a, "POST", "/api/modules/memories", x, d, 0)
	if s != 200 {
		t.Fatal(s, out)
	}
	entry := int(out["entry"].(map[string]interface{})["id"].(float64))
	path := fmt.Sprintf("/api/modules/memories/%d", entry)
	if mediaStatus(a, y, id) != 200 || mediaStatus(a, z, id) != 404 {
		t.Fatal("attached membership")
	}
	for filter, want := range map[string]int{"?start=2024-02-29&end=2024-02-29&location=公园": 1, "?start=2024-03-01": 0, "?end=2024-02-28": 0, "?location=北京": 0} {
		s, o := call(t, a, "GET", "/api/modules/memories"+filter, y, nil)
		if s != 200 || len(o["entries"].([]interface{})) != want {
			t.Fatal(filter, s, o)
		}
	}
	for _, filter := range []string{"?start=2025-02-29", "?start=2026-12-31&end=2026-01-01"} {
		s, _ = call(t, a, "GET", "/api/modules/memories"+filter, x, nil)
		if s != 400 {
			t.Fatal(s)
		}
	}
	s, _ = moduleCall(t, a, "PUT", path, y, d, 1)
	if s != 403 {
		t.Fatal("partner edit", s)
	}
	s, id2 := uploadFixture(t, a, x, "memories", "valid-retry-key-0002", photo)
	if s != 200 {
		t.Fatal(s)
	}
	d.MediaID = id2
	s, out = moduleCall(t, a, "PUT", path, x, d, 1)
	if s != 200 {
		t.Fatal(s, out)
	}
	if mediaStatus(a, x, id) != 404 {
		t.Fatal("old photo exposed")
	}
	if _, e := os.Stat(filepath.Join(a.mediaDir, id+".jpg")); !os.IsNotExist(e) {
		t.Fatal("old file retained", e)
	}
	s, _ = uploadFixture(t, a, x, "memories", "valid-retry-key-0001", photo)
	if s != 409 {
		t.Fatal("deleted key revived", s)
	}
	s, _ = moduleCall(t, a, "DELETE", path, x, d, 1)
	if s != 409 || mediaStatus(a, y, id2) != 200 {
		t.Fatal("stale delete affected file", s)
	}
	s, _ = moduleCall(t, a, "DELETE", path, x, d, 2)
	if s != 200 || mediaStatus(a, y, id2) != 404 {
		t.Fatal("delete", s)
	}
	for _, body := range [][]byte{[]byte("<script>bad</script>"), photo[:20], bytes.Repeat([]byte("x"), maxMediaBytes+1)} {
		s, _ = uploadFixture(t, a, x, "inventory", "invalid-image-key-1", body)
		if s != 400 && s != 413 {
			t.Fatal("invalid accepted", s)
		}
	}
	// Spoofed huge dimensions are rejected before allocating the decoded raster.
	huge := append([]byte(nil), photo...)
	binary.BigEndian.PutUint32(huge[16:20], 100000)
	binary.BigEndian.PutUint32(huge[20:24], 100000)
	binary.BigEndian.PutUint32(huge[29:33], crc32.ChecksumIEEE(huge[12:29]))
	s, _ = uploadFixture(t, a, x, "inventory", "invalid-image-key-2", huge)
	if s != 400 {
		t.Fatal(s)
	}
	s, pending := uploadFixture(t, a, x, "inventory", "valid-retry-key-0003", photo)
	if s != 200 {
		t.Fatal(s)
	}
	// A failed reference transaction preserves an upload for a successful retry.
	s, _ = moduleCall(t, a, "POST", "/api/modules/meals", x, ModuleData{Name: "wrong scope", Date: "2026-01-01", MediaID: pending}, 0)
	if s != 400 || mediaStatus(a, x, pending) != 200 {
		t.Fatal("failed bind lifecycle", s)
	}
	a.service.now = func() time.Time { return time.Now().Add(25 * time.Hour) }
	if e := a.collectMedia(); e != nil {
		t.Fatal(e)
	}
	if mediaStatus(a, x, pending) != 404 {
		t.Fatal("expired pending")
	}
	files, e := os.ReadDir(a.mediaDir)
	if e != nil || len(files) != 0 {
		t.Fatal("garbage files", files, e)
	}
}
func TestMealsCRUDAndMediaFailureRecovery(t *testing.T) {
	_, a := newTestAPI(t)
	x := token(t, a, "meal-x")
	y := token(t, a, "meal-y")
	pairModule(t, a, x, y)
	d := ModuleData{Name: "面条", Location: "小店", Date: "2026-12-27", Rating: 5, Notes: "好吃"}
	s, out := moduleCall(t, a, "POST", "/api/modules/meals", x, d, 0)
	if s != 200 {
		t.Fatal(s, out)
	}
	id := int(out["entry"].(map[string]interface{})["id"].(float64))
	path := fmt.Sprintf("/api/modules/meals/%d", id)
	d.Notes = "下次再来"
	s, _ = moduleCall(t, a, "PUT", path, x, d, 1)
	if s != 200 {
		t.Fatal(s)
	}
	s, out = call(t, a, "GET", "/api/modules/meals?q=下次", y, nil)
	if s != 200 || len(out["entries"].([]interface{})) != 1 {
		t.Fatal(s, out)
	}
	s, _ = moduleCall(t, a, "DELETE", path, x, d, 2)
	if s != 200 {
		t.Fatal(s)
	}
	dir := t.TempDir()
	bad := filepath.Join(dir, "not-directory")
	if e := os.WriteFile(bad, []byte("x"), 0600); e != nil {
		t.Fatal(e)
	}
	a.mediaDir = bad
	s, _ = uploadFixture(t, a, x, "meals", "failure-retry-key-01", pngFixture(t))
	if s != 500 {
		t.Fatal("expected storage failure", s)
	}
	a.mediaDir = filepath.Join(dir, "photos")
	s, id2 := uploadFixture(t, a, x, "meals", "failure-retry-key-01", pngFixture(t))
	if s != 200 || id2 == "" {
		t.Fatal("retry after storage recovery", s)
	}
	// File decode succeeds and contains no original filename or external location.
	b, e := os.ReadFile(filepath.Join(a.mediaDir, id2+".jpg"))
	if e != nil {
		t.Fatal(e)
	}
	_, format, e := image.Decode(bytes.NewReader(b))
	if e != nil || format != "jpeg" || strings.Contains(string(b), "evil.png") {
		t.Fatal("not normalized", format, e)
	}
}

func TestV7CopyMigrationPreservesOldSessionsContentAndDefaults(t *testing.T) {
	db, a := newTestAPI(t)
	x, y := token(t, a, "v7-copy-x"), token(t, a, "v7-copy-y")
	pairModule(t, a, x, y)
	status, out := call(t, a, "POST", "/api/content/notes", x, map[string]interface{}{"text": "old note survives"})
	if status != 200 {
		t.Fatal(status, out)
	}
	if _, e := db.Exec("DROP TABLE media; DROP TABLE module_entries; DROP TABLE profiles; DROP TABLE plugin_preferences; DROP TABLE cycle_settings; PRAGMA user_version=7"); e != nil {
		t.Fatal(e)
	}
	copyPath := filepath.Join(t.TempDir(), "v7-copy.sqlite")
	if _, e := db.Exec("VACUUM INTO ?", copyPath); e != nil {
		t.Fatal(e)
	}
	migrated, e := openDatabase(copyPath)
	if e != nil {
		t.Fatal(e)
	}
	defer migrated.Close()
	b := NewAPI(migrated, fakeWechat{})
	status, out = call(t, b, "GET", "/api/content/notes", x, nil)
	if status != 200 || out["items"].([]interface{})[0].(map[string]interface{})["text"] != "old note survives" {
		t.Fatal(status, out)
	}
	status, out = call(t, b, "GET", "/api/me", y, nil)
	if status != 200 || out["user"].(map[string]interface{})["gender"] != "unspecified" || !out["user"].(map[string]interface{})["couple"].(map[string]interface{})["isPaired"].(bool) {
		t.Fatal(status, out)
	}
	var v int
	if e = migrated.QueryRow("PRAGMA user_version").Scan(&v); e != nil || v != 9 {
		t.Fatal(v, e)
	}
	// The original fixture remains v7, demonstrating that tests migrated a copy.
	if e = db.QueryRow("PRAGMA user_version").Scan(&v); e != nil || v != 7 {
		t.Fatal(v, e)
	}
}

func TestV8PluginPreferencesMigrateToScopedStorage(t *testing.T) {
	db, a := newTestAPI(t)
	x := token(t, a, "v8-prefs-x")
	userID, err := a.service.Authenticate(x)
	if err != nil {
		t.Fatal(err)
	}
	prefs := []PluginPreference{{"notes", true}, {"todos", false}, {"dates", true}, {"inventory", true}, {"periods", false}}
	raw, err := json.Marshal(prefs)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`DROP TABLE plugin_preferences;
CREATE TABLE plugin_preferences(user_id TEXT PRIMARY KEY REFERENCES users(id),data TEXT NOT NULL,version INTEGER NOT NULL DEFAULT 1);
PRAGMA user_version=8;`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("INSERT INTO plugin_preferences(user_id,data,version) VALUES(?,?,?)", userID, string(raw), 7); err != nil {
		t.Fatal(err)
	}
	copyPath := filepath.Join(t.TempDir(), "v8-plugin-copy.sqlite")
	if _, err = db.Exec("VACUUM INTO ?", copyPath); err != nil {
		t.Fatal(err)
	}
	migrated, err := openDatabase(copyPath)
	if err != nil {
		t.Fatal(err)
	}
	defer migrated.Close()
	var version int
	if err = migrated.QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 9 {
		t.Fatal(version, err)
	}
	b := NewAPI(migrated, fakeWechat{})
	status, out := call(t, b, "GET", "/api/plugins", x, nil)
	if status != 200 || out["preferenceVersion"].(float64) != 7 || out["plugins"].([]interface{})[0].(map[string]interface{})["id"] != "notes" || out["plugins"].([]interface{})[1].(map[string]interface{})["enabled"] != false {
		t.Fatal("v8 personal preferences were not preserved", status, out)
	}
	status, out = call(t, b, "GET", "/api/plugins?scope=couple", x, nil)
	if status != 200 || out["preferenceVersion"].(float64) != 0 || len(out["plugins"].([]interface{})) != 6 || out["plugins"].([]interface{})[4].(map[string]interface{})["id"] != "memories" {
		t.Fatal("v9 couple defaults", status, out)
	}
	var check string
	if err = migrated.QueryRow("PRAGMA integrity_check").Scan(&check); err != nil || check != "ok" {
		t.Fatal("v9 integrity", check, err)
	}
}

func TestMediaGarbageRetryAndCrashOrphanRecovery(t *testing.T) {
	db, a := newTestAPI(t)
	a.mediaDir = t.TempDir()
	x := token(t, a, "gc-user")
	s, id := uploadFixture(t, a, x, "inventory", "garbage-retry-key-01", pngFixture(t))
	if s != 200 {
		t.Fatal(s)
	}
	path := filepath.Join(a.mediaDir, id+".jpg")
	if e := os.Remove(path); e != nil {
		t.Fatal(e)
	}
	if e := os.Mkdir(path, 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(path, "hold"), []byte("x"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := db.Exec("UPDATE media SET state='garbage' WHERE id=?", id); e != nil {
		t.Fatal(e)
	}
	if e := a.collectMedia(); e == nil {
		t.Fatal("expected cleanup storage failure")
	}
	if e := os.Remove(filepath.Join(path, "hold")); e != nil {
		t.Fatal(e)
	}
	if e := a.collectMedia(); e != nil {
		t.Fatal("garbage retry", e)
	}
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("garbage remains", e)
	}
	orphan := filepath.Join(a.mediaDir, "00000000000000000000000000000000.jpg")
	if e := os.WriteFile(orphan, []byte("crash orphan"), 0600); e != nil {
		t.Fatal(e)
	}
	old := time.Now().Add(-26 * time.Hour)
	if e := os.Chtimes(orphan, old, old); e != nil {
		t.Fatal(e)
	}
	keep := filepath.Join(a.mediaDir, "operator-note.txt")
	if e := os.WriteFile(keep, []byte("keep"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := a.collectMedia(); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(orphan); !os.IsNotExist(e) {
		t.Fatal("orphan remains")
	}
	if _, e := os.Stat(keep); e != nil {
		t.Fatal("unrelated file removed")
	}
}
