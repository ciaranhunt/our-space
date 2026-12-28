package main

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var coupleZone = time.FixedZone("Asia/Shanghai", 8*3600)

func civilToday(ms int64) string { return time.UnixMilli(ms).In(coupleZone).Format("2006-01-02") }
func validCivilDate(day string) bool {
	date, e := time.Parse("2006-01-02", day)
	return e == nil && date.Format("2006-01-02") == day && date.Year() >= 1900 && date.Year() <= 2100
}
func (a *API) couple(w http.ResponseWriter, r *http.Request) bool {
	if !strings.HasPrefix(r.URL.Path, "/api/couple/") {
		return false
	}
	user, _, ok := a.authenticate(w, r)
	if !ok {
		return true
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/couple/"), "/")
	kind := parts[0]
	if kind != "todos" && kind != "anniversaries" && kind != "moods" {
		writeError(w, apiError(404, "NOT_FOUND", "功能不存在"))
		return true
	}
	var id int64
	var err error
	if len(parts) > 2 {
		writeError(w, apiError(404, "NOT_FOUND", "内容不存在"))
		return true
	}
	if len(parts) == 2 {
		id, err = strconv.ParseInt(parts[1], 10, 64)
		if err != nil || id <= 0 {
			writeError(w, apiError(400, "BAD_REQUEST", "编号无效"))
			return true
		}
	}
	tx, err := a.db.Begin()
	if err != nil {
		writeError(w, err)
		return true
	}
	defer tx.Rollback()
	space, exists, err := membership(tx, user, "couple")
	if err != nil {
		writeError(w, err)
		return true
	}
	if !exists {
		writeError(w, apiError(403, "NO_SPACE", "请先邀请另一半连接空间"))
		return true
	}
	now := a.service.nowMS()
	today := civilToday(now)
	if r.Method == "GET" && id == 0 {
		before := int64(9223372036854775807)
		if value := r.URL.Query().Get("before"); value != "" {
			before, err = strconv.ParseInt(value, 10, 64)
			if err != nil || before <= 0 {
				writeError(w, apiError(400, "BAD_REQUEST", "分页无效"))
				return true
			}
		}
		day := r.URL.Query().Get("day")
		if day != "" && (!validCivilDate(day) || kind != "moods") {
			writeError(w, apiError(400, "BAD_REQUEST", "日期参数无效"))
			return true
		}
		rows, e := tx.Query("SELECT id,author_id,text,done,version,created_at,updated_at,date FROM couple_entries WHERE space_id=? AND kind=? AND id<? AND (?='' OR date=?) ORDER BY id DESC LIMIT 51", space, kind, before, day, day)
		if e != nil {
			writeError(w, e)
			return true
		}
		items := []ContentItem{}
		for rows.Next() {
			var item ContentItem
			if e = rows.Scan(&item.ID, &item.AuthorID, &item.Text, &item.Done, &item.Version, &item.CreatedAt, &item.UpdatedAt, &item.Date); e != nil {
				break
			}
			items = append(items, item)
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
			value := items[49].ID
			next = &value
		}
		if err = tx.Commit(); err != nil {
			writeError(w, err)
			return true
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "items": items, "nextBefore": next, "today": today, "timezone": "Asia/Shanghai"})
		return true
	}
	if (r.Method != "POST" || id != 0) && (r.Method != "PUT" || id == 0) && (r.Method != "DELETE" || id == 0) && (r.Method != "PATCH" || id == 0 || kind != "todos") {
		writeError(w, apiError(405, "METHOD_NOT_ALLOWED", "请求方法不正确"))
		return true
	}
	var input struct {
		Text    string `json:"text"`
		Done    bool   `json:"done"`
		Version int64  `json:"version"`
		Date    string `json:"date"`
	}
	if !decodeJSONLimit(w, r, &input, 8192) {
		return true
	}
	input.Text = strings.TrimSpace(input.Text)
	if r.Method == "POST" || r.Method == "PUT" {
		if input.Text == "" || utf8.RuneCountInString(input.Text) > 200 || !utf8.ValidString(input.Text) || strings.ContainsRune(input.Text, 0) {
			writeError(w, apiError(400, "BAD_REQUEST", "请输入1–200字内容"))
			return true
		}
		if kind == "anniversaries" && !validCivilDate(input.Date) {
			writeError(w, apiError(400, "BAD_DATE", "请选择1900–2100年的有效公历日期"))
			return true
		}
		if kind == "moods" {
			allowed := map[string]bool{"happy": true, "loved": true, "calm": true, "tired": true, "low": true}
			if !allowed[input.Text] || input.Date != today {
				writeError(w, apiError(400, "BAD_MOOD", "心情仅可填写上海时区的今天，请刷新"))
				return true
			}
		}
		if kind == "todos" && input.Date != "" {
			writeError(w, apiError(400, "BAD_REQUEST", "共同待办不使用日期字段"))
			return true
		}
		if kind != "todos" && input.Done {
			writeError(w, apiError(400, "BAD_REQUEST", "此功能没有完成状态"))
			return true
		}
	}
	if r.Method == "PATCH" && (input.Text != "" || input.Date != "") {
		writeError(w, apiError(400, "BAD_REQUEST", "完成操作不能修改文字或日期"))
		return true
	}
	item := ContentItem{AuthorID: user, Text: input.Text, Done: input.Done, Date: input.Date, Version: 1, CreatedAt: now, UpdatedAt: now}
	if id == 0 {
		if kind == "moods" {
			var n int
			if e := tx.QueryRow("SELECT count(*) FROM couple_entries WHERE space_id=? AND author_id=? AND kind='moods' AND date=?", space, user, today).Scan(&n); e != nil {
				writeError(w, e)
				return true
			}
			if n > 0 {
				writeError(w, apiError(409, "ALREADY_CHECKED_IN", "今天已打卡，请修改已有心情"))
				return true
			}
		}
		result, e := tx.Exec("INSERT INTO couple_entries(space_id,kind,author_id,text,done,date,version,created_at,updated_at) VALUES(?,?,?,?,?,?,1,?,?)", space, kind, user, input.Text, input.Done, input.Date, now, now)
		if e != nil {
			writeError(w, e)
			return true
		}
		item.ID, _ = result.LastInsertId()
	} else {
		var old ContentItem
		e := tx.QueryRow("SELECT id,author_id,text,done,date,version,created_at,updated_at FROM couple_entries WHERE id=? AND space_id=? AND kind=?", id, space, kind).Scan(&old.ID, &old.AuthorID, &old.Text, &old.Done, &old.Date, &old.Version, &old.CreatedAt, &old.UpdatedAt)
		if e == sql.ErrNoRows {
			writeError(w, apiError(404, "NOT_FOUND", "内容不存在或不可访问"))
			return true
		}
		if e != nil {
			writeError(w, e)
			return true
		}
		if old.AuthorID != user && r.Method != "PATCH" {
			writeError(w, apiError(403, "FORBIDDEN", "双方可完成待办；编辑删除仅限作者"))
			return true
		}
		if input.Version != old.Version {
			writeError(w, apiError(409, "CONFLICT", "内容已被更新，请刷新后重试"))
			return true
		}
		if kind == "moods" && old.Date != today {
			writeError(w, apiError(409, "DAY_CLOSED", "历史心情仅可查看"))
			return true
		}
		if r.Method == "DELETE" {
			_, err = tx.Exec("DELETE FROM couple_entries WHERE id=?", id)
		} else if r.Method == "PATCH" {
			_, err = tx.Exec("UPDATE couple_entries SET done=?,version=version+1,updated_at=? WHERE id=?", input.Done, now, id)
			item = old
			item.Done = input.Done
		} else {
			_, err = tx.Exec("UPDATE couple_entries SET text=?,done=?,date=?,version=version+1,updated_at=? WHERE id=?", input.Text, input.Done, input.Date, now, id)
		}
		if err != nil {
			writeError(w, err)
			return true
		}
		item.ID = id
		item.CreatedAt = old.CreatedAt
		item.Version = old.Version + 1
		item.UpdatedAt = now
	}
	if err = tx.Commit(); err != nil {
		writeError(w, err)
		return true
	}
	writeJSON(w, 200, map[string]interface{}{"ok": true, "item": item, "today": today, "timezone": "Asia/Shanghai"})
	return true
}
func (a *API) overview(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path != "/api/overview" {
		return false
	}
	user, _, ok := a.authenticate(w, r)
	if !ok {
		return true
	}
	if r.Method != "GET" {
		writeError(w, apiError(405, "METHOD_NOT_ALLOWED", "请求方法不正确"))
		return true
	}
	tx, err := a.db.Begin()
	if err != nil {
		writeError(w, err)
		return true
	}
	defer tx.Rollback()
	stats := map[string]int{}
	personal, _, err := membership(tx, user, "personal")
	if err != nil {
		writeError(w, err)
		return true
	}
	for name, filter := range map[string]string{"personalTodos": "kind='todos'", "personalOpenTodos": "kind='todos' AND done=0", "personalNotes": "kind='notes'"} {
		var count int
		if err = tx.QueryRow("SELECT count(*) FROM content WHERE space_id=? AND "+filter, personal).Scan(&count); err != nil {
			writeError(w, err)
			return true
		}
		stats[name] = count
	}
	couple, paired, err := membership(tx, user, "couple")
	if err != nil {
		writeError(w, err)
		return true
	}
	if paired {
		var count int
		if err = tx.QueryRow("SELECT count(*) FROM content WHERE space_id=? AND kind='records'", couple).Scan(&count); err != nil {
			writeError(w, err)
			return true
		}
		stats["records"] = count
		for name, filter := range map[string]string{"sharedTodos": "kind='todos'", "sharedOpenTodos": "kind='todos' AND done=0", "anniversaries": "kind='anniversaries'"} {
			if err = tx.QueryRow("SELECT count(*) FROM couple_entries WHERE space_id=? AND "+filter, couple).Scan(&count); err != nil {
				writeError(w, err)
				return true
			}
			stats[name] = count
		}
	}
	if err = tx.Commit(); err != nil {
		writeError(w, err)
		return true
	}
	writeJSON(w, 200, map[string]interface{}{"ok": true, "stats": stats, "today": civilToday(a.service.nowMS()), "timezone": "Asia/Shanghai"})
	return true
}
