package service

import (
	"cmp"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"goboard/internal/httpx"
	"goboard/internal/legacy"
	"goboard/internal/pay"
	"goboard/internal/store/db"
	"goboard/internal/subscribe"
)

// legacyConfig 是 Xboard 的系统设置，不含空值。v2board 的设置在配置文件中，此时为 nil。
type legacyConfig map[string]string

func (r *importRun) readConfig() error {
	const table = "v2_settings"
	if ok, err := r.source.Exists(r.ctx, table); err != nil {
		return err
	} else if !ok {
		r.report.note("保存在旧面板文件中的系统设置、订阅模板和邮件模板没有导入，请在后台重新填写", "config/v2board.php")
		return nil
	}
	r.config = legacyConfig{}
	return r.source.Each(r.ctx, table, []string{"name", "value"}, func(row legacy.Row) error {
		if value := strings.TrimSpace(row.Text("value")); value != "" && value != "null" {
			r.config[row.Text("name")] = value
		}
		return nil
	})
}

// list 解析列表，旧面板保存为 JSON 数组或用逗号分隔的文字。
func (legacyConfig) list(value string) []string {
	var out []string
	if json.Unmarshal([]byte(value), &out) != nil {
		out = strings.Split(value, ",")
	}
	for i := range out {
		out[i] = strings.TrimSpace(out[i])
	}
	return slices.DeleteFunc(out, func(s string) bool { return s == "" })
}

func (legacyConfig) flag(value string) bool {
	on, err := strconv.ParseBool(value)
	return err == nil && on
}

// legacyField 是一项设置的新值，group 和 key 是它在系统设置中的位置。
type legacyField struct {
	group, key string
	// from 是旧面板的设置名
	from  string
	value any
	// force 表示面板中已有内容时也要替换
	force bool
}

// fields 转换全部有对应项的设置。值为 error 的不能转换。
func (c legacyConfig) fields(plans map[int64]importedPlan) []legacyField {
	var out []legacyField
	add := func(group, key, from string, convert func(string) any) {
		if value, ok := c[from]; ok {
			out = append(out, legacyField{group: group, key: key, from: from, value: convert(value)})
		}
	}
	text := func(s string) any { return s }
	flag := func(s string) any { return c.flag(s) }
	not := func(s string) any { return !c.flag(s) }
	list := func(s string) any { return c.list(s) }
	number := func(s string) any {
		n, err := strconv.ParseInt(s, 10, 32)
		if err != nil {
			return errors.New("不是整数")
		}
		return n
	}
	for _, f := range []struct {
		group, key, from string
		convert          func(string) any
	}{
		{"site", "name", "app_name", text}, {"site", "description", "app_description", text}, {"site", "site_url", "app_url", text},
		{"site", "subscribe_urls", "subscribe_url", list}, {"site", "logo_url", "logo", text}, {"site", "tos_url", "tos_url", text},
		{"site", "registration_enabled", "stop_register", not}, {"site", "force_https", "force_https", flag},
		{"site", "trial_hours", "try_out_hour", number}, {"site", "currency", "currency", text}, {"site", "currency_symbol", "currency_symbol", text},
		{"site", "ticket_must_wait_reply", "ticket_must_wait_reply", flag},

		{"safe", "email_alias_blocked", "email_gmail_limit_enable", flag},
		{"safe", "email_suffix_whitelist", "email_whitelist_suffix", list}, {"safe", "email_suffix_whitelist_enabled", "email_whitelist_enable", flag},
		{"safe", "recaptcha_site_key", "recaptcha_site_key", text}, {"safe", "recaptcha_secret_key", "recaptcha_key", text},
		{"safe", "recaptcha_v3_site_key", "recaptcha_v3_site_key", text}, {"safe", "recaptcha_v3_secret_key", "recaptcha_v3_secret_key", text},
		{"safe", "recaptcha_v3_min_score", "recaptcha_v3_score_threshold", func(s string) any { return json.Number(s) }},
		{"safe", "turnstile_site_key", "turnstile_site_key", text}, {"safe", "turnstile_secret_key", "turnstile_secret_key", text},
		{"safe", "captcha_type", "captcha_type", func(s string) any { return strings.ReplaceAll(s, "-", "_") }},
		{"safe", "captcha_enabled", "captcha_enable", flag},
		{"safe", "register_limit_enabled", "register_limit_by_ip_enable", flag}, {"safe", "register_limit_count", "register_limit_count", number},
		{"safe", "register_limit_minutes", "register_limit_expire", number}, {"safe", "password_limit_enabled", "password_limit_enable", flag},
		{"safe", "password_limit_count", "password_limit_count", number}, {"safe", "password_limit_minutes", "password_limit_expire", number},

		{"subscribe", "path", "subscribe_path", text}, {"subscribe", "plan_change_enabled", "plan_change_enable", flag},
		{"subscribe", "surplus_enabled", "surplus_enable", flag}, {"subscribe", "show_info_nodes", "show_info_to_server_enable", flag},
		{"subscribe", "show_protocol_in_name", "show_protocol_to_server_enable", flag},
		{"subscribe", "default_remind_expire", "default_remind_expire", flag}, {"subscribe", "default_remind_traffic", "default_remind_traffic", flag},

		{"invite", "invite_required", "invite_force", flag}, {"invite", "commission_rate", "invite_commission", number},
		{"invite", "code_limit", "invite_gen_limit", number}, {"invite", "code_reusable", "invite_never_expire", flag},
		{"invite", "commission_first_order_only", "commission_first_time_enable", flag},
		{"invite", "commission_auto_confirm", "commission_auto_check_enable", flag},
		{"invite", "withdraw_min", "commission_withdraw_limit", func(s string) any {
			cents, _, ok := legacyHundredths(s)
			if !ok {
				return errors.New("金额不正确")
			}
			return cents
		}},
		{"invite", "withdraw_methods", "commission_withdraw_method", list}, {"invite", "withdraw_enabled", "withdraw_close_enable", not},
		{"invite", "distribution_rate_l1", "commission_distribution_l1", number}, {"invite", "distribution_rate_l2", "commission_distribution_l2", number},
		{"invite", "distribution_rate_l3", "commission_distribution_l3", number}, {"invite", "distribution_enabled", "commission_distribution_enable", flag},

		{"server", "pull_interval", "server_pull_interval", number}, {"server", "push_interval", "server_push_interval", number},

		{"email", "port", "email_port", number}, {"email", "username", "email_username", text}, {"email", "password", "email_password", text},
		{"email", "from_address", "email_from_address", text}, {"email", "host", "email_host", text},
		{"email", "remind_enabled", "remind_mail_enable", flag}, {"safe", "email_verification_enabled", "email_verify", flag},

		{"telegram", "bot_token", "telegram_bot_token", text}, {"telegram", "bot_enabled", "telegram_bot_enable", flag},
		{"telegram", "webhook_url", "telegram_webhook_url", text}, {"telegram", "discuss_link", "telegram_discuss_link", text},

		{"app", "windows_version", "windows_version", text}, {"app", "windows_download_url", "windows_download_url", text},
		{"app", "macos_version", "macos_version", text}, {"app", "macos_download_url", "macos_download_url", text},
		{"app", "android_version", "android_version", text}, {"app", "android_download_url", "android_download_url", text},
	} {
		add(f.group, f.key, f.from, f.convert)
	}
	if token := c["server_token"]; token != "" {
		// 要求面板中没有节点，因此还没有节点使用面板生成的密钥
		out = append(out, legacyField{group: "server", key: "node_key", from: "server_token", value: token, force: true})
	}
	if id, _ := strconv.ParseInt(c["try_out_plan_id"], 10, 64); id > 0 {
		var value any = id
		if _, ok := plans[id]; !ok {
			value = errors.New("套餐不存在")
		}
		out = append(out, legacyField{group: "site", key: "trial_plan_id", from: "try_out_plan_id", value: value})
	}
	if c["email_host"] != "" {
		out = append(out, legacyField{group: "email", key: "encryption", from: "email_encryption", value: string(c.emailEncryption())})
	}
	// 没有保存过时，Xboard 实际按到期日每月重置，与它的设置页面显示的不同
	method, err := strconv.ParseInt(cmp.Or(c["reset_traffic_method"], "1"), 10, 64)
	reset := legacyField{group: "subscribe", key: "default_reset_method", from: "reset_traffic_method", value: err}
	if err == nil {
		if value, err := legacyResetMethod(&method); err != nil {
			reset.value = err
		} else {
			reset.value = string(value)
		}
	}
	return append(append(out, reset), c.themeFields()...)
}

func (c legacyConfig) emailEncryption() EmailEncryption {
	switch c["email_encryption"] {
	case "ssl":
		return EmailTLS
	case "tls":
		return EmailStartTLS
	default:
		// 没有指定时，旧面板在服务器支持的情况下自动加密
		switch c["email_port"] {
		case "465":
			return EmailTLS
		case "587":
			return EmailStartTLS
		default:
			return EmailPlain
		}
	}
}

// themeFields 读取主题的配置，较早的版本直接保存在系统设置中。
func (c legacyConfig) themeFields() []legacyField {
	name := "theme_" + cmp.Or(c["frontend_theme"], "Xboard")
	theme := map[string]any{}
	// 不是 JSON 时视为没有配置
	_ = json.Unmarshal([]byte(c[name]), &theme)
	var out []legacyField
	for _, f := range []struct{ key, old string }{
		{"theme_color", "frontend_theme_color"}, {"background_url", "frontend_background_url"}, {"custom_html", ""},
	} {
		value, _ := theme[f.key].(string)
		if value = cmp.Or(value, c[f.old]); value != "" {
			out = append(out, legacyField{group: "appearance", key: f.key, from: f.key, value: value})
		}
	}
	return out
}

// importSettings 填写面板中仍为默认值的系统设置，管理员已经改过的保持不变。
func (r *importRun) importSettings() error {
	if r.config == nil {
		return nil
	}
	fields := r.config.fields(r.plans)
	telegram, err := r.telegramPlugin()
	if err != nil {
		return err
	}
	fields = append(fields, telegram...)
	count := ImportCount{Name: "系统设置", Read: len(fields)}
	next, defaults, changed := r.settings, defaultSettings(), map[string]bool{}

	type rejected struct {
		legacyField
		reason error
	}
	var pending []rejected
	for _, f := range fields {
		if reason, ok := f.value.(error); ok {
			r.report.note("不能使用的系统设置，没有导入，请在后台重新填写", fmt.Sprintf("%s（%s）", f.from, httpx.Text(reason)))
			continue
		}
		kept, err := f.customized(r.settings, defaults)
		if err != nil {
			return err
		}
		if kept {
			r.report.note("面板中已经修改过的系统设置，保留面板中的内容", f.from)
			continue
		}
		pending = append(pending, rejected{legacyField: f})
	}
	// 有的设置要在另一项填写后才有效，因此反复尝试，直到没有能填写的
	for progress := true; progress; {
		progress = false
		var left []rejected
		for _, f := range pending {
			applied, reason, err := f.apply(next)
			if err != nil {
				return err
			}
			if reason != nil {
				left = append(left, rejected{f.legacyField, reason})
				continue
			}
			next, progress, changed[f.group] = applied, true, true
			count.Imported++
		}
		pending = left
	}
	for _, f := range pending {
		r.report.note("不能使用的系统设置，没有导入，请在后台重新填写", fmt.Sprintf("%s（%s）", f.from, httpx.Text(f.reason)))
	}
	if r.config.flag(r.config["safe_mode_enable"]) {
		r.report.note("“只允许通过用户端网址访问”没有开启，请确认能用该网址打开面板后再开启", "safe_mode_enable")
	}
	if changed["telegram"] && next.Telegram.BotEnabled {
		r.report.note("机器人还不能使用，请在系统设置的 Telegram 中点击“设置 Webhook”", "telegram_bot_enable")
	}
	if strings.Contains(next.Appearance.CustomHTML, "//") && len(next.Appearance.ExternalOrigins) == 0 {
		r.report.note("自定义 HTML 如果从其他网站加载内容，需要在外观设置中填写外部来源", "custom_html")
	}
	r.settings = next
	r.report.Counts = append(r.report.Counts, count)
	for _, name := range slices.Sorted(maps.Keys(changed)) {
		if err := r.saveSettings(name); err != nil {
			return err
		}
	}
	return nil
}

func (r *importRun) saveSettings(name string) error {
	value, err := marshalStored(r.settings.group(name))
	if err != nil {
		return err
	}
	return r.q.SaveSetting(r.ctx, db.SaveSettingParams{Name: name, Value: value})
}

// customized 判断这一项是否已被管理员修改。
func (f *legacyField) customized(current, defaults *Settings) (bool, error) {
	if f.force {
		return false, nil
	}
	var values [2]map[string]json.RawMessage
	for i, s := range []*Settings{current, defaults} {
		raw, err := marshalStored(s.group(f.group))
		if err != nil {
			return false, err
		}
		if err := json.Unmarshal(raw, &values[i]); err != nil {
			return false, err
		}
	}
	return string(values[0][f.key]) != string(values[1][f.key]), nil
}

// apply 返回填写这一项之后的设置，不符合要求时返回 reason。
func (f *legacyField) apply(current *Settings) (next *Settings, reason, err error) {
	if next, err = current.clone(); err != nil {
		return nil, nil, err
	}
	raw, err := json.Marshal(map[string]any{f.key: f.value})
	if err != nil {
		return nil, errors.New("格式不正确"), nil
	}
	group := next.group(f.group)
	if json.Unmarshal(raw, group) != nil {
		return nil, errors.New("格式不正确"), nil
	}
	return next, firstError(group.normalize(), next.validateGroups()), nil
}

// telegramPlugin 读取 Telegram 插件的配置。
func (r *importRun) telegramPlugin() (out []legacyField, err error) {
	const table = "v2_plugins"
	if ok, err := r.source.Exists(r.ctx, table); err != nil || !ok {
		return nil, err
	}
	err = r.source.Each(r.ctx, table, []string{"code", "config"}, func(row legacy.Row) error {
		if row.Text("code") != "telegram" {
			return nil
		}
		config := legacySettings(row.Object("config"))
		for from, key := range map[string]string{"enable_ticket_notify": "ticket_notify_enabled", "enable_payment_notify": "payment_notify_enabled"} {
			if config.find(from) != nil {
				out = append(out, legacyField{group: "telegram", key: key, from: from, value: config.flag(from)})
			}
		}
		if help := config.text("help_text"); help != "" {
			out = append(out, legacyField{group: "telegram", key: "help_text", from: "help_text", value: help})
		}
		return nil
	})
	slices.SortFunc(out, func(a, b legacyField) int { return strings.Compare(a.key, b.key) })
	return out, err
}

// legacyGateway 是旧面板的支付平台在本程序中的名称与配置项。
type legacyGateway struct {
	code string
	// fields 以配置项为键，值为旧面板的名称
	fields map[string]string
	// currency 是旧面板固定使用的结算货币
	currency string
}

// legacyGateways 以小写的旧名称为键。
var legacyGateways = map[string]legacyGateway{
	"epay":      {code: "epay", fields: map[string]string{"url": "url", "pid": "pid", "key": "key", "type": "type"}},
	"alipayf2f": {code: "alipay_f2f", fields: map[string]string{"app_id": "app_id", "private_key": "private_key", "public_key": "public_key", "product_name": "product_name"}},
	"btcpay": {code: "btcpay", currency: "CNY", fields: map[string]string{
		"url": "btcpay_url", "store_id": "btcpay_storeId", "api_key": "btcpay_api_key", "webhook_secret": "btcpay_webhook_key",
	}},
	"coinpayments": {code: "coinpayments", fields: map[string]string{
		"merchant_id": "coinpayments_merchant_id", "ipn_secret": "coinpayments_ipn_secret", "currency": "coinpayments_currency",
	}},
	"mgate": {code: "mgate", fields: map[string]string{
		"url": "mgate_url", "app_id": "mgate_app_id", "app_secret": "mgate_app_secret", "currency": "mgate_source_currency",
	}},
}

// config 转换配置，没有填写的货币使用平台的默认值。
func (g legacyGateway) config(row legacy.Row) pay.Config {
	old, out := legacySettings(row.Object("config")), pay.Config{}
	for key, from := range g.fields {
		out[key] = old.text(from)
	}
	for _, f := range pay.Find(g.code).Info().Fields {
		if f.Kind == pay.FieldCurrency {
			out[f.Key] = cmp.Or(g.currency, out[f.Key], f.Default)
		}
	}
	return out
}

func (r *importRun) importPayments() error {
	return r.optional("支付方式", "v2_payment", []string{"payment", "config"}, func(row legacy.Row) (bool, error) {
		id, platform := row.Int("id"), row.Text("payment")
		in := PaymentInput{
			Name: cmp.Or(clip(row.Text("name"), 64), platform), IconURL: row.Text("icon"), NotifyOrigin: row.Text("notify_domain"),
			FeeFixed: max(row.Int("handling_fee_fixed"), 0), Enabled: row.Bool("enable"),
		}
		example := fmt.Sprintf("%s（%s）", in.Name, platform)
		gateway, ok := legacyGateways[strings.ToLower(platform)]
		if !ok {
			r.report.note("支付平台不支持的支付方式，没有导入", example)
			return false, nil
		}
		in.Gateway, in.Config = gateway.code, gateway.config(row)
		if percent := row.Text("handling_fee_percent"); percent != "" {
			rate, _, _ := legacyHundredths(percent)
			in.FeeRate = int32(min(max(rate, 0), 10_000))
		}
		if normalizeImageURL("图标地址", &in.IconURL) != nil {
			in.IconURL = ""
			r.report.note("图标不是 https 网址的支付方式，没有导入图标", example)
		}
		if !normalizeOrigin(&in.NotifyOrigin) {
			in.NotifyOrigin = ""
			r.report.note("回调网址格式不正确的支付方式，已改用用户端网址", example)
		}
		site, disable := r.settings.Site, ""
		if site.SiteURL == "" {
			site.SiteURL, disable = "https://example.com", "还没有用户端网址，支付方式已停用，请填写网址后启用"
		}
		if pay.Find(gateway.code).Info().CurrencyOf(in.Config) != site.Currency {
			in.ExchangeRate, disable = "1", "结算货币与站点货币不同的支付方式，已停用，请填写汇率后启用"
		}
		if err := in.normalize(site, nil); err != nil {
			r.report.note("配置不正确的支付方式，没有导入", fmt.Sprintf("%s：%s", example, httpx.Text(err)))
			return false, nil
		}
		if disable != "" {
			in.ExchangeRate = ""
			if in.Enabled {
				in.Enabled = false
				r.report.note(disable, example)
			}
		}
		if gateway.code == "btcpay" {
			r.report.note("需要在支付平台中更换回调地址的支付方式，新的地址在支付方式页面查看", example)
		}
		config, err := json.Marshal(in.Config)
		if err != nil {
			return false, err
		}
		r.payments[id] = in.Gateway
		return true, r.exec(`INSERT INTO payment (id, token, gateway, name, icon_url, gateway_config, notify_origin, fee_fixed, fee_rate, enabled, sort, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, rand.Text(), in.Gateway, in.Name, in.IconURL, string(config), in.NotifyOrigin, in.FeeFixed,
			in.FeeRate, in.Enabled, row.Int("sort"), r.time(row, "created_at"))
	})
}

// legacyMailTemplates 以旧面板的名称为键。
var legacyMailTemplates = map[string]MailTemplate{
	"verify": MailVerify, "notify": MailNotify, "remindExpire": MailRemindExpire, "remindTraffic": MailRemindTraffic, "mailLogin": MailLogin,
}

func (r *importRun) importMailTemplates() error {
	return r.optional("邮件模板", "v2_mail_templates", []string{"name", "subject", "content"}, func(row legacy.Row) (bool, error) {
		name, ok := legacyMailTemplates[row.Text("name")]
		content := MailContent{Subject: row.Text("subject"), Content: strings.ToValidUTF8(row.Text("content"), "")}
		reason := errors.New("没有对应的邮件")
		if ok {
			reason = content.normalize(name)
		}
		if reason != nil {
			r.report.note("不能使用的邮件模板，没有导入，使用内置模板", fmt.Sprintf("%s（%s）", row.Text("name"), httpx.Text(reason)))
			return false, nil
		}
		return true, r.exec("REPLACE INTO mail_template (name, subject, content) VALUES (?, ?, ?)", string(name), content.Subject, content.Content)
	})
}

// legacyTemplateFormats 以旧面板的名称为键。
var legacyTemplateFormats = map[string]subscribe.Format{
	"singbox": subscribe.SingBox, "clash": subscribe.Clash, "clashmeta": subscribe.ClashMeta, "stash": subscribe.Stash, "surge": subscribe.Surge,
	"surfboard": subscribe.Surfboard,
}

func (r *importRun) importSubscribeTemplates() error {
	return r.optional("订阅模板", "v2_subscribe_templates", []string{"name", "content"}, func(row legacy.Row) (bool, error) {
		name, old := row.Text("name"), strings.TrimSpace(row.Text("content"))
		format, ok := legacyTemplateFormats[name]
		if !ok || old == "" {
			return false, nil
		}
		content, err := format.FromXboard(old)
		if err == nil {
			var template *subscribe.Template
			if template, err = format.NewTemplate(content); err == nil {
				err = template.Check(r.settings.Site.Name, r.settings.SubscribeURL(sampleToken))
			}
		}
		if err != nil {
			r.report.note("不能使用的订阅模板，没有导入，使用内置模板", fmt.Sprintf("%s（%s）", name, httpx.Text(err)))
			return false, nil
		}
		r.report.note("已换成旧面板的订阅模板，可以在后台恢复为内置模板", name)
		return true, r.exec("REPLACE INTO subscribe_template (name, content) VALUES (?, ?)", string(format), content)
	})
}
