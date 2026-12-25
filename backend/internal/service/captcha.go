package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"goboard/internal/httpx"
)

// Captcha 向验证服务商校验访客提交的人机验证令牌。
type Captcha struct {
	settings *SettingsStore
	client   *http.Client
	// VerifyURLs 是各服务商的校验地址
	VerifyURLs map[CaptchaType]string
}

// captchaAction 是前端获取 reCAPTCHA v3 令牌时使用的操作名，拒绝在其他页面取得的令牌。
const captchaAction = "account"

func NewCaptcha(settings *SettingsStore) *Captcha {
	return &Captcha{
		settings: settings,
		client:   &http.Client{Timeout: 10 * time.Second},
		VerifyURLs: map[CaptchaType]string{
			CaptchaRecaptcha:   "https://www.google.com/recaptcha/api/siteverify",
			CaptchaRecaptchaV3: "https://www.google.com/recaptcha/api/siteverify",
			CaptchaTurnstile:   "https://challenges.cloudflare.com/turnstile/v0/siteverify",
		},
	}
}

// Check 未开启人机验证时直接通过。无法连接服务商时按未通过处理。
func (c *Captcha) Check(ctx context.Context, token, ip string) error {
	settings := c.settings.Get()
	s := settings.Safe
	if !s.CaptchaEnabled {
		return nil
	}
	if token == "" || len(token) > 8<<10 {
		return httpx.Invalid("请完成人机验证")
	}
	var secret Secret
	var minScore float64
	switch s.CaptchaType {
	case CaptchaRecaptcha:
		secret = s.RecaptchaSecretKey
	case CaptchaRecaptchaV3:
		secret, minScore = s.RecaptchaV3SecretKey, s.RecaptchaV3MinScore
	case CaptchaTurnstile:
		secret = s.TurnstileSecretKey
	default:
		panic("未知人机验证类型：" + string(s.CaptchaType))
	}
	result, err := c.verify(ctx, c.VerifyURLs[s.CaptchaType], url.Values{"secret": {string(secret)}, "response": {token}, "remoteip": {ip}})
	if err != nil {
		slog.WarnContext(ctx, "连接人机验证服务失败", "type", s.CaptchaType, "err", err)
	}
	passed := err == nil && result.Success
	if s.CaptchaType == CaptchaRecaptchaV3 {
		passed = passed && result.Score >= minScore && result.Action == captchaAction
	}
	// 站点密钥是公开的，没有在服务商处限制域名时，可以在其他网站上取得令牌
	if site, err := url.Parse(settings.Site.SiteURL); err == nil && site.Host != "" && passed {
		if passed = strings.EqualFold(result.Hostname, site.Hostname()); !passed {
			slog.WarnContext(ctx, "人机验证的域名与用户端网址不同", "hostname", result.Hostname)
		}
	}
	if !passed {
		return httpx.Invalid("人机验证未通过，请重试")
	}
	return nil
}

type captchaResult struct {
	Success bool    `json:"success"`
	Score   float64 `json:"score"`
	Action  string  `json:"action"`
	// Hostname 是访客完成验证的网站
	Hostname string `json:"hostname"`
}

func (c *Captcha) verify(ctx context.Context, address string, form url.Values) (result captchaResult, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(form.Encode()))
	if err != nil {
		return result, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.client.Do(req)
	if err != nil {
		return result, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return result, fmt.Errorf("服务商返回 %d", resp.StatusCode)
	}
	return result, json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&result)
}
