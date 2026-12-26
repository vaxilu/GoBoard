package service

import (
	"cmp"
	"fmt"
	"math"
	"net/netip"
	"slices"
	"strings"
	"time"

	"goboard/internal/billing"
	"goboard/internal/legacy"
)

// legacyZone 是旧面板固定使用的时区，统计日期按它划分，日期时间也用它保存。
var legacyZone = time.FixedZone("UTC+8", 8*3600)

// importResets 导入流量重置记录，并为每个订单找到开通时的最后一条，更换套餐时按它计算剩余价值。
func (r *importRun) importResets() error {
	logs := r.insert("traffic_reset_log (user_id, upload, download, source, created_at)")
	err := r.optional("流量重置记录", "v2_traffic_reset_logs", []string{"user_id", "reset_time", "old_upload", "old_download"}, func(row legacy.Row) (bool, error) {
		user, at := row.Int("user_id"), row.WallTime("reset_time", legacyZone)
		if r.users[user] == "" || at == nil {
			return false, nil
		}
		source := ResetScheduled
		switch row.Text("trigger_source") {
		case "manual", "api":
			source = ResetByAdmin
		case "order":
			source = ResetByOrder
		case "gift_card":
			source = ResetByGift
		}
		return true, logs.add(user, max(row.Int("old_upload"), 0), max(row.Int("old_download"), 0), string(source), at)
	})
	if err := firstError(err, logs.flush()); err != nil {
		return err
	}
	// completed_at 取自付款时间，开通时的清零稍晚于它
	return r.exec(`UPDATE orders o SET updated_at = updated_at, reset_log_id = (SELECT COALESCE(MAX(l.id), 0) FROM traffic_reset_log l WHERE l.user_id = o.user_id
		AND (l.created_at <= o.completed_at OR l.source = ? AND l.created_at <= o.completed_at + INTERVAL 10 MINUTE)) WHERE completed_at IS NOT NULL`, string(ResetByOrder))
}

// legacyDate 返回统计所属的日期。
func legacyDate(row legacy.Row) (time.Time, bool) {
	t := row.Time("record_at")
	// 较早的版本还有按月的汇总，与每天的数据重复
	if t == nil || strings.TrimSpace(row.Text("record_type")) == "m" {
		return time.Time{}, false
	}
	return dateOf(t.In(legacyZone)), true
}

func (r *importRun) importServerStats() error {
	stats := r.insert("stat_server (date, server_id, upload, download)")
	stats.suffix = "upload = stat_server.upload + VALUES(upload), download = stat_server.download + VALUES(download)"
	err := r.optional("节点流量统计", "v2_stat_server", []string{"server_id", "u", "d", "record_at"}, func(row legacy.Row) (bool, error) {
		date, ok := legacyDate(row)
		if !ok {
			return false, nil
		}
		// 新版的节点在同一张表中，较早的版本按协议分表。已删除的节点合并为 0，总流量不变
		id := r.servers[legacyServerKey{"v2_server", row.Int("server_id")}]
		if id == 0 {
			id = r.servers[legacyServerKey{"v2_server_" + row.Text("server_type"), row.Int("server_id")}]
		}
		return true, stats.add(date, id, max(row.Int("u"), 0), max(row.Int("d"), 0))
	})
	return firstError(err, stats.flush())
}

func (r *importRun) importUserStats() error {
	stats := r.insert("stat_user (user_id, date, server_id, rate_percent, upload, download, charged)")
	stats.suffix = "upload = stat_user.upload + VALUES(upload), download = stat_user.download + VALUES(download), charged = stat_user.charged + VALUES(charged)"
	since := dateOf(r.now).AddDate(0, 0, 1-statDays)
	err := r.optional("用户流量统计", "v2_stat_user", []string{"user_id", "server_rate", "u", "d", "record_at"}, func(row legacy.Row) (bool, error) {
		date, ok := legacyDate(row)
		if !ok || date.Before(since) || r.users[row.Int("user_id")] == "" {
			return false, nil
		}
		percent, _, ok := legacyHundredths(row.Text("server_rate"))
		if !ok || percent < 0 || percent > math.MaxInt32 {
			return false, nil
		}
		up, down := max(row.Int("u"), 0), max(row.Int("d"), 0)
		charged := scaled(up+down, percent, 100)
		// Xboard 保存的是乘过倍率的流量，v2board 保存实际流量
		if r.config != nil {
			charged = up + down
			if percent > 0 {
				up, down = scaled(up, 100, percent), scaled(down, 100, percent)
			}
		}
		return true, stats.add(row.Int("user_id"), date, 0, percent, up, down, charged)
	})
	return firstError(err, stats.flush())
}

// scaled 返回 n * numerator / denominator，中间结果不溢出。
func scaled(n, numerator, denominator int64) int64 {
	return n/denominator*numerator + n%denominator*numerator/denominator
}

// importTransactions 为已付款的订单补上收款记录，收入统计依据它计算。
func (r *importRun) importTransactions() error {
	records := r.insert("payment_transaction (order_id, payment_id, gateway, transaction_no, amount, credited, usage_type, created_at)")
	for _, p := range r.received {
		if err := records.add(p.order, p.payment, p.gateway, p.no, p.amount, 0, paidForOrder, p.at); err != nil {
			return err
		}
	}
	return records.flush()
}

// importedReceipt 是一个订单的收款，支付方式没有导入时 payment 和 gateway 为 nil。
type importedReceipt struct {
	order, amount int64
	payment       *int64
	gateway       *string
	no            string
	at            time.Time
}

func (r *importRun) receipt(row legacy.Row, amount int64, at time.Time) importedReceipt {
	out := importedReceipt{order: row.Int("id"), amount: amount, no: cmp.Or(clip(row.Text("callback_no"), 255), row.Text("trade_no")), at: at}
	// 管理员标记为已支付的订单
	if out.no == "manual_operation" {
		out.no = manualTransaction
	}
	id := row.Int("payment_id")
	if gateway, ok := r.payments[id]; ok {
		out.payment, out.gateway = &id, &gateway
	}
	return out
}

// logDays 是邮件记录与操作日志的保留天数，更早的导入后也会被清理。
const logDays = 90

func (r *importRun) importMailLogs() error {
	since := r.now.AddDate(0, 0, -logDays)
	logs := r.insert("mail_log (email, template, subject, error, created_at)")
	err := r.optional("邮件记录", "v2_mail_log", []string{"email", "subject", "template_name"}, func(row legacy.Row) (bool, error) {
		created, email := r.time(row, "created_at"), row.Text("email")
		if created.Before(since) || len(email) > 254 || !isVisibleASCII(email) {
			return false, nil
		}
		// 形如 mail.default.verify 或 db:verify
		name := row.Text("template_name")
		template, ok := legacyMailTemplates[name[strings.LastIndexAny(name, ".:")+1:]]
		if !ok {
			template = MailNotify
		}
		return true, logs.add(email, string(template), clip(row.Text("subject"), 255), clip(row.Text("error"), 1000), created)
	})
	return firstError(err, logs.flush())
}

func (r *importRun) importAdminLogs() error {
	since := r.now.AddDate(0, 0, -logDays)
	logs := r.insert("admin_log (admin_id, admin_email, ip, method, route, path, status, request_body, created_at)")
	err := r.optional("操作日志", "v2_admin_audit_log", []string{"admin_id", "method", "uri"}, func(row legacy.Row) (bool, error) {
		created, email, method := r.time(row, "created_at"), r.users[row.Int("admin_id")], row.Text("method")
		if created.Before(since) || email == "" || !slices.Contains(loggedMethods, method) {
			return false, nil
		}
		ip := row.Text("ip")
		if _, err := netip.ParseAddr(ip); err != nil {
			ip = ""
		}
		path, _, _ := strings.Cut(row.Text("uri"), "?")
		// 旧面板只记录执行成功的操作
		return true, logs.add(row.Int("admin_id"), email, ip, method, clip(row.Text("action"), 128), clip(path, 512), 200,
			redactBody([]byte(row.Text("request_data"))), created)
	})
	return firstError(err, logs.flush())
}

// importRoutes 导入路由规则。旧面板在节点上选择规则，没有节点选择的规则不起作用。
func (r *importRun) importRoutes() error {
	links := r.insert("audit_rule_server (rule_id, server_id)")
	sort := 0
	err := r.optional("路由规则", "v2_server_route", []string{"remarks"}, func(row legacy.Row) (bool, error) {
		id := row.Int("id")
		in := RouteRuleInput{Name: cmp.Or(clip(row.Text("remarks"), 64), fmt.Sprintf("规则 %d", id)), AllServers: true}
		skip := func(reason string) (bool, error) {
			r.report.note(reason+"的路由规则，没有导入", in.Name)
			return false, nil
		}
		prefix := ""
		switch row.Text("action") {
		case "block":
			in.Action = RouteBlock
		case "block_ip":
			in.Action, prefix = RouteBlock, "ip:"
		case "block_port":
			in.Action, prefix = RouteBlock, "port:"
		case "direct":
			in.Action = RouteDirect
		case "dns":
			in.Action, in.DNS = RouteDNS, row.Text("action_value")
		default:
			return skip("动作不支持")
		}
		matches := row.List("match")
		if matches == nil {
			matches = strings.Split(row.Text("match"), "\n")
		}
		for _, old := range matches {
			if old = strings.TrimSpace(old); old == "" {
				continue
			}
			one := RouteRuleInput{Action: in.Action, Matches: []string{legacyRouteMatch(prefix, old)}}
			if one.normalizeMatches() != nil {
				r.report.note("不支持的匹配内容，已从路由规则中去掉", fmt.Sprintf("%s：%s", in.Name, clip(old, 64)))
				continue
			}
			if !slices.Contains(in.Matches, one.Matches[0]) {
				in.Matches = append(in.Matches, one.Matches[0])
			}
		}
		if err := in.normalize(); err != nil {
			return skip("匹配内容或 DNS 地址不支持")
		}
		sort++
		err := r.exec("INSERT INTO audit_rule (id, name, action, matches, all_servers, dns, sort, created_at) VALUES (?, ?, ?, ?, FALSE, ?, ?, ?)",
			id, in.Name, string(in.Action), billing.Tags(in.Matches), in.DNS, sort, r.time(row, "created_at"))
		if err != nil {
			return false, err
		}
		servers := r.routes[id]
		if len(servers) == 0 {
			r.report.note("没有节点使用的路由规则，请选择节点后生效", in.Name)
		}
		for _, server := range servers {
			if err := links.add(id, server); err != nil {
				return false, err
			}
		}
		return true, nil
	})
	return firstError(err, links.flush())
}

// legacyRouteMatch 把一条匹配内容换成 soga 的写法。没有前缀的内容在旧面板的后端中是关键字或正则。
func legacyRouteMatch(prefix, old string) string {
	if prefix != "" {
		return prefix + strings.TrimPrefix(old, prefix)
	}
	if rest, ok := strings.CutPrefix(old, "keyword:"); ok {
		return rest
	}
	if rest, ok := strings.CutPrefix(old, "*."); ok {
		return "domain:" + rest
	}
	if _, err := netip.ParsePrefix(old); err == nil {
		return "ip:" + old
	}
	if _, err := netip.ParseAddr(old); err == nil {
		return "ip:" + old
	}
	if !strings.Contains(old, ":") && old != matchAll && strings.ContainsAny(old, `\^$*+?()[]{}|`) {
		return "regexp:" + old
	}
	return old
}
