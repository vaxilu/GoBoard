package user

import (
	"github.com/gin-gonic/gin"

	"goboard/internal/service"
)

type captcha struct {
	Type    service.CaptchaType `json:"type"`
	SiteKey string              `json:"site_key"`
}

// config 是未登录可见的站点配置，不能包含密钥和内部设置。
type config struct {
	Name                     string     `json:"name"`
	Description              string     `json:"description"`
	LogoURL                  string     `json:"logo_url"`
	TosURL                   string     `json:"tos_url"`
	RegistrationEnabled      bool       `json:"registration_enabled"`
	InviteRequired           bool       `json:"invite_required"`
	EmailVerificationEnabled bool       `json:"email_verification_enabled"`
	LoginByMailLink          bool       `json:"login_by_mail_link"`
	PasswordResetEnabled     bool       `json:"password_reset_enabled"`
	RemindEnabled            bool       `json:"remind_enabled"`
	EmailSuffixes            []string   `json:"email_suffixes"`
	Currency                 string     `json:"currency"`
	CurrencySymbol           string     `json:"currency_symbol"`
	Captcha                  *captcha   `json:"captcha"`
	Appearance               appearance `json:"appearance"`
}

type appearance struct {
	AllowCustomTheme bool               `json:"allow_custom_theme"`
	ThemeColor       service.ThemeColor `json:"theme_color"`
	BackgroundURL    string             `json:"background_url"`
	CustomHTML       string             `json:"custom_html"`
}

func (h *Handler) config(*gin.Context) (any, error) { return PublicConfig(h.Settings.Get()), nil }

// PublicConfig 返回未登录可见的站点配置，也写入由本程序提供的页面。
func PublicConfig(s *service.Settings) any {
	out := config{
		Name: s.Site.Name, Description: s.Site.Description, LogoURL: s.Site.LogoURL, TosURL: s.Site.TosURL,
		RegistrationEnabled: s.Site.RegistrationEnabled, InviteRequired: s.Invite.InviteRequired,
		EmailVerificationEnabled: s.Safe.EmailVerificationEnabled, LoginByMailLink: s.Safe.LoginByMailLink,
		PasswordResetEnabled: s.Email.Host != "", RemindEnabled: s.Email.RemindEnabled,
		EmailSuffixes: []string{}, Currency: s.Site.Currency, CurrencySymbol: s.Site.CurrencySymbol,
		Appearance: appearance{s.Appearance.AllowCustomTheme, s.Appearance.ThemeColor, s.Appearance.BackgroundURL, s.Appearance.CustomHTML},
	}
	if s.Safe.EmailSuffixWhitelistEnabled {
		out.EmailSuffixes = s.Safe.EmailSuffixWhitelist
	}
	if s.Safe.CaptchaEnabled {
		out.Captcha = &captcha{s.Safe.CaptchaType, s.Safe.CaptchaSiteKey()}
	}
	return out
}

type privateConfig struct {
	Currency            string              `json:"currency"`
	CurrencySymbol      string              `json:"currency_symbol"`
	WithdrawEnabled     bool                `json:"withdraw_enabled"`
	WithdrawMin         int64               `json:"withdraw_min"`
	WithdrawMethods     []string            `json:"withdraw_methods"`
	DistributionEnabled bool                `json:"distribution_enabled"`
	DistributionRates   [3]int32            `json:"distribution_rates"`
	TelegramBotEnabled  bool                `json:"telegram_bot_enabled"`
	TelegramDiscussLink string              `json:"telegram_discuss_link"`
	TicketMustWaitReply bool                `json:"ticket_must_wait_reply"`
	ForceHTTPS          bool                `json:"force_https"`
	App                 service.AppSettings `json:"app"`
}

func (h *Handler) privateConfig(*gin.Context) (any, error) {
	s := h.Settings.Get()
	return privateConfig{
		Currency: s.Site.Currency, CurrencySymbol: s.Site.CurrencySymbol,
		WithdrawEnabled: s.Invite.WithdrawEnabled, WithdrawMin: s.Invite.WithdrawMin, WithdrawMethods: s.Invite.WithdrawMethods,
		DistributionEnabled: s.Invite.DistributionEnabled,
		DistributionRates:   [3]int32{s.Invite.DistributionRateL1, s.Invite.DistributionRateL2, s.Invite.DistributionRateL3},
		TelegramBotEnabled:  h.TelegramBot.Username() != "", TelegramDiscussLink: s.Telegram.DiscussLink,
		TicketMustWaitReply: s.Site.TicketMustWaitReply, ForceHTTPS: s.Site.ForceHTTPS, App: s.App,
	}, nil
}
