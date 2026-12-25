package web

import (
	"strings"

	"goboard/internal/service"
)

// policy 是一份 CSP 在默认规则之外放行的来源。
type policy struct {
	scripts, frames, connects []string
	// origins 用于脚本、样式、框架、请求、字体和音视频
	origins []string
}

// adminPolicy 只执行自身的脚本。
var adminPolicy = policy{}.String()

// userPolicy 返回用户端的 CSP，只放行当前设置用到的来源。
func userPolicy(s *service.Settings, nonce string) string {
	var p policy
	if s.Safe.CaptchaEnabled {
		switch s.Safe.CaptchaType {
		case service.CaptchaTurnstile:
			p.scripts = []string{"https://challenges.cloudflare.com"}
			p.frames = []string{"https://challenges.cloudflare.com"}
		case service.CaptchaRecaptcha, service.CaptchaRecaptchaV3:
			p.scripts = []string{"https://www.recaptcha.net/recaptcha/", "https://www.gstatic.com/recaptcha/", "https://www.gstatic.cn/recaptcha/"}
			p.frames = []string{"https://www.recaptcha.net/recaptcha/"}
			p.connects = []string{"https://www.recaptcha.net/recaptcha/"}
		}
	}
	if s.Appearance.CustomHTML != "" {
		// 自定义 HTML 中的脚本由前端加上 nonce 后执行，它们再加载的内容受来源限制
		p.scripts = append(p.scripts, "'nonce-"+nonce+"'")
		p.origins = s.Appearance.ExternalOrigins
		for _, origin := range p.origins {
			// https 来源不包括 WebSocket
			p.connects = append(p.connects, "wss://"+strings.TrimPrefix(origin, "https://"))
		}
	}
	return p.String()
}

func (p policy) String() string {
	allow := func(directive string, sources ...[]string) string {
		for _, list := range sources {
			for _, source := range list {
				directive += " " + source
			}
		}
		return directive
	}
	return strings.Join([]string{
		"default-src 'self'",
		allow("script-src 'self'", p.scripts, p.origins),
		allow("style-src 'self' 'unsafe-inline'", p.origins),
		// 图片不能执行代码，公告、文档和图标可以使用任意 https 图片
		"img-src 'self' data: https:",
		allow("font-src 'self'", p.origins),
		allow("media-src 'self'", p.origins),
		allow("connect-src 'self'", p.connects, p.origins),
		allow("frame-src 'self'", p.frames, p.origins),
		"object-src 'none'",
		"base-uri 'none'",
		"frame-ancestors 'none'",
	}, "; ")
}
