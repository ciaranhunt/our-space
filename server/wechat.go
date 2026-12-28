package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

type wechatResponse struct {
	OpenID  string `json:"openid"`
	ErrCode int    `json:"errcode"`
}
type Wechat struct {
	AppID, AppSecret string
	Client           *http.Client
}

func (w *Wechat) ExchangeCode(ctx context.Context, code string) (string, error) {
	if w.AppID == "" || w.AppSecret == "" {
		return "", apiError(503, "WECHAT_NOT_CONFIGURED", "本地 API 已启动，请在服务器 .env 中配置微信 AppID 和 AppSecret 后重启以启用登录")
	}
	query := url.Values{"appid": {w.AppID}, "secret": {w.AppSecret}, "js_code": {code}, "grant_type": {"authorization_code"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.weixin.qq.com/sns/jscode2session?"+query.Encode(), nil)
	if err != nil {
		return "", apiError(502, "WECHAT_UNAVAILABLE", "微信登录服务暂时不可用，请稍后重试")
	}
	resp, err := w.Client.Do(req)
	if err != nil {
		return "", apiError(502, "WECHAT_UNAVAILABLE", "微信登录服务暂时不可用，请稍后重试")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", apiError(502, "WECHAT_UNAVAILABLE", "微信登录服务暂时不可用，请稍后重试")
	}
	var body wechatResponse
	if err = json.NewDecoder(io.LimitReader(resp.Body, 64*1024)).Decode(&body); err != nil {
		return "", apiError(502, "WECHAT_UNAVAILABLE", "微信登录响应无效")
	}
	switch body.ErrCode {
	case 40029, 40163, 40226:
		return "", apiError(401, "WECHAT_CODE_INVALID", "微信登录凭证已失效，请重新登录")
	case 45011:
		return "", apiError(429, "WECHAT_RATE_LIMITED", "微信登录过于频繁，请稍后重试")
	case 0:
		if body.OpenID == "" {
			return "", apiError(502, "WECHAT_UNAVAILABLE", "微信登录响应缺少用户身份")
		}
		return body.OpenID, nil
	default:
		return "", apiError(502, "WECHAT_UNAVAILABLE", fmt.Sprintf("微信登录服务暂时不可用 (errcode %d)", body.ErrCode))
	}
}
func newWechat(config Config) *Wechat {
	return &Wechat{AppID: config.AppID, AppSecret: config.AppSecret, Client: &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
