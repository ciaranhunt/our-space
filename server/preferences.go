package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
)

type PluginPreference struct {
	ID      string `json:"id"`
	Enabled bool   `json:"enabled"`
}

func pluginScope(r *http.Request) (string, bool) {
	scope := r.URL.Query().Get("scope")
	if scope == "" {
		scope = "personal"
	}
	return scope, scope == "personal" || scope == "couple"
}
func defaultPlugins(scope string) []PluginPreference {
	if scope == "couple" {
		return []PluginPreference{{"records", true}, {"todos", true}, {"anniversaries", true}, {"moods", true}, {"memories", true}, {"meals", true}}
	}
	return []PluginPreference{{"todos", true}, {"notes", true}, {"dates", true}, {"inventory", true}, {"periods", true}}
}
func (a *API) preferences(w http.ResponseWriter, r *http.Request) bool {
	path := r.URL.Path
	if path != "/api/plugins" && path != "/api/profile" && path != "/api/cycle-settings" {
		return false
	}
	user, _, ok := a.authenticate(w, r)
	if !ok {
		return true
	}
	scope := "personal"
	if path == "/api/plugins" {
		var valid bool
		scope, valid = pluginScope(r)
		if !valid {
			writeError(w, apiError(400, "BAD_PLUGIN_SCOPE", "插件空间无效"))
			return true
		}
	}
	tx, err := a.db.Begin()
	if err != nil {
		writeError(w, err)
		return true
	}
	defer tx.Rollback()
	version := int64(0)
	gender := "unspecified"
	days := 28
	plugins := defaultPlugins(scope)
	raw := ""
	switch path {
	case "/api/profile":
		err = tx.QueryRow("SELECT gender,version FROM profiles WHERE user_id=?", user).Scan(&gender, &version)
	case "/api/plugins":
		err = tx.QueryRow("SELECT data,version FROM plugin_preferences WHERE user_id=? AND scope=?", user, scope).Scan(&raw, &version)
		if err == nil {
			err = json.Unmarshal([]byte(raw), &plugins)
		}
	case "/api/cycle-settings":
		err = tx.QueryRow("SELECT days,version FROM cycle_settings WHERE user_id=?", user).Scan(&days, &version)
	}
	if err != nil && err != sql.ErrNoRows {
		writeError(w, err)
		return true
	}
	if r.Method == "PUT" {
		// Separate request types reject cross-user identifiers and sensitive fields.
		expected := int64(-1)
		switch path {
		case "/api/profile":
			var in struct {
				Gender  string `json:"gender"`
				Version int64  `json:"version"`
			}
			if !decodeJSON(w, r, &in) {
				return true
			}
			if in.Gender != "unspecified" && in.Gender != "male" && in.Gender != "female" {
				writeError(w, apiError(400, "BAD_PROFILE", "请选择未设置、男生或女生"))
				return true
			}
			gender = in.Gender
			expected = in.Version
		case "/api/plugins":
			var in struct {
				Plugins []PluginPreference `json:"plugins"`
				Version int64              `json:"version"`
			}
			if !decodeJSON(w, r, &in) {
				return true
			}
			seen := map[string]bool{}
			allowed := map[string]bool{}
			for _, plugin := range defaultPlugins(scope) {
				allowed[plugin.ID] = true
			}
			valid := len(in.Plugins) == len(allowed)
			for _, p := range in.Plugins {
				if seen[p.ID] || !allowed[p.ID] {
					valid = false
				}
				seen[p.ID] = true
			}
			if !valid {
				writeError(w, apiError(400, "BAD_PLUGINS", "插件列表无效"))
				return true
			}
			plugins = in.Plugins
			expected = in.Version
		case "/api/cycle-settings":
			var in struct {
				Days    int   `json:"days"`
				Version int64 `json:"version"`
			}
			if !decodeJSON(w, r, &in) {
				return true
			}
			if in.Days < 14 || in.Days > 90 {
				writeError(w, apiError(400, "BAD_CYCLE", "周期设置需为14至90天"))
				return true
			}
			days = in.Days
			expected = in.Version
		}
		if expected != version {
			writeError(w, apiError(409, "CONFLICT", "设置已变更，请刷新后重试"))
			return true
		}
		version++
		switch path {
		case "/api/profile":
			_, err = tx.Exec("INSERT INTO profiles(user_id,gender,version) VALUES(?,?,?) ON CONFLICT(user_id) DO UPDATE SET gender=excluded.gender,version=excluded.version", user, gender, version)
		case "/api/plugins":
			b, _ := json.Marshal(plugins)
			_, err = tx.Exec("INSERT INTO plugin_preferences(user_id,scope,data,version) VALUES(?,?,?,?) ON CONFLICT(user_id,scope) DO UPDATE SET data=excluded.data,version=excluded.version", user, scope, string(b), version)
		case "/api/cycle-settings":
			_, err = tx.Exec("INSERT INTO cycle_settings(user_id,days,version) VALUES(?,?,?) ON CONFLICT(user_id) DO UPDATE SET days=excluded.days,version=excluded.version", user, days, version)
		}
		if err != nil {
			writeError(w, err)
			return true
		}
	} else if r.Method != "GET" {
		writeError(w, apiError(405, "METHOD_NOT_ALLOWED", "请求方法不正确"))
		return true
	}
	if err = tx.Commit(); err != nil {
		writeError(w, err)
		return true
	}
	result := map[string]interface{}{"ok": true, "preferenceVersion": version}
	switch path {
	case "/api/profile":
		result["gender"] = gender
	case "/api/plugins":
		result["plugins"] = plugins
		result["scope"] = scope
	case "/api/cycle-settings":
		result["cycleDays"] = days
	}
	writeJSON(w, 200, result)
	return true
}

type PublicMember struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Gender string `json:"gender"`
}

func publicMembers(tx *sql.Tx, space string) ([]PublicMember, error) {
	rows, err := tx.Query(`SELECT m.user_id,COALESCE(p.username,'成员'),COALESCE(g.gender,'unspecified') FROM space_members m LEFT JOIN password_accounts p ON p.user_id=m.user_id LEFT JOIN profiles g ON g.user_id=m.user_id WHERE m.space_id=? ORDER BY m.position`, space)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := []PublicMember{}
	for rows.Next() {
		var m PublicMember
		if err = rows.Scan(&m.ID, &m.Name, &m.Gender); err != nil {
			return nil, err
		}
		members = append(members, m)
	}
	return members, rows.Err()
}
