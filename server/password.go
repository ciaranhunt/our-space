package main

import (
	"database/sql"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const passwordCost = 12

var usernamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{2,31}$`)
var passwordWorkers = make(chan struct{}, 2)
var dummyOnce sync.Once
var dummyHash []byte

func validPassword(password string) bool {
	return utf8.ValidString(password) && len(password) >= 12 && len(password) <= 72 && !strings.ContainsRune(password, 0)
}
func (a *API) password(w http.ResponseWriter, r *http.Request) bool {
	mode := strings.TrimPrefix(r.URL.Path, "/api/auth/password/")
	if !strings.HasPrefix(r.URL.Path, "/api/auth/password/") {
		return false
	}
	if r.Method != "POST" || (mode != "register" && mode != "login" && mode != "bind") {
		writeError(w, apiError(405, "METHOD_NOT_ALLOWED", "请求方法不正确"))
		return true
	}
	var owner string
	if mode == "bind" {
		var ok bool
		owner, _, ok = a.authenticate(w, r)
		if !ok {
			return true
		}
	}
	var input struct {
		Username     string `json:"username"`
		Password     string `json:"password"`
		Confirmation string `json:"confirmation,omitempty"`
	}
	if !decodeJSONLimit(w, r, &input, 4096) {
		return true
	}
	input.Username = strings.ToLower(strings.TrimSpace(input.Username))
	valid := usernamePattern.MatchString(input.Username) && validPassword(input.Password)
	if mode == "login" {
		valid = input.Username != "" && len(input.Username) <= 128 && utf8.ValidString(input.Username) && utf8.ValidString(input.Password) && len(input.Password) > 0 && len(input.Password) <= 72 && !strings.ContainsRune(input.Password, 0)
	}
	if !valid {
		message := "用户名需3–32位小写字母、数字或下划线且以字母开头；密码需12–72字节"
		if mode == "login" {
			message = "请输入用户名和密码，密码最多72 UTF-8字节"
		}
		writeError(w, apiError(400, "BAD_CREDENTIAL_FORMAT", message))
		return true
	}
	if mode != "login" && input.Confirmation != input.Password {
		writeError(w, apiError(400, "PASSWORD_MISMATCH", "两次密码不一致"))
		return true
	}
	if err := a.limitEmailSend("password:ip:"+clientIP(r), 20, time.Minute); err != nil {
		writeError(w, err)
		return true
	}
	if err := a.limitEmailSend("password:account:"+input.Username, 8, 5*time.Minute); err != nil {
		writeError(w, err)
		return true
	}
	select {
	case passwordWorkers <- struct{}{}:
		defer func() { <-passwordWorkers }()
	default:
		writeError(w, apiError(503, "AUTH_BUSY", "登录服务繁忙，请稍后重试"))
		return true
	}
	if mode == "login" {
		var user string
		var hash []byte
		err := a.db.QueryRow("SELECT user_id,password_hash FROM password_accounts WHERE username=?", input.Username).Scan(&user, &hash)
		if err != nil && err != sql.ErrNoRows {
			writeError(w, err)
			return true
		}
		dummyOnce.Do(func() {
			secret, _ := randomHex(32)
			dummyHash, _ = bcrypt.GenerateFromPassword([]byte(secret), passwordCost)
		})
		candidate := hash
		if err == sql.ErrNoRows {
			candidate = dummyHash
		}
		match := bcrypt.CompareHashAndPassword(candidate, []byte(input.Password))
		if err == sql.ErrNoRows || match != nil {
			writeError(w, apiError(401, "BAD_CREDENTIALS", "用户名或密码不正确"))
			return true
		}
		tx, e := a.db.Begin()
		if e != nil {
			writeError(w, e)
			return true
		}
		defer tx.Rollback()
		result, e := a.service.issueSession(tx, user)
		if e == nil {
			e = tx.Commit()
		}
		if e != nil {
			writeError(w, e)
			return true
		}
		writeLogin(w, result)
		return true
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(input.Password), passwordCost)
	if err != nil {
		writeError(w, err)
		return true
	}
	tx, err := a.db.Begin()
	if err != nil {
		writeError(w, err)
		return true
	}
	defer tx.Rollback()
	var count int
	if err = tx.QueryRow("SELECT count(*) FROM password_accounts WHERE username=? OR user_id=?", input.Username, owner).Scan(&count); err != nil {
		writeError(w, err)
		return true
	}
	if count > 0 {
		writeError(w, apiError(409, "USERNAME_CONFLICT", "用户名已使用，或当前账号已设置用户名密码"))
		return true
	}
	user := owner
	if mode == "register" {
		user, err = newID()
		if err != nil {
			writeError(w, err)
			return true
		}
		space, e := newID()
		if e != nil {
			writeError(w, e)
			return true
		}
		now := a.service.nowMS()
		if _, err = tx.Exec("INSERT INTO users(id,openid,created_at) VALUES(?,NULL,?)", user, now); err != nil {
			writeError(w, err)
			return true
		}
		if _, err = tx.Exec("INSERT INTO spaces(id,type,owner_id,created_at) VALUES(?,'personal',?,?)", space, user, now); err != nil {
			writeError(w, err)
			return true
		}
		if _, err = tx.Exec("INSERT INTO space_members(space_id,user_id,type,position) VALUES(?,?,'personal',1)", space, user); err != nil {
			writeError(w, err)
			return true
		}
	}
	if _, err = tx.Exec("INSERT INTO password_accounts(username,user_id,password_hash,created_at) VALUES(?,?,?,?)", input.Username, user, hash, a.service.nowMS()); err != nil {
		writeError(w, err)
		return true
	}
	if mode == "bind" {
		state, e := a.service.snapshot(tx, user)
		if e == nil {
			e = tx.Commit()
		}
		if e != nil {
			writeError(w, e)
			return true
		}
		writeJSON(w, 200, map[string]interface{}{"ok": true, "user": state.User, "invite": state.Invite})
		return true
	}
	result, err := a.service.issueSession(tx, user)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		writeError(w, err)
		return true
	}
	writeLogin(w, result)
	return true
}
