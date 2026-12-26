package service

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/node"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// Settings 是全部系统设置，每个字段是一组，对应 setting 表的一行。
type Settings struct {
	Site       SiteSettings       `json:"site"`
	Safe       SafeSettings       `json:"safe"`
	Subscribe  SubscribeSettings  `json:"subscribe"`
	Invite     InviteSettings     `json:"invite"`
	Server     ServerSettings     `json:"server"`
	Email      EmailSettings      `json:"email"`
	Telegram   TelegramSettings   `json:"telegram"`
	App        AppSettings        `json:"app"`
	Appearance AppearanceSettings `json:"appearance"`
	Backup     BackupSettings     `json:"backup"`
}

type SiteSettings struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// SiteURL 是用户端网址，节点通过它对接，也用于邮件和支付回调，未设置时为空
	SiteURL string `json:"site_url"`
	// SubscribeURLs 是订阅地址使用的网址，为空时使用用户端网址。域名中的 [1-100] 和 [uuid] 替换成随用户而定的数字和 UUID
	SubscribeURLs       []string `json:"subscribe_urls"`
	LogoURL             string   `json:"logo_url"`
	TosURL              string   `json:"tos_url"`
	RegistrationEnabled bool     `json:"registration_enabled"`
	// ForceHTTPS 使没有设置网址时按当前域名拼出的订阅地址也使用 https，设置的网址本身只接受 https
	ForceHTTPS bool `json:"force_https"`
	// TrialPlanID 是新用户的试用套餐，nil 表示不提供
	TrialPlanID *int64 `json:"trial_plan_id"`
	// 试用时长是 TrialHours 与 TrialMinutes 之和
	TrialHours          int32  `json:"trial_hours"`
	TrialMinutes        int32  `json:"trial_minutes"`
	Currency            string `json:"currency"`
	CurrencySymbol      string `json:"currency_symbol"`
	TicketMustWaitReply bool   `json:"ticket_must_wait_reply"`
}

type CaptchaType string

const (
	CaptchaRecaptcha   CaptchaType = "recaptcha"
	CaptchaRecaptchaV3 CaptchaType = "recaptcha_v3"
	CaptchaTurnstile   CaptchaType = "turnstile"
)

type SafeSettings struct {
	EmailVerificationEnabled bool `json:"email_verification_enabled"`
	// EmailAliasBlocked 拒绝用别名（如 a+b@、a.b@gmail.com）重复注册
	EmailAliasBlocked           bool     `json:"email_alias_blocked"`
	EmailSuffixWhitelistEnabled bool     `json:"email_suffix_whitelist_enabled"`
	EmailSuffixWhitelist        []string `json:"email_suffix_whitelist"`
	LoginByMailLink             bool     `json:"login_by_mail_link"`
	// SiteHostOnly 只允许通过 site_url 的域名和 AdminHost 打开两端页面，不影响接口
	SiteHostOnly bool `json:"site_host_only"`
	// AdminHost 是后台专用的主机名，管理端的页面和接口只在这里响应，用户端页面不在这里提供，为空时不限制。
	// 自定义 HTML 能读取同域名下的后台登录令牌，只有分开域名才能隔离
	AdminHost string `json:"admin_host"`
	// AdminPath 是管理端的访问路径，保存时为空则随机生成
	AdminPath string `json:"admin_path"`

	CaptchaEnabled       bool        `json:"captcha_enabled"`
	CaptchaType          CaptchaType `json:"captcha_type"`
	RecaptchaSiteKey     string      `json:"recaptcha_site_key"`
	RecaptchaSecretKey   Secret      `json:"recaptcha_secret_key"`
	RecaptchaV3SiteKey   string      `json:"recaptcha_v3_site_key"`
	RecaptchaV3SecretKey Secret      `json:"recaptcha_v3_secret_key"`
	RecaptchaV3MinScore  float64     `json:"recaptcha_v3_min_score"`
	TurnstileSiteKey     string      `json:"turnstile_site_key"`
	TurnstileSecretKey   Secret      `json:"turnstile_secret_key"`

	RegisterLimitEnabled bool  `json:"register_limit_enabled"`
	RegisterLimitCount   int32 `json:"register_limit_count"`
	RegisterLimitMinutes int32 `json:"register_limit_minutes"`
	PasswordLimitEnabled bool  `json:"password_limit_enabled"`
	PasswordLimitCount   int32 `json:"password_limit_count"`
	PasswordLimitMinutes int32 `json:"password_limit_minutes"`
}

type SubscribeSettings struct {
	// Path 是订阅地址的第一段路径
	Path string `json:"path"`
	// DefaultResetMethod 用于重置方式为 system 的套餐
	DefaultResetMethod   ResetMethod `json:"default_reset_method"`
	PlanChangeEnabled    bool        `json:"plan_change_enabled"`
	SurplusEnabled       bool        `json:"surplus_enabled"`
	ResetOnRenewal       bool        `json:"reset_on_renewal"`
	ResetOnPlanChange    bool        `json:"reset_on_plan_change"`
	ShowInfoNodes        bool        `json:"show_info_nodes"`
	ShowProtocolInName   bool        `json:"show_protocol_in_name"`
	ShowTagsInName       bool        `json:"show_tags_in_name"`
	DefaultRemindExpire  bool        `json:"default_remind_expire"`
	DefaultRemindTraffic bool        `json:"default_remind_traffic"`
}

type InviteSettings struct {
	InviteRequired bool  `json:"invite_required"`
	CodeLimit      int32 `json:"code_limit"`
	CodeReusable   bool  `json:"code_reusable"`
	CommissionRate int32 `json:"commission_rate"`
	// CommissionFirstOrderOnly 是用户返佣方式为 system 时的规则
	CommissionFirstOrderOnly bool `json:"commission_first_order_only"`
	CommissionAutoConfirm    bool `json:"commission_auto_confirm"`
	// WithdrawEnabled 关闭后佣金直接发放到余额
	WithdrawEnabled bool     `json:"withdraw_enabled"`
	WithdrawMin     int64    `json:"withdraw_min"`
	WithdrawMethods []string `json:"withdraw_methods"`

	DistributionEnabled bool  `json:"distribution_enabled"`
	DistributionRateL1  int32 `json:"distribution_rate_l1"`
	DistributionRateL2  int32 `json:"distribution_rate_l2"`
	DistributionRateL3  int32 `json:"distribution_rate_l3"`
}

type ServerSettings struct {
	// NodeKey 是全部节点对接时使用的密钥，保存时为空则随机生成
	NodeKey      Secret `json:"node_key"`
	PullInterval int32  `json:"pull_interval"`
	PushInterval int32  `json:"push_interval"`
}

type EmailEncryption string

const (
	EmailPlain    EmailEncryption = "none"
	EmailTLS      EmailEncryption = "tls"
	EmailStartTLS EmailEncryption = "starttls"
)

type EmailSettings struct {
	// Host 为空表示未配置发件服务器
	Host          string          `json:"host"`
	Port          int32           `json:"port"`
	Encryption    EmailEncryption `json:"encryption"`
	Username      string          `json:"username"`
	Password      Secret          `json:"password"`
	FromAddress   string          `json:"from_address"`
	RemindEnabled bool            `json:"remind_enabled"`
}

type TelegramSettings struct {
	BotEnabled bool   `json:"bot_enabled"`
	BotToken   Secret `json:"bot_token"`
	// WebhookURL 为空时使用用户端网址
	WebhookURL           string `json:"webhook_url"`
	DiscussLink          string `json:"discuss_link"`
	TicketNotifyEnabled  bool   `json:"ticket_notify_enabled"`
	PaymentNotifyEnabled bool   `json:"payment_notify_enabled"`
	// ServerNotifyEnabled 在节点长时间离线和恢复时通知
	ServerNotifyEnabled bool `json:"server_notify_enabled"`
	// WelcomeText 是 /start 的开头，HelpText 是命令说明，都是纯文本，提交空串时恢复默认内容
	WelcomeText string `json:"welcome_text"`
	HelpText    string `json:"help_text"`
	// GroupIDs 是由机器人审批入群申请的群组，为空时不审批
	GroupIDs []string `json:"group_ids"`
}

type AppSettings struct {
	WindowsVersion     string `json:"windows_version"`
	WindowsDownloadURL string `json:"windows_download_url"`
	MacOSVersion       string `json:"macos_version"`
	MacOSDownloadURL   string `json:"macos_download_url"`
	AndroidVersion     string `json:"android_version"`
	AndroidDownloadURL string `json:"android_download_url"`
}

type ThemeColor string

const (
	ThemeDefault  ThemeColor = "default"
	ThemeBlue     ThemeColor = "blue"
	ThemeDarkBlue ThemeColor = "darkblue"
	ThemeBlack    ThemeColor = "black"
	ThemeGreen    ThemeColor = "green"
)

func (c ThemeColor) valid() bool {
	switch c {
	case ThemeDefault, ThemeBlue, ThemeDarkBlue, ThemeBlack, ThemeGreen:
		return true
	default:
		return false
	}
}

type AppearanceSettings struct {
	AllowCustomTheme bool       `json:"allow_custom_theme"`
	ThemeColor       ThemeColor `json:"theme_color"`
	BackgroundURL    string     `json:"background_url"`
	// CustomHTML 插入用户端页面底部，其中的脚本会执行
	CustomHTML string `json:"custom_html"`
	// ExternalOrigins 是自定义 HTML 可以加载内容的来源，形如 https://*.example.com
	ExternalOrigins []string `json:"external_origins"`
}

func defaultSettings() *Settings {
	return &Settings{
		Site: SiteSettings{Name: "GoBoard", SubscribeURLs: []string{}, TrialHours: 1, Currency: "CNY", CurrencySymbol: "¥"},
		Safe: SafeSettings{
			EmailSuffixWhitelist: []string{"gmail.com", "outlook.com", "hotmail.com", "yahoo.com", "icloud.com", "qq.com", "163.com", "126.com", "foxmail.com"},
			CaptchaType:          CaptchaRecaptcha, RecaptchaV3MinScore: 0.5,
			RegisterLimitCount: 3, RegisterLimitMinutes: 60,
			PasswordLimitEnabled: true, PasswordLimitCount: 5, PasswordLimitMinutes: 60,
		},
		Subscribe: SubscribeSettings{
			Path: "s", DefaultResetMethod: ResetMonthlyFirst, PlanChangeEnabled: true, SurplusEnabled: true,
			DefaultRemindExpire: true, DefaultRemindTraffic: true,
		},
		Invite: InviteSettings{
			CodeLimit: 5, CommissionRate: 10, CommissionFirstOrderOnly: true, CommissionAutoConfirm: true,
			WithdrawEnabled: true, WithdrawMin: 10000, WithdrawMethods: []string{"支付宝", "USDT", "PayPal"},
		},
		Server: ServerSettings{PullInterval: 60, PushInterval: 60},
		Email:  EmailSettings{Port: 465, Encryption: EmailTLS},
		Telegram: TelegramSettings{
			TicketNotifyEnabled: true, PaymentNotifyEnabled: true, ServerNotifyEnabled: true,
			WelcomeText: defaultTelegramWelcome, HelpText: defaultTelegramHelp, GroupIDs: []string{},
		},
		Appearance: AppearanceSettings{ThemeColor: "#4F46E5", AllowCustomTheme: true, ExternalOrigins: []string{}},
		Backup:     BackupSettings{Time: "03:30", Keep: 7},
	}
}

// SubscribeURL 返回订阅令牌对应的完整地址，没有设置网址时返回空串。
// 网址和占位由令牌的哈希决定，同一用户每次得到的地址相同，也无法从域名反推令牌。
func (s *Settings) SubscribeURL(token string) string {
	origin := s.Site.SiteURL
	sum := sha256.Sum256([]byte(token))
	if n := len(s.Site.SubscribeURLs); n > 0 {
		origin = expandOrigin(s.Site.SubscribeURLs[binary.BigEndian.Uint32(sum[16:])%uint32(n)], sum)
	}
	if origin == "" {
		return ""
	}
	return origin + s.SubscribePath(token)
}

// SubscribePath 返回订阅地址中域名之后的部分。
func (s *Settings) SubscribePath(token string) string { return "/" + s.Subscribe.Path + "/" + token }

var originPlaceholder = regexp.MustCompile(`\[(?:uuid|([0-9]{1,6})-([0-9]{1,6}))\]`)

// expandRange 把占位换成范围的一端，end 为 1 或 2。
func expandRange(origin string, end int) string {
	return originPlaceholder.ReplaceAllStringFunc(origin, func(s string) string {
		return cmp.Or(originPlaceholder.FindStringSubmatch(s)[end], uuid.Nil.String())
	})
}

// expandOrigin 替换订阅网址中的 [1-100] 和 [uuid]。
func expandOrigin(origin string, sum [32]byte) string {
	return originPlaceholder.ReplaceAllStringFunc(origin, func(s string) string {
		m := originPlaceholder.FindStringSubmatch(s)
		if m[1] == "" {
			return uuid.UUID(sum[:16]).String()
		}
		from, _ := strconv.Atoi(m[1])
		to, _ := strconv.Atoi(m[2])
		return strconv.Itoa(from + int(binary.BigEndian.Uint32(sum[20:])%uint32(max(to-from, 0)+1)))
	})
}

// AllowsHost 判断开启 SiteHostOnly 时能否通过请求头 Host 打开页面。
func (s *Settings) AllowsHost(host string) bool {
	return matchesHost(host, s.Site.hostname()) || (s.Safe.AdminHost != "" && s.Safe.AllowsAdmin(host))
}

// AllowsAdmin 判断能否通过请求头 Host 访问管理端。
func (s *SafeSettings) AllowsAdmin(host string) bool {
	return s.AdminHost == "" || matchesHost(host, s.AdminHost)
}

// hostname 返回用户端网址的主机名，未设置时为空。
func (s *SiteSettings) hostname() string { return hostname(s.SiteURL) }

func hostname(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// matchesHost 判断请求头 Host 的主机名是否为 name，忽略端口、大小写和末尾的点。
func matchesHost(host, name string) bool {
	return strings.EqualFold(strings.TrimSuffix((&url.URL{Host: host}).Hostname(), "."), name)
}

// CheckAdminAccess 检查修改设置后仍能用当前的域名打开后台，避免管理员把自己关在外面。hosted 表示页面由本程序提供。
func (s *Settings) CheckAdminAccess(old *Settings, host string, hosted bool) error {
	changed := s.Safe.AdminHost != old.Safe.AdminHost
	if changed && !s.Safe.AllowsAdmin(host) {
		switch {
		case old.Safe.AdminHost != "":
			return httpx.Invalid("更换后台域名需要先清空并保存，再用新域名打开后台填写")
		case hosted && old.Safe.SiteHostOnly:
			return httpx.Invalid("请先关闭“只允许通过用户端网址访问”，再用后台域名打开后台填写")
		default:
			return httpx.Invalid("请先用后台域名打开后台，再填写后台域名")
		}
	}
	changed = changed || s.Safe.SiteHostOnly != old.Safe.SiteHostOnly || s.Site.SiteURL != old.Site.SiteURL
	if !hosted || !s.Safe.SiteHostOnly || !changed || s.AllowsHost(host) {
		return nil
	}
	if old.Safe.SiteHostOnly {
		return httpx.Invalid("请先关闭“只允许通过用户端网址访问”，再修改")
	}
	return httpx.Invalid("只允许通过用户端网址访问时，需要先用该网址打开后台再修改")
}

// settingsGroup 的 normalize 整理并校验一组设置，只涉及本组的字段。
type settingsGroup interface{ normalize() error }

// Group 返回名称对应的一组设置的指针，名称不存在时返回 nil。
func (s *Settings) Group(name string) any {
	if g := s.group(name); g != nil {
		return g
	}
	return nil
}

func (s *Settings) group(name string) settingsGroup {
	switch name {
	case "site":
		return &s.Site
	case "safe":
		return &s.Safe
	case "subscribe":
		return &s.Subscribe
	case "invite":
		return &s.Invite
	case "server":
		return &s.Server
	case "email":
		return &s.Email
	case "telegram":
		return &s.Telegram
	case "app":
		return &s.App
	case "appearance":
		return &s.Appearance
	case "backup":
		return &s.Backup
	default:
		return nil
	}
}

// validateGroups 校验涉及多组的约束。
func (s *Settings) validateGroups() error {
	if strings.EqualFold(s.Subscribe.Path, s.Safe.AdminPath) {
		return httpx.Invalid("订阅路径不能与后台路径相同")
	}
	if s.Safe.SiteHostOnly && s.Site.SiteURL == "" {
		return httpx.Invalid("只允许通过站点域名访问时，用户端网址不能为空")
	}
	if s.Safe.AdminHost != "" && s.Safe.AdminHost == s.Site.hostname() {
		return httpx.Invalid("后台域名不能与用户端网址的域名相同")
	}
	if s.Email.Host == "" && (s.Safe.EmailVerificationEnabled || s.Safe.LoginByMailLink || s.Email.RemindEnabled) {
		return httpx.Invalid("开启邮箱验证、邮件登录或邮件提醒时，发件服务器不能为空")
	}
	if s.Site.SiteURL == "" && (s.Safe.LoginByMailLink || s.Email.RemindEnabled) {
		return httpx.Invalid("开启邮件登录或邮件提醒时，用户端网址不能为空")
	}
	return nil
}

func (s *Settings) clone() (*Settings, error) {
	b, err := marshalStored(s)
	if err != nil {
		return nil, err
	}
	out := new(Settings)
	return out, json.Unmarshal(b, out)
}

func (s *SiteSettings) normalize() (err error) {
	if s.Name, err = normalizeName(s.Name); err != nil {
		return err
	}
	if err := normalizeText("站点描述", &s.Description, 500); err != nil {
		return err
	}
	if !normalizeOrigin(&s.SiteURL) {
		return httpx.Invalid("用户端网址格式应为 https://域名")
	}
	if len(s.SubscribeURLs) > 20 {
		return httpx.Invalid("订阅网址最多 20 个")
	}
	for i := range s.SubscribeURLs {
		origin := &s.SubscribeURLs[i]
		*origin = strings.ToLower(strings.TrimRight(strings.TrimSpace(*origin), "/"))
		for _, m := range originPlaceholder.FindAllStringSubmatch(*origin, -1) {
			from, _ := strconv.Atoi(m[1])
			to, _ := strconv.Atoi(m[2])
			if to < from {
				return httpx.Invalid("订阅网址中的数字范围不正确")
			}
		}
		// 最小和最大的取值都有效时，中间的取值也有效
		if !validOrigin(expandRange(*origin, 1)) || !validOrigin(expandRange(*origin, 2)) {
			return httpx.Invalid("订阅网址格式应为 https://域名")
		}
	}
	s.SubscribeURLs = orEmpty(s.SubscribeURLs)
	if err := normalizeImageURL("站点图标", &s.LogoURL); err != nil {
		return err
	}
	if err := normalizeURL("服务条款", &s.TosURL); err != nil {
		return err
	}
	if s.Currency = strings.TrimSpace(s.Currency); !currencyPattern.MatchString(s.Currency) {
		return httpx.Invalid("货币代码应为 3 到 5 个大写字母")
	}
	if err := normalizeText("货币符号", &s.CurrencySymbol, 8); err != nil {
		return err
	}
	if err := firstError(inRange("试用小时数", int64(s.TrialHours), 0, 8760), inRange("试用分钟数", int64(s.TrialMinutes), 0, 59)); err != nil {
		return err
	}
	if s.TrialPlanID != nil && s.trialPeriod() == 0 {
		return httpx.Invalid("试用时长至少为 1 分钟")
	}
	return nil
}

// trialPeriod 返回新用户的试用时长。
func (s *SiteSettings) trialPeriod() time.Duration {
	return time.Duration(s.TrialHours)*time.Hour + time.Duration(s.TrialMinutes)*time.Minute
}

var (
	currencyPattern = regexp.MustCompile(`^[A-Z]{3,5}$`)
	pathPattern     = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

func (s *SafeSettings) normalize() error {
	if s.AdminPath == "" {
		s.AdminPath = strings.ToLower(rand.Text()[:16])
	}
	if len(s.AdminPath) < 8 || !pathPattern.MatchString(s.AdminPath) {
		return httpx.Invalid("后台路径应为 8 到 64 位字母、数字、下划线或连字符")
	}
	if reservedPath(s.AdminPath) {
		return httpx.Invalid("后台路径不能与现有页面重复")
	}
	if s.AdminHost = asciiDomain(strings.ToLower(strings.TrimSpace(s.AdminHost))); s.AdminHost != "" && !node.ValidHost(s.AdminHost) {
		return httpx.Invalid("后台域名应为域名或 IP，不包含 https:// 和端口")
	}
	if len(s.EmailSuffixWhitelist) > 200 {
		return httpx.Invalid("邮箱后缀最多 200 个")
	}
	for i, suffix := range s.EmailSuffixWhitelist {
		suffix = asciiDomain(strings.ToLower(strings.TrimSpace(suffix)))
		if !node.ValidHost(suffix) {
			return httpx.Invalidf("邮箱后缀不正确：%s", suffix)
		}
		s.EmailSuffixWhitelist[i] = suffix
	}
	s.EmailSuffixWhitelist = orEmpty(s.EmailSuffixWhitelist)
	if s.EmailSuffixWhitelistEnabled && len(s.EmailSuffixWhitelist) == 0 {
		return httpx.Invalid("开启邮箱后缀白名单时至少填写一个后缀")
	}
	for _, key := range []*string{&s.RecaptchaSiteKey, &s.RecaptchaV3SiteKey, &s.TurnstileSiteKey} {
		if err := normalizeText("站点密钥", key, 256); err != nil {
			return err
		}
	}
	var configured bool
	switch s.CaptchaType {
	case CaptchaRecaptcha:
		configured = s.RecaptchaSiteKey != "" && s.RecaptchaSecretKey != ""
	case CaptchaRecaptchaV3:
		configured = s.RecaptchaV3SiteKey != "" && s.RecaptchaV3SecretKey != ""
	case CaptchaTurnstile:
		configured = s.TurnstileSiteKey != "" && s.TurnstileSecretKey != ""
	default:
		return httpx.Invalid("人机验证类型不正确")
	}
	if s.CaptchaEnabled && !configured {
		return httpx.Invalid("开启人机验证前需要填写所选类型的站点密钥和密钥")
	}
	if s.RecaptchaV3MinScore < 0 || s.RecaptchaV3MinScore > 1 {
		return httpx.Invalid("最低分数应在 0 到 1 之间")
	}
	return firstError(
		inRange("注册次数限制", int64(s.RegisterLimitCount), 1, 10_000),
		inRange("注册限制时长", int64(s.RegisterLimitMinutes), 1, 10_080),
		inRange("密码错误次数限制", int64(s.PasswordLimitCount), 1, 10_000),
		inRange("密码错误限制时长", int64(s.PasswordLimitMinutes), 1, 10_080),
	)
}

// CaptchaSiteKey 返回所选验证码类型的站点公钥。
func (s *SafeSettings) CaptchaSiteKey() string {
	switch s.CaptchaType {
	case CaptchaRecaptcha:
		return s.RecaptchaSiteKey
	case CaptchaRecaptchaV3:
		return s.RecaptchaV3SiteKey
	case CaptchaTurnstile:
		return s.TurnstileSiteKey
	default:
		panic("未知人机验证类型：" + string(s.CaptchaType))
	}
}

// apiPaths 是后端接口和静态文件占用的第一段路径。
var apiPaths = []string{"api", "soga", "healthz", "assets", "admin"}

// userPages 是用户端页面的第一段路径，与 front/apps/user/src/App.tsx 一致，由测试检查。
var userPages = []string{"", "login", "logout", "register", "forgot-password", "mail-login", "servers", "account", "notices", "knowledge", "tickets", "plans", "orders", "invites", "gift-cards", "traffic"}

// IsUserPage 判断第一段路径是否属于用户端页面。
func IsUserPage(first string) bool { return slices.Contains(userPages, first) }

func reservedPath(path string) bool {
	path = strings.ToLower(path)
	return slices.Contains(apiPaths, path) || IsUserPage(path)
}

func (s *SubscribeSettings) normalize() error {
	if !pathPattern.MatchString(s.Path) || reservedPath(s.Path) {
		return httpx.Invalid("订阅路径只能包含字母、数字、下划线和连字符，且不能与现有页面重复")
	}
	if !s.DefaultResetMethod.valid() || s.DefaultResetMethod == ResetSystem {
		return httpx.Invalid("流量重置方式不正确")
	}
	return nil
}

func (s *InviteSettings) normalize() error {
	if len(s.WithdrawMethods) > 20 {
		return httpx.Invalid("提现方式最多 20 个")
	}
	for i, method := range s.WithdrawMethods {
		method, err := normalizeName(method)
		if err != nil {
			return err
		}
		s.WithdrawMethods[i] = method
	}
	s.WithdrawMethods = orEmpty(s.WithdrawMethods)
	if s.WithdrawEnabled && len(s.WithdrawMethods) == 0 {
		return httpx.Invalid("开启提现时至少填写一种提现方式")
	}
	if s.WithdrawMin < 0 || s.WithdrawMin > billing.MaxAmount {
		return httpx.Invalid("最低提现金额不正确")
	}
	if err := firstError(
		inRange("邀请码数量上限", int64(s.CodeLimit), 0, 1000),
		inRange("佣金比例", int64(s.CommissionRate), 0, 100),
		inRange("一级分销比例", int64(s.DistributionRateL1), 0, 100),
		inRange("二级分销比例", int64(s.DistributionRateL2), 0, 100),
		inRange("三级分销比例", int64(s.DistributionRateL3), 0, 100),
	); err != nil {
		return err
	}
	if s.DistributionRateL1+s.DistributionRateL2+s.DistributionRateL3 > 100 {
		return httpx.Invalid("三级分销比例之和不能超过 100%")
	}
	if s.DistributionEnabled && !s.hasShares() {
		return httpx.Invalid("开启三级分销时，三级比例之和必须大于 0")
	}
	return nil
}

func (s *ServerSettings) normalize() error {
	if s.NodeKey == "" {
		s.NodeKey = Secret(rand.Text())
	}
	if len(s.NodeKey) < 16 || !pathPattern.MatchString(string(s.NodeKey)) {
		return httpx.Invalid("对接密钥应为 16 到 64 位字母、数字、下划线或连字符")
	}
	return firstError(
		inRange("节点拉取间隔", int64(s.PullInterval), 10, 3600),
		inRange("节点上报间隔", int64(s.PushInterval), 10, 3600),
	)
}

func (s *EmailSettings) destination() destination {
	return destination{httpx.Term("服务器地址"), s.Host, []boundSecret{{httpx.Term("密码"), &s.Password}}}
}

func (s *EmailSettings) normalize() error {
	if s.Host = strings.TrimSpace(s.Host); s.Host != "" && !node.ValidHost(s.Host) {
		return httpx.Invalid("邮件服务器应为域名或 IP")
	}
	switch s.Encryption {
	case EmailPlain, EmailTLS, EmailStartTLS:
	default:
		return httpx.Invalid("邮件加密方式不正确")
	}
	if err := normalizeText("邮箱用户名", &s.Username, 254); err != nil {
		return err
	}
	if s.FromAddress != "" {
		address, err := normalizeEmail(s.FromAddress)
		if err != nil {
			return httpx.Invalid("发件地址格式不正确")
		}
		s.FromAddress = address
	}
	if s.Host != "" && s.FromAddress == "" {
		return httpx.Invalid("请填写发件地址")
	}
	return inRange("邮件服务器端口", int64(s.Port), 1, 65535)
}

const (
	defaultTelegramWelcome = "欢迎使用，在这里可以查看流量和获取订阅地址。"
	defaultTelegramHelp    = "可用命令：\n/bind 绑定码 绑定账号\n/traffic 查看流量\n/getlatesturl 获取订阅地址\n/unbind 解除绑定"
	maxTelegramText        = 1000
)

var telegramGroupPattern = regexp.MustCompile(`^-[1-9][0-9]{0,15}$`)

func (s *TelegramSettings) normalize() error {
	if s.BotEnabled && s.BotToken == "" {
		return httpx.Invalid("开启 Telegram 机器人前需要填写令牌")
	}
	if !normalizeOrigin(&s.WebhookURL) {
		return httpx.Invalid("Webhook 网址格式应为 https://域名")
	}
	for _, text := range []*string{&s.WelcomeText, &s.HelpText} {
		*text = strings.TrimSpace(strings.ReplaceAll(*text, "\r\n", "\n"))
		if utf8.RuneCountInString(*text) > maxTelegramText {
			return httpx.Invalidf("机器人的欢迎语和帮助文本不能超过 %d 个字符", maxTelegramText)
		}
	}
	s.WelcomeText, s.HelpText = cmp.Or(s.WelcomeText, defaultTelegramWelcome), cmp.Or(s.HelpText, defaultTelegramHelp)
	if len(s.GroupIDs) > 20 {
		return httpx.Invalid("群组最多 20 个")
	}
	for i := range s.GroupIDs {
		if s.GroupIDs[i] = strings.TrimSpace(s.GroupIDs[i]); !telegramGroupPattern.MatchString(s.GroupIDs[i]) {
			return httpx.Invalid("群组 ID 应为负整数，如 -1001234567890")
		}
	}
	s.GroupIDs = orEmpty(s.GroupIDs)
	return normalizeURL("讨论群链接", &s.DiscussLink)
}

func (s *AppSettings) normalize() error {
	for _, version := range []*string{&s.WindowsVersion, &s.MacOSVersion, &s.AndroidVersion} {
		if err := normalizeText("客户端版本", version, 32); err != nil {
			return err
		}
	}
	return firstError(
		normalizeURL("客户端下载地址", &s.WindowsDownloadURL),
		normalizeURL("客户端下载地址", &s.MacOSDownloadURL),
		normalizeURL("客户端下载地址", &s.AndroidDownloadURL),
	)
}

var hexThemeColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (s *AppearanceSettings) normalize() error {
	if !s.ThemeColor.valid() && !hexThemeColor.MatchString(string(s.ThemeColor)) {
		return httpx.Invalid("主题色不正确")
	}
	if len(s.CustomHTML) > 64<<10 {
		return httpx.Invalid("自定义 HTML 不能超过 64 KB")
	}
	if len(s.ExternalOrigins) > 50 {
		return httpx.Invalid("外部来源最多 50 个")
	}
	for i := range s.ExternalOrigins {
		// 写进 CSP，通配符只能代替最左边的子域名，且不能覆盖整个顶级域名
		origin := &s.ExternalOrigins[i]
		valid := normalizeOrigin(origin)
		if host, wildcard := strings.CutPrefix(*origin, "https://*."); wildcard {
			valid = strings.Contains(host, ".") && validOrigin("https://"+host)
		}
		if !valid || !strings.HasPrefix(*origin, "https://") {
			return httpx.Invalid("外部来源格式应为 https://域名 或 https://*.域名")
		}
	}
	s.ExternalOrigins = orEmpty(s.ExternalOrigins)
	return normalizeImageURL("背景图", &s.BackgroundURL)
}

func inRange(label httpx.Term, v, low, high int64) error {
	if v < low || v > high {
		return httpx.Invalidf("%s应在 %d 到 %d 之间", label, low, high)
	}
	return nil
}

func normalizeText(label httpx.Term, s *string, maxLength int) error {
	*s = strings.TrimSpace(*s)
	if utf8.RuneCountInString(*s) > maxLength || strings.ContainsFunc(*s, node.Unprintable) {
		return httpx.Invalidf("%s不能超过 %d 个字符，且不能换行", label, maxLength)
	}
	return nil
}

// normalizeURL 校验并规范化网址，空串表示未设置。
func normalizeURL(label httpx.Term, s *string) error {
	if u := parseURL(s); u == nil || (u.Scheme != "https" && u.Scheme != "http") {
		return httpx.Invalidf("%s应为 http 或 https 网址，且不能包含引号、括号、反斜杠和空格", label)
	}
	return nil
}

// normalizeImageURL 与 normalizeURL 相同，但要求 https：浏览器会拦截 https 页面中的 http 图片。
func normalizeImageURL(label httpx.Term, s *string) error {
	if u := parseURL(s); u == nil || !secureURL(u) {
		return httpx.Invalidf("%s应为 https 网址，且不能包含引号、括号、反斜杠和空格", label)
	}
	return nil
}

// parseURL 规范化网址，格式不正确时返回 nil。这些网址会写进页面属性和 CSS，不允许能截断它们的字符。
// 空串表示未设置，视为正确的 https 网址。
func parseURL(s *string) *url.URL {
	*s = strings.TrimSpace(*s)
	if *s == "" {
		return &url.URL{Scheme: "https"}
	}
	u, err := url.Parse(*s)
	if err != nil || u.User != nil || !node.ValidHost(u.Hostname()) ||
		strings.ContainsAny(*s, "\"'`()[]{}<>\\") || strings.ContainsFunc(*s, unicode.IsSpace) || len(u.String()) > 2048 {
		return nil
	}
	u.Host = strings.ToLower(u.Host)
	*s = u.String()
	return u
}

// secureURL 要求 https，仅本机调试可用 http。
func secureURL(u *url.URL) bool {
	return u.Scheme == "https" || (u.Scheme == "http" && u.Hostname() == "localhost")
}

// normalizeOrigin 规范化 https://域名 形式的网址，返回是否正确。空串表示未设置，视为正确。
func normalizeOrigin(s *string) bool {
	*s = strings.ToLower(strings.TrimRight(strings.TrimSpace(*s), "/"))
	return *s == "" || validOrigin(*s)
}

func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// orEmpty 使空列表在接口中返回 []，而不是 null。
func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// validOrigin 要求 https：节点密钥和用户凭据都经这些网址传输。仅本机调试可用 http。
func validOrigin(s string) bool {
	u, err := url.Parse(s)
	if err != nil || s != u.Scheme+"://"+u.Host || !node.ValidHost(u.Hostname()) || strings.HasSuffix(u.Host, ":") {
		return false
	}
	if port := u.Port(); port != "" {
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return false
		}
	}
	return secureURL(u)
}

// SettingsStore 在内存中保存全部设置的快照，修改时同步更新数据库。
type SettingsStore struct {
	store   *store.Store
	current atomic.Pointer[Settings]
	// 修改逐个进行，避免两组同时修改时互相覆盖快照
	mu sync.Mutex
	// hosted 表示页面由本程序提供，后台路径等设置才能生效
	hosted atomic.Bool
}

func NewSettingsStore(ctx context.Context, s *store.Store) (*SettingsStore, error) {
	settings, err := loadSettings(s.ListSettings(ctx))
	if err != nil {
		return nil, err
	}
	out := &SettingsStore{store: s}
	out.current.Store(settings)
	return out, nil
}

func loadSettings(rows []db.Setting, err error) (*Settings, error) {
	if err != nil {
		return nil, err
	}
	settings := defaultSettings()
	for _, row := range rows {
		if group := settings.group(row.Name); group != nil {
			if err := json.Unmarshal(row.Value, group); err != nil {
				return nil, fmt.Errorf("系统设置 %s 格式不正确：%w", row.Name, err)
			}
		}
	}
	return settings, nil
}

// Get 返回当前设置，不访问数据库。返回值由所有调用方共用，不能修改。
func (s *SettingsStore) Get() *Settings { return s.current.Load() }

// HostPages 声明两端页面由本程序提供，还没有后台路径时生成一个。
func (s *SettingsStore) HostPages(ctx context.Context) error {
	s.hosted.Store(true)
	if s.Get().Safe.AdminPath != "" {
		return nil
	}
	return s.Update(ctx, "safe", json.RawMessage(`{}`))
}

// EnsureNodeKey 在还没有节点对接密钥时生成一个。
func (s *SettingsStore) EnsureNodeKey(ctx context.Context) error {
	if s.Get().Server.NodeKey != "" {
		return nil
	}
	return s.Update(ctx, "server", json.RawMessage(`{}`))
}

// Hosted 返回两端页面是否由本程序提供。
func (s *SettingsStore) Hosted() bool { return s.hosted.Load() }

// ResetAdminAccess 重新生成后台路径，并取消后台域名和域名限制，用于管理员无法打开后台时。
func (s *SettingsStore) ResetAdminAccess(ctx context.Context) error {
	return s.Update(ctx, "safe", json.RawMessage(`{"admin_path":"","admin_host":"","site_host_only":false}`))
}

// UpdateBy 由管理员 operator 修改一组设置，check 是额外的检查，参数是修改前后的全部设置。
// 更换后台域名时注销其他后台会话：原域名的浏览器存储里留有登录令牌，自定义 HTML 仍能读到。
func (s *SettingsStore) UpdateBy(ctx context.Context, operator Actor, name string, raw json.RawMessage, check func(old, next *Settings) error) error {
	return s.update(ctx, name, raw, check, func(q *db.Queries, old, next *Settings) error {
		if err := operator.confirm(ctx, q); err != nil {
			return err
		}
		if next.Safe.AdminHost == "" || next.Safe.AdminHost == old.Safe.AdminHost {
			return nil
		}
		return q.DeleteOtherAdminSessions(ctx, operator.SessionID)
	})
}

// Update 由程序或命令行修改一组设置。
func (s *SettingsStore) Update(ctx context.Context, name string, raw json.RawMessage) error {
	return s.update(ctx, name, raw, func(_, _ *Settings) error { return nil }, func(*db.Queries, *Settings, *Settings) error { return nil })
}

// update 修改一组设置，raw 中没有的键保持不变。check 在事务之前执行，before 在提交之前执行。
// 数据库中的设置与内存中的不一致时，说明被命令行或其他进程修改过，拒绝保存并重新读取。
func (s *SettingsStore) update(
	ctx context.Context, name string, raw json.RawMessage, check func(old, next *Settings) error, before func(q *db.Queries, old, next *Settings) error,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.Get()
	next, err := old.clone()
	if err != nil {
		return err
	}
	group := next.group(name)
	if group == nil {
		return httpx.ErrNotFound
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	decode := func() error { return dec.Decode(group) }
	checkHost := func() error { return nil }
	if v, ok := group.(destined); ok {
		checkHost, err = decodeKeeping(v, decode)
	} else {
		err = decode()
	}
	if err != nil {
		return httpx.ErrBadRequest
	}
	if err := firstError(group.normalize(), checkHost()); err != nil {
		return err
	}
	if err := next.validateGroups(); err != nil {
		return err
	}
	if err := check(old, next); err != nil {
		return err
	}
	value, err := marshalStored(group)
	if err != nil {
		return err
	}
	err = s.store.Tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		stored, err := loadSettings(q.LockSettings(ctx))
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(stored, old) {
			return httpx.Conflict("设置已在别处修改，请刷新页面后重试")
		}
		if err := q.SaveSetting(ctx, db.SaveSettingParams{Name: name, Value: value}); err != nil {
			return err
		}
		if err := s.applyReferences(ctx, tx, q, old, next); err != nil {
			return err
		}
		// 套餐和用户的锁先于会话
		if err := before(q, old, next); err != nil {
			return err
		}
		// 在提交前更新快照：此时仍持有相关套餐的锁，等待这些锁的事务一定读到新设置
		s.current.Store(next)
		return nil
	})
	if err != nil {
		s.reload(ctx, old)
	}
	return err
}

// reload 在修改出错后恢复快照。提交时连接断开无法确定是否已生效，以数据库为准，读取失败时退回 old。
func (s *SettingsStore) reload(ctx context.Context, old *Settings) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	settings, err := loadSettings(s.store.ListSettings(ctx))
	if err != nil {
		slog.Error("重新读取系统设置失败，沿用修改前的设置", "err", err)
		settings = old
	}
	s.current.Store(settings)
}

// applyReferences 检查设置引用的记录，并更新依赖设置的数据。
func (s *SettingsStore) applyReferences(ctx context.Context, tx *sql.Tx, q *db.Queries, old, next *Settings) error {
	if id := next.Site.TrialPlanID; id != nil {
		if _, err := q.LockPlan(ctx, *id); err != nil {
			return missingPlan(err)
		}
	}
	if old.Subscribe.DefaultResetMethod == next.Subscribe.DefaultResetMethod {
		return nil
	}
	plans, err := q.LockPlans(ctx)
	if err != nil {
		return err
	}
	for _, plan := range plans {
		if ResetMethod(plan.ResetMethod) == ResetSystem {
			if err := next.rescheduleResets(ctx, tx, q, plan.ID, ResetSystem); err != nil {
				return err
			}
		}
	}
	return nil
}
