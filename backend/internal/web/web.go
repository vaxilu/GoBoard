// Package web 提供两端的页面和静态文件：用户端在根路径，管理端在系统设置的后台路径下。
package web

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"goboard/internal/service"
)

// Pages 处理页面请求，接口请求交给 api。
type Pages struct {
	settings *service.SettingsStore
	// config 返回写入用户端页面的站点配置，与公开的配置接口相同
	config      func(*service.Settings) any
	api         http.Handler
	user, admin fs.FS
}

// New 读取 dir 下 user 与 admin 两个目录中的构建产物。
func New(dir string, settings *service.SettingsStore, config func(*service.Settings) any, api http.Handler) (*Pages, error) {
	p := &Pages{settings, config, api, os.DirFS(filepath.Join(dir, "user")), os.DirFS(filepath.Join(dir, "admin"))}
	if _, err := p.userIndex(settings.Get(), ""); err != nil {
		return nil, fmt.Errorf("读取用户端页面失败：%w", err)
	}
	if _, err := p.adminIndex(settings.Get()); err != nil {
		return nil, fmt.Errorf("读取管理端页面失败：%w", err)
	}
	return p, nil
}

func (p *Pages) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s := p.settings.Get()
	path := strings.TrimPrefix(r.URL.Path, "/")
	first, rest, nested := strings.Cut(path, "/")
	switch first {
	case "api", "soga", "healthz", s.Subscribe.Path:
		p.api.ServeHTTP(w, r)
		return
	}

	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-cache")
	h.Set("Content-Security-Policy", adminPolicy)
	if s.Safe.SiteHostOnly && !s.AllowsHost(r.Host) {
		http.Error(w, "403 forbidden", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "405 method not allowed", http.StatusMethodNotAllowed)
		return
	}

	isAdminHost := s.Safe.AdminHost != "" && s.Safe.AllowsAdmin(r.Host)
	if s.Safe.AdminPath != "" && first == s.Safe.AdminPath && s.Safe.AllowsAdmin(r.Host) {
		if !nested {
			http.Redirect(w, r, "/"+first+"/", http.StatusFound)
			return
		}
		if !serveFile(w, r, p.admin, rest) {
			body, err := p.adminIndex(s)
			writeIndex(w, body, http.StatusOK, err)
		}
		return
	}
	// 用户端页面中有自定义 HTML，不能与后台同源
	if isAdminHost {
		http.NotFound(w, r)
		return
	}
	if serveFile(w, r, p.user, path) {
		return
	}
	// 不存在的地址仍返回用户端页面，由它转到首页；旧的后台路径与其他不存在的地址没有区别
	status := http.StatusNotFound
	if service.IsUserPage(first) {
		status = http.StatusOK
	}
	nonce := rand.Text()
	h.Set("Content-Security-Policy", userPolicy(s, nonce))
	body, err := p.userIndex(s, nonce)
	writeIndex(w, body, status, err)
}

// serveFile 返回构建产物中的文件，不是文件时返回 false，由调用方返回页面。
func serveFile(w http.ResponseWriter, r *http.Request, files fs.FS, name string) bool {
	asset := strings.HasPrefix(name, "assets/")
	if info, err := fs.Stat(files, name); err != nil || !info.Mode().IsRegular() || name == "index.html" {
		if asset {
			http.NotFound(w, r)
		}
		return asset
	}
	if asset {
		// 文件名包含内容的哈希
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	http.ServeFileFS(w, r, files, name)
	return true
}

func writeIndex(w http.ResponseWriter, body string, status int, err error) {
	if err != nil {
		slog.Error("读取页面失败", "err", err)
		http.Error(w, "500 internal server error", http.StatusInternalServerError)
		return
	}
	// 其中有随站点设置变化的内容和一次性的 nonce
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

var (
	userSlots  = regexp.MustCompile(`<html |<title>[^<]*</title>|<link rel="icon"[^>]*>`)
	adminLinks = regexp.MustCompile(`(src|href)="/`)
)

// checkBase 检查构建时没有指定 --base，否则页面引用的文件都不存在。
func checkBase(page []byte) error {
	if !bytes.Contains(page, []byte(`src="/assets/`)) {
		return errors.New("index.html 不正确，构建时不要指定 --base")
	}
	return nil
}

// userIndex 把站点名称、描述、图标、主题色和配置写进页面，首屏不需要等待接口。
func (p *Pages) userIndex(s *service.Settings, nonce string) (string, error) {
	page, err := fs.ReadFile(p.user, "index.html")
	if err != nil {
		return "", err
	}
	if err := checkBase(page); err != nil {
		return "", err
	}
	if len(userSlots.FindAll(page, -1)) != 3 {
		return "", errors.New("index.html 与当前版本不匹配")
	}
	// 编码后的 JSON 不含 < 和 >，不会提前结束 script 标签
	config, err := json.Marshal(p.config(s))
	if err != nil {
		return "", err
	}
	return userSlots.ReplaceAllStringFunc(string(page), func(slot string) string {
		switch {
		case strings.HasPrefix(slot, "<html"):
			return fmt.Sprintf(`<html data-theme="%s" `, s.Appearance.ThemeColor)
		case strings.HasPrefix(slot, "<title"):
			return fmt.Sprintf(`<title>%s</title><meta name="description" content="%s" /><script type="application/json" id="site-config" nonce="%s">%s</script>`,
				html.EscapeString(s.Site.Name), html.EscapeString(s.Site.Description), nonce, config)
		case s.Site.LogoURL != "":
			return fmt.Sprintf(`<link rel="icon" href="%s" />`, html.EscapeString(s.Site.LogoURL))
		default:
			return slot
		}
	}), nil
}

// adminIndex 把页面引用的文件指向后台路径，其余文件之间使用相对地址。
func (p *Pages) adminIndex(s *service.Settings) (string, error) {
	page, err := fs.ReadFile(p.admin, "index.html")
	if err != nil {
		return "", err
	}
	if err := checkBase(page); err != nil {
		return "", err
	}
	return adminLinks.ReplaceAllString(string(page), `$1="/`+s.Safe.AdminPath+`/`), nil
}
