package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type ModuleData struct {
	Name     string `json:"name"`
	Category string `json:"category"`
	Quantity int    `json:"quantity"`
	Location string `json:"location"`
	Notes    string `json:"notes"`
	Date     string `json:"date"`
	EndDate  string `json:"endDate"`
	Rating   int    `json:"rating"`
	MediaID  string `json:"mediaId"`
}
type ModuleItem struct {
	ID        int64      `json:"id"`
	AuthorID  string     `json:"authorId"`
	Data      ModuleData `json:"data"`
	Version   int64      `json:"version"`
	CreatedAt int64      `json:"createdAt"`
	UpdatedAt int64      `json:"updatedAt"`
}

func moduleScope(kind string) string {
	switch kind {
	case "inventory", "periods":
		return "personal"
	case "memories", "meals":
		return "couple"
	}
	return ""
}
func validText(s string, max int) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= max && !strings.ContainsRune(s, 0)
}
func validDay(s string) bool {
	t, e := time.Parse("2006-01-02", s)
	return e == nil && t.Year() >= 1900 && t.Year() <= 2100 && t.Format("2006-01-02") == s
}
func validateModule(kind string, d *ModuleData, today string) bool {
	d.Name = strings.TrimSpace(d.Name)
	d.Location = strings.TrimSpace(d.Location)
	d.Category = strings.TrimSpace(d.Category)
	if !validText(d.Name, 200) || !validText(d.Location, 300) || !validText(d.Category, 80) || !validText(d.Notes, 5000) || !validText(d.MediaID, 64) {
		return false
	}
	switch kind {
	case "inventory":
		return d.Name != "" && d.Quantity >= 1 && d.Quantity <= 100000 && d.Location != "" && d.Date == "" && d.EndDate == "" && d.Rating == 0
	case "memories":
		return d.Name != "" && validDay(d.Date) && d.MediaID != "" && d.EndDate == "" && d.Rating == 0 && d.Quantity == 0 && d.Category == ""
	case "meals":
		return d.Name != "" && validDay(d.Date) && d.Rating >= 0 && d.Rating <= 5 && d.EndDate == "" && d.Quantity == 0 && d.Category == ""
	case "periods":
		return validDay(d.Date) && d.Date <= today && (d.EndDate == "" || (validDay(d.EndDate) && d.EndDate >= d.Date && d.EndDate <= today)) && d.Name == "" && d.Location == "" && d.Category == "" && d.Notes == "" && d.MediaID == "" && d.Quantity == 0 && d.Rating == 0
	}
	return false
}
func (a *API) modules(w http.ResponseWriter, r *http.Request) bool {
	if !strings.HasPrefix(r.URL.Path, "/api/modules/") {
		return false
	}
	user, _, ok := a.authenticate(w, r)
	if !ok {
		return true
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/modules/"), "/")
	kind := parts[0]
	scope := moduleScope(kind)
	if scope == "" || len(parts) > 2 {
		writeError(w, apiError(404, "NOT_FOUND", "功能不存在"))
		return true
	}
	var id int64
	if len(parts) == 2 {
		var e error
		id, e = strconv.ParseInt(parts[1], 10, 64)
		if e != nil || id <= 0 {
			writeError(w, apiError(400, "BAD_REQUEST", "编号无效"))
			return true
		}
	}
	a.mediaMu.Lock()
	defer a.mediaMu.Unlock()
	if err := a.collectMedia(); err != nil {
		writeError(w, err)
		return true
	}
	tx, err := a.db.Begin()
	if err != nil {
		writeError(w, err)
		return true
	}
	defer tx.Rollback()
	space, exists, err := membership(tx, user, scope)
	if err != nil {
		writeError(w, err)
		return true
	}
	if !exists {
		writeError(w, apiError(403, "NO_SPACE", "请先连接情侣空间"))
		return true
	}
	// Personal space membership is the sole authority for sensitive records; no user or space parameter exists.
	if r.Method == "GET" {
		q := r.URL.Query()
		start, end := q.Get("start"), q.Get("end")
		if (start != "" && !validDay(start)) || (end != "" && !validDay(end)) || (start != "" && end != "" && start > end) || !validText(q.Get("q"), 200) || !validText(q.Get("location"), 300) || !validText(q.Get("category"), 80) {
			writeError(w, apiError(400, "BAD_FILTER", "筛选日期或关键词无效"))
			return true
		}
		before := int64(9223372036854775807)
		if q.Get("before") != "" {
			before, err = strconv.ParseInt(q.Get("before"), 10, 64)
			if err != nil || before <= 0 {
				writeError(w, apiError(400, "BAD_FILTER", "分页无效"))
				return true
			}
		}
		rows, e := tx.Query(`SELECT id,author_id,data,version,created_at,updated_at FROM module_entries WHERE space_id=? AND kind=? AND id<? AND (?=0 OR id=?) ORDER BY id DESC`, space, kind, before, id, id)
		if e != nil {
			writeError(w, e)
			return true
		}
		items := []ModuleItem{}
		for rows.Next() {
			var item ModuleItem
			var raw string
			if e = rows.Scan(&item.ID, &item.AuthorID, &raw, &item.Version, &item.CreatedAt, &item.UpdatedAt); e != nil {
				break
			}
			if e = json.Unmarshal([]byte(raw), &item.Data); e != nil {
				break
			}
			d := item.Data
			contains := func(a, b string) bool { return strings.Contains(strings.ToLower(a), strings.ToLower(b)) }
			if (start == "" || d.Date >= start) && (end == "" || d.Date <= end) && contains(d.Location, q.Get("location")) && (q.Get("category") == "" || d.Category == q.Get("category")) && contains(d.Name+" "+d.Notes+" "+d.Location+" "+d.Category, q.Get("q")) {
				items = append(items, item)
				if len(items) == 51 {
					break
				}
			}
		}
		if e == nil {
			e = rows.Err()
		}
		rows.Close()
		if e != nil {
			writeError(w, e)
			return true
		}
		var next *int64
		if len(items) > 50 {
			items = items[:50]
			n := items[49].ID
			next = &n
		}
		if id != 0 && len(items) == 0 {
			writeError(w, apiError(404, "NOT_FOUND", "记录不存在或无权访问"))
			return true
		}
		if err = tx.Commit(); err != nil {
			writeError(w, err)
			return true
		}
		result := map[string]interface{}{"ok": true, "entries": items, "nextBefore": next, "timezone": "Asia/Shanghai"}
		if id != 0 {
			result["entry"] = items[0]
		}
		writeJSON(w, 200, result)
		return true
	}
	if (r.Method != "POST" || id != 0) && (r.Method != "PUT" || id == 0) && (r.Method != "DELETE" || id == 0) {
		writeError(w, apiError(405, "METHOD_NOT_ALLOWED", "请求方法不正确"))
		return true
	}
	var input struct {
		Data    ModuleData `json:"data"`
		Version int64      `json:"version"`
	}
	if !decodeJSONLimit(w, r, &input, 32768) {
		return true
	}
	if r.Method != "DELETE" && !validateModule(kind, &input.Data, civilToday(a.service.nowMS())) {
		writeError(w, apiError(400, "BAD_RECORD", "请检查名称、位置、日期、数量或照片"))
		return true
	}
	now := a.service.nowMS()
	item := ModuleItem{ID: id, AuthorID: user, Data: input.Data, Version: 1, CreatedAt: now, UpdatedAt: now}
	oldMedia := ""
	if id != 0 {
		var raw string
		err = tx.QueryRow("SELECT author_id,data,version,created_at FROM module_entries WHERE id=? AND space_id=? AND kind=?", id, space, kind).Scan(&item.AuthorID, &raw, &item.Version, &item.CreatedAt)
		if err == sql.ErrNoRows {
			writeError(w, apiError(404, "NOT_FOUND", "记录不存在或无权访问"))
			return true
		}
		if err != nil {
			writeError(w, err)
			return true
		}
		if item.AuthorID != user {
			writeError(w, apiError(403, "FORBIDDEN", "仅作者可以修改或删除"))
			return true
		}
		if item.Version != input.Version {
			writeError(w, apiError(409, "CONFLICT", "记录已变更，请刷新后再试"))
			return true
		}
		var old ModuleData
		if err = json.Unmarshal([]byte(raw), &old); err != nil {
			writeError(w, err)
			return true
		}
		oldMedia = old.MediaID
		item.Version++
	}
	if kind == "periods" && r.Method != "DELETE" {
		var count int
		err = tx.QueryRow(`SELECT COUNT(*) FROM module_entries WHERE space_id=? AND kind='periods' AND id!=? AND json_extract(data,'$.date')<=? AND COALESCE(NULLIF(json_extract(data,'$.endDate'),''),json_extract(data,'$.date'))>=?`, space, id, func() string {
			if input.Data.EndDate != "" {
				return input.Data.EndDate
			}
			return input.Data.Date
		}(), input.Data.Date).Scan(&count)
		if err != nil {
			writeError(w, err)
			return true
		}
		if count > 0 {
			writeError(w, apiError(409, "OVERLAP", "经期日期与已有记录重叠"))
			return true
		}
	}
	raw, err := json.Marshal(input.Data)
	if err != nil {
		writeError(w, err)
		return true
	}
	if r.Method == "DELETE" {
		_, err = tx.Exec("DELETE FROM module_entries WHERE id=?", id)
	} else if id == 0 {
		var res sql.Result
		res, err = tx.Exec("INSERT INTO module_entries(space_id,kind,author_id,data,created_at,updated_at) VALUES(?,?,?,?,?,?)", space, kind, user, string(raw), now, now)
		if err == nil {
			item.ID, err = res.LastInsertId()
		}
	} else {
		_, err = tx.Exec("UPDATE module_entries SET data=?,version=version+1,updated_at=? WHERE id=?", string(raw), now, id)
	}
	if err != nil {
		writeError(w, err)
		return true
	}
	newMedia := input.Data.MediaID
	if r.Method == "DELETE" {
		newMedia = ""
	}
	if newMedia != "" {
		res, e := tx.Exec(`UPDATE media SET state='attached',entry_id=? WHERE id=? AND owner_id=? AND space_id=? AND kind=? AND (state='pending' OR (state='attached' AND entry_id=?))`, item.ID, newMedia, user, space, kind, item.ID)
		if e != nil {
			writeError(w, e)
			return true
		}
		n, _ := res.RowsAffected()
		if n != 1 {
			writeError(w, apiError(400, "BAD_MEDIA", "照片不可用，请重新选择上传"))
			return true
		}
	}
	if oldMedia != "" && oldMedia != newMedia {
		if _, err = tx.Exec("UPDATE media SET state='garbage',entry_id=NULL WHERE id=?", oldMedia); err != nil {
			writeError(w, err)
			return true
		}
	}
	if err = tx.Commit(); err != nil {
		writeError(w, err)
		return true
	}
	// Cleanup is retried on the next module/media request and process startup.
	_ = a.collectMedia()
	writeJSON(w, 200, map[string]interface{}{"ok": true, "entry": item})
	return true
}
