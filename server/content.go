package main

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

type ContentItem struct {
	Date      string `json:"date,omitempty"`
	ID        int64  `json:"id"`
	AuthorID  string `json:"authorId"`
	Text      string `json:"text"`
	Done      bool   `json:"done"`
	Version   int64  `json:"version"`
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
}

func (a *API) content(w http.ResponseWriter, r *http.Request) bool {
	if !strings.HasPrefix(r.URL.Path, "/api/content/") {
		return false
	}
	user, _, ok := a.authenticate(w, r)
	if !ok {
		return true
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/content/"), "/")
	kind := parts[0]
	scope := "personal"
	if kind == "records" {
		scope = "couple"
	} else if kind != "todos" && kind != "notes" {
		writeError(w, apiError(404, "NOT_FOUND", "内容类型不存在"))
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
			writeError(w, apiError(400, "BAD_REQUEST", "内容编号无效"))
			return true
		}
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
	if r.Method == "GET" && id == 0 {
		before := int64(9223372036854775807)
		if v := r.URL.Query().Get("before"); v != "" {
			before, err = strconv.ParseInt(v, 10, 64)
			if err != nil || before <= 0 {
				writeError(w, apiError(400, "BAD_REQUEST", "分页参数无效"))
				return true
			}
		}
		rows, e := tx.Query("SELECT id,author_id,text,done,version,created_at,updated_at FROM content WHERE space_id=? AND kind=? AND id<? ORDER BY id DESC LIMIT 51", space, kind, before)
		if e != nil {
			writeError(w, e)
			return true
		}
		items := []ContentItem{}
		for rows.Next() {
			var item ContentItem
			if e = rows.Scan(&item.ID, &item.AuthorID, &item.Text, &item.Done, &item.Version, &item.CreatedAt, &item.UpdatedAt); e != nil {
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
			n := items[49].ID
			next = &n
		}
		if e = tx.Commit(); e != nil {
			writeError(w, e)
			return true
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "items": items, "nextBefore": next})
		return true
	}
	if (r.Method != "POST" || id != 0) && (r.Method != "PUT" || id == 0) && (r.Method != "DELETE" || id == 0) {
		writeError(w, apiError(405, "METHOD_NOT_ALLOWED", "请求方法不正确"))
		return true
	}
	var input struct {
		Text    string `json:"text"`
		Done    bool   `json:"done"`
		Version int64  `json:"version"`
	}
	if !decodeJSONLimit(w, r, &input, 32768) {
		return true
	}
	input.Text = strings.TrimSpace(input.Text)
	limit := 5000
	if kind == "todos" {
		limit = 200
	}
	if r.Method != "DELETE" && (input.Text == "" || !utf8.ValidString(input.Text) || utf8.RuneCountInString(input.Text) > limit || strings.ContainsRune(input.Text, 0)) {
		writeError(w, apiError(400, "BAD_REQUEST", "文字不能为空或超过长度限制"))
		return true
	}
	if kind != "todos" && input.Done {
		writeError(w, apiError(400, "BAD_REQUEST", "此内容不支持完成状态"))
		return true
	}
	now := a.service.nowMS()
	item := ContentItem{AuthorID: user, Text: input.Text, Done: input.Done, Version: 1, CreatedAt: now, UpdatedAt: now}
	if id == 0 {
		res, e := tx.Exec("INSERT INTO content(space_id,kind,author_id,text,done,version,created_at,updated_at) VALUES(?,?,?,?,?,1,?,?)", space, kind, user, input.Text, input.Done, now, now)
		if e != nil {
			writeError(w, e)
			return true
		}
		item.ID, _ = res.LastInsertId()
	} else {
		var author string
		var version, created int64
		e := tx.QueryRow("SELECT author_id,version,created_at FROM content WHERE id=? AND space_id=? AND kind=?", id, space, kind).Scan(&author, &version, &created)
		if e == sql.ErrNoRows {
			writeError(w, apiError(404, "NOT_FOUND", "内容不存在或无权访问"))
			return true
		}
		if e != nil {
			writeError(w, e)
			return true
		}
		if author != user {
			writeError(w, apiError(403, "FORBIDDEN", "仅作者可以修改或删除"))
			return true
		}
		if input.Version != version {
			writeError(w, apiError(409, "CONFLICT", "内容已在另一端修改，请刷新后再试"))
			return true
		}
		if r.Method == "DELETE" {
			_, err = tx.Exec("DELETE FROM content WHERE id=?", id)
		} else {
			_, err = tx.Exec("UPDATE content SET text=?,done=?,version=version+1,updated_at=? WHERE id=?", input.Text, input.Done, now, id)
		}
		if err != nil {
			writeError(w, err)
			return true
		}
		item.ID = id
		item.Version = version + 1
		item.CreatedAt = created
	}
	if err = tx.Commit(); err != nil {
		writeError(w, err)
		return true
	}
	writeJSON(w, 200, map[string]interface{}{"ok": true, "item": item})
	return true
}
