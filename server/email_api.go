package main

import (
	"net/http"
	"time"
)

func (a *API) handleEmail(w http.ResponseWriter, r *http.Request) bool {
	var challenge emailChallenge
	var requestCode bool
	switch r.URL.Path {
	case "/api/auth/email/register/request":
		challenge.purpose, requestCode = "register", true
	case "/api/auth/email/register":
		challenge.purpose = "register"
	case "/api/auth/email/bind/request":
		challenge.purpose, requestCode = "bind", true
	case "/api/auth/email/bind":
		challenge.purpose = "bind"
	case "/api/auth/email/login/request":
		challenge.purpose, requestCode = "login", true
	case "/api/auth/email/login":
		challenge.purpose = "login"
	default:
		return false
	}
	if challenge.purpose == "bind" {
		userID, _, ok := a.authenticate(w, r)
		if !ok {
			return true
		}
		challenge.requester = userID
	}
	if a.email == nil {
		writeError(w, apiError(503, "EMAIL_NOT_CONFIGURED", "邮箱登录暂未启用"))
		return true
	}
	var input struct {
		Email string `json:"email"`
		Code  string `json:"code,omitempty"`
	}
	if !decodeJSON(w, r, &input) {
		return true
	}
	challenge.email = normalizeEmail(input.Email)
	if challenge.email == "" || (requestCode && input.Code != "") || (!requestCode && !emailCodePattern.MatchString(input.Code)) {
		writeError(w, apiError(400, "BAD_REQUEST", "邮箱或验证码格式不正确"))
		return true
	}
	if requestCode {
		if err := a.sendEmailCode(r, challenge); err != nil {
			writeError(w, err)
		} else {
			writeJSON(w, http.StatusAccepted, map[string]interface{}{"ok": true})
		}
		return true
	}
	if challenge.purpose == "bind" {
		state, err := a.email.bind(r.Context(), challenge, input.Code)
		if err != nil {
			writeError(w, err)
		} else {
			writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "user": state.User, "invite": state.Invite})
		}
		return true
	}
	result, err := a.email.login(r.Context(), challenge, input.Code)
	if err != nil {
		writeError(w, err)
	} else {
		writeLogin(w, result)
	}
	return true
}

func (a *API) sendEmailCode(r *http.Request, challenge emailChallenge) error {
	if challenge.requester != "" {
		if err := a.limitEmailSend("email:account:"+challenge.requester, 5, 10*time.Minute); err != nil {
			return err
		}
	}
	if err := a.limitEmailSend("email:ip:"+clientIP(r), 10, time.Minute); err != nil {
		return err
	}
	if err := a.limitEmailSend(a.email.mailboxLimitKey(challenge), 1, time.Minute); err != nil {
		return err
	}
	if challenge.purpose == "login" || challenge.purpose == "register" {
		return a.email.requestLoginCode(challenge)
	}
	return a.email.requestCode(r.Context(), challenge)
}

func (a *API) limitEmailSend(key string, max int, window time.Duration) error {
	ok, err := a.loginLimit.Allow(key, max, window)
	if err != nil {
		return err
	}
	if !ok {
		return apiError(429, "RATE_LIMITED", "请求过于频繁，请稍后重试")
	}
	return nil
}
