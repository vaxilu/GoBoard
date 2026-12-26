package service

import (
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/legacy"
	"goboard/internal/node"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// Importer 把 Xboard 或 v2board 的数据导入新安装的面板，保留原有的 ID、密码、订阅令牌和 UUID。
type Importer struct {
	store    *store.Store
	settings *SettingsStore
}

func NewImporter(s *store.Store, settings *SettingsStore) *Importer {
	return &Importer{store: s, settings: settings}
}

// ImportReport 是导入的结果。
type ImportReport struct {
	Counts []ImportCount
	Notes  []ImportNote
}

// ImportCount 是一类数据的数量。
type ImportCount struct {
	Name           string
	Read, Imported int
}

// ImportNote 是需要管理员了解的问题，Examples 是前几个例子。
type ImportNote struct {
	Text     string
	Count    int
	Examples []string
}

const maxImportExamples = 5

func (r *ImportReport) note(text, example string) {
	i := slices.IndexFunc(r.Notes, func(n ImportNote) bool { return n.Text == text })
	if i < 0 {
		i = len(r.Notes)
		r.Notes = append(r.Notes, ImportNote{Text: text})
	}
	n := &r.Notes[i]
	n.Count++
	if len(n.Examples) < maxImportExamples {
		n.Examples = append(n.Examples, example)
	}
}

// errImportPreview 使预检的事务回滚。
var errImportPreview = errors.New("预检")

// Run 导入 source 的全部数据。commit 为假时执行同样的写入后回滚，因此预检的结果与正式导入一致。
func (i *Importer) Run(ctx context.Context, source *legacy.Source, commit bool) (*ImportReport, error) {
	var report *ImportReport
	err := i.store.Tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		report = &ImportReport{}
		run := importRun{
			ctx: ctx, tx: tx, q: q, source: source, settings: i.settings.Get(), report: report, now: time.Now(),
			groups: map[int64]bool{}, plans: map[int64]importedPlan{}, users: map[int64]string{}, coupons: map[int64]bool{}, orders: map[string]int64{},
			refunds: map[int64]int64{}, payments: map[int64]string{}, servers: map[legacyServerKey]int64{}, routes: map[int64][]int64{},
			giftTemplates: map[int64]GiftTemplateInput{}, giftBatches: map[string]int64{}, giftCodes: map[int64]int64{},
		}
		if err := run.all(); err != nil {
			return err
		}
		if !commit {
			return errImportPreview
		}
		return nil
	})
	if err != nil && !errors.Is(err, errImportPreview) {
		return nil, err
	}
	return report, nil
}

type importedPlan struct {
	name  string
	group int64
	reset ResetMethod
	// unlimitedDevices 表示套餐不限设备数
	unlimitedDevices bool
}

// importRun 是一次导入。各个 map 以旧面板的 ID 为键，只含已导入的数据，用于跳过引用不存在的记录。
type importRun struct {
	ctx      context.Context
	tx       *sql.Tx
	q        *db.Queries
	source   *legacy.Source
	settings *Settings
	report   *ImportReport
	now      time.Time
	config   legacyConfig

	groups map[int64]bool
	// noGroup 是没有权限组的套餐使用的权限组，用到时才创建
	noGroup int64
	plans   map[int64]importedPlan
	// users 的值是邮箱
	users   map[int64]string
	coupons map[int64]bool
	// orders 以订单号为键，值为订单 ID
	orders map[string]int64
	// refunds 是未支付的订单占用的余额，按取消订单处理，退回给用户
	refunds map[int64]int64
	// overdueCommissions 是早该自动确认而没有确认佣金的订单，有则说明旧面板由管理员确认
	overdueCommissions []string
	// payments 的值是支付平台，servers 的值是节点主键
	payments map[int64]string
	servers  map[legacyServerKey]int64
	// routes 以路由规则的 ID 为键，值为选择它的节点
	routes   map[int64][]int64
	received []importedReceipt

	giftTemplates map[int64]GiftTemplateInput
	giftBatches   map[string]int64
	// giftCodes 的值是模板 ID
	giftCodes map[int64]int64
}

func (r *importRun) all() error {
	if err := r.requireEmpty(); err != nil {
		return err
	}
	admins, err := r.removeAdmins()
	if err != nil {
		return err
	}
	for _, step := range []func() error{
		// 用户的重置时间取决于系统设置，系统设置又引用套餐
		r.readConfig, r.importGroups, r.importPlans, r.importSettings, r.importServers, r.importRoutes, r.importUsers,
		func() error { return r.restoreAdmins(admins) }, r.importCoupons, r.importPayments, r.importOrders, r.importTransactions, r.importResets,
		r.importCommissions, r.importInviteCodes, r.openBalances, r.importTickets, r.importNotices, r.importKnowledge, r.importGifts,
		r.importMailTemplates, r.importSubscribeTemplates, r.importServerStats, r.importUserStats, r.importMailLogs, r.importAdminLogs,
		r.keepManualCommission,
	} {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// requireEmpty 要求面板是新安装的，除管理员外没有数据，否则保留的 ID 会冲突。
func (r *importRun) requireEmpty() error {
	for _, check := range []struct{ name, from string }{
		{"用户", "user WHERE NOT is_admin"}, {"权限组", "server_group"}, {"套餐", "plan"}, {"节点", "server"}, {"优惠券", "coupon"}, {"订单", "orders"},
		{"邀请码", "invite_code"}, {"工单", "ticket"}, {"公告", "notice"}, {"知识库文章", "knowledge"}, {"支付方式", "payment"},
		{"路由规则", "audit_rule"}, {"礼品卡", "gift_card_template"}, {"流量统计", "stat_server"},
	} {
		var exists bool
		if err := r.tx.QueryRowContext(r.ctx, "SELECT EXISTS (SELECT 1 FROM "+check.from+")").Scan(&exists); err != nil {
			return err
		}
		if exists {
			return fmt.Errorf("面板中已有%s，只能导入到新安装的面板", check.name)
		}
	}
	return nil
}

type installedAdmin struct {
	id          int64
	email, hash string
}

// removeAdmins 删除安装时创建的管理员，空出它们的 ID，由 restoreAdmins 恢复。
func (r *importRun) removeAdmins() ([]installedAdmin, error) {
	rows, err := r.tx.QueryContext(r.ctx, "SELECT id, email, password_hash FROM user FOR UPDATE")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var admins []installedAdmin
	for rows.Next() {
		var a installedAdmin
		if err := rows.Scan(&a.id, &a.email, &a.hash); err != nil {
			return nil, err
		}
		admins = append(admins, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return admins, r.exec("DELETE FROM user")
}

// restoreAdmins 恢复安装时创建的管理员。旧面板有相同邮箱的用户时，把该用户设为管理员并使用安装时的密码。
func (r *importRun) restoreAdmins(admins []installedAdmin) error {
	for _, a := range admins {
		result, err := r.tx.ExecContext(r.ctx, "UPDATE user SET password_hash = ?, is_admin = TRUE, banned = FALSE WHERE email = ?", a.hash, a.email)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil {
			return err
		} else if n > 0 {
			r.report.note("与面板管理员邮箱相同的用户，已设为管理员，密码为安装面板时的密码", a.email)
			continue
		}
		result, err = r.tx.ExecContext(r.ctx, "INSERT INTO user (email, password_hash, is_admin, uuid, subscribe_token) VALUES (?, ?, TRUE, ?, ?)",
			a.email, a.hash, uuid.NewString(), newSubscribeToken())
		if err != nil {
			return err
		}
		id, err := result.LastInsertId()
		if err != nil {
			return err
		}
		if err := r.exec("UPDATE admin_log SET admin_id = ? WHERE admin_email = ?", id, a.email); err != nil {
			return err
		}
	}
	return nil
}

func (r *importRun) exec(query string, args ...any) error {
	_, err := r.tx.ExecContext(r.ctx, query, args...)
	return err
}

// each 读取一张表并计数，fn 返回是否已导入。
func (r *importRun) each(name, table string, required []string, fn func(legacy.Row) (bool, error)) error {
	count := ImportCount{Name: name}
	err := r.source.Each(r.ctx, table, required, func(row legacy.Row) error {
		count.Read++
		imported, err := fn(row)
		if err != nil {
			return fmt.Errorf("导入%s %d 失败：%w", name, row.Int("id"), err)
		}
		if imported {
			count.Imported++
		}
		return nil
	})
	r.report.Counts = append(r.report.Counts, count)
	return err
}

// optional 与 each 相同，旧面板没有这张表时跳过。
func (r *importRun) optional(name, table string, required []string, fn func(legacy.Row) (bool, error)) error {
	if ok, err := r.source.Exists(r.ctx, table); err != nil || !ok {
		return err
	}
	return r.each(name, table, required, fn)
}

// bulkInsert 攒够一批后写入一张表，结束时要调用 flush。
type bulkInsert struct {
	run     *importRun
	into    string
	columns int
	// suffix 是主键重复时的更新内容，为空时重复会报错
	suffix string
	batch  *batch
	bytes  int
}

// maxBulkBytes 避免很长的文字使单条语句超过数据库的上限。
const maxBulkBytes = 1 << 20

// insert 的 into 形如 "表 (列, 列)"。
func (r *importRun) insert(into string) *bulkInsert {
	b := &bulkInsert{run: r, into: into, columns: strings.Count(into, ",") + 1}
	b.batch = newBatch(0, b.columns)
	return b
}

func (b *bulkInsert) add(values ...any) error {
	b.batch.add(values...)
	for _, v := range values {
		if s, ok := v.(string); ok {
			b.bytes += len(s)
		}
	}
	if b.batch.n < batchSize && b.bytes < maxBulkBytes {
		return nil
	}
	return b.flush()
}

func (b *bulkInsert) flush() error {
	if b.batch.n == 0 {
		return nil
	}
	query := "INSERT INTO " + b.into + " VALUES " + b.batch.rows()
	if b.suffix != "" {
		query += " ON DUPLICATE KEY UPDATE " + b.suffix
	}
	err := b.run.exec(query, b.batch.args...)
	b.batch, b.bytes = newBatch(0, b.columns), 0
	return err
}

// clip 去掉不能出现在单行文字中的字符，并截到 limit 个字符。
func clip(s string, limit int) string {
	s = strings.TrimSpace(strings.Map(func(c rune) rune {
		if node.Unprintable(c) {
			return ' '
		}
		return c
	}, strings.ToValidUTF8(s, "")))
	if utf8.RuneCountInString(s) > limit {
		s = strings.TrimSpace(string([]rune(s)[:limit]))
	}
	return s
}

// named 写入名称不能重复的一行，重复时在名称后加上 ID。旧面板允许重名。是否重复取决于数据库的排序规则，因此由数据库判断。
func (r *importRun) named(id int64, name string, insert func(name string) error) (string, error) {
	suffix := fmt.Sprintf(" #%d", id)
	if name = clip(name, 64); name == "" {
		name = strings.TrimSpace(suffix)
	}
	err := insert(name)
	if store.IsDuplicate(err) {
		name = clip(name, 64-len(suffix)) + suffix
		err = insert(name)
	}
	return name, err
}

func (r *importRun) importGroups() error {
	return r.each("权限组", "v2_server_group", nil, func(row legacy.Row) (bool, error) {
		id := row.Int("id")
		_, err := r.named(id, row.Text("name"), func(name string) error {
			return r.exec("INSERT INTO server_group (id, name) VALUES (?, ?)", id, name)
		})
		r.groups[id] = true
		return true, err
	})
}

// legacyPeriod 返回旧面板的周期，Xboard 使用的名称与本程序相同。没有对应的周期时返回 false，如充值。
func legacyPeriod(name string) (billing.Period, bool) {
	if period, ok := legacyPeriods[name]; ok {
		return period, true
	}
	period := billing.Period(name)
	return period, period.Valid()
}

var legacyPeriods = map[string]billing.Period{
	"month_price": billing.Monthly, "quarter_price": billing.Quarterly, "half_year_price": billing.HalfYearly, "year_price": billing.Yearly,
	"two_year_price": billing.TwoYearly, "three_year_price": billing.ThreeYearly, "onetime_price": billing.Onetime, "reset_price": billing.ResetTraffic,
}

// legacyPrices 返回套餐的价格。v2board 每个周期一列，单位为分；Xboard 保存在 prices 中，单位为元。
func legacyPrices(row legacy.Row) (billing.Prices, error) {
	prices := billing.Prices{}
	if row.Has("prices") {
		for name, text := range row.Fields("prices") {
			period, ok := legacyPeriod(name)
			if !ok || text == "" {
				continue
			}
			cents, _, ok := legacyHundredths(text)
			if !ok {
				return nil, fmt.Errorf("价格不正确：%s", text)
			}
			prices[period] = cents
		}
	} else {
		for column, period := range legacyPeriods {
			if cents := row.Optional(column); cents != nil {
				prices[period] = *cents
			}
		}
	}
	if err := prices.Validate(); err != nil {
		return nil, errors.New(httpx.Text(err))
	}
	return prices, nil
}

// legacyHundredths 把小数乘以 100 并四舍五入，用于元转分和倍率转百分比。exact 表示没有舍入。
func legacyHundredths(text string) (n int64, exact, ok bool) {
	value, ok := new(big.Rat).SetString(text)
	if !ok {
		return 0, false, false
	}
	value.Mul(value, big.NewRat(100, 1))
	rounded, ok := new(big.Int).SetString(value.FloatString(0), 10)
	if !ok || !rounded.IsInt64() {
		return 0, false, false
	}
	return rounded.Int64(), value.IsInt(), true
}

func legacyResetMethod(value *int64) (ResetMethod, error) {
	if value == nil {
		return ResetSystem, nil
	}
	switch *value {
	case 0:
		return ResetMonthlyFirst, nil
	case 1:
		return ResetMonthlyAnniversary, nil
	case 2:
		return ResetNever, nil
	case 3:
		return ResetYearlyFirst, nil
	case 4:
		return ResetYearlyAnniversary, nil
	default:
		return "", fmt.Errorf("未知的流量重置方式 %d", *value)
	}
}

// legacyLimit 返回限速、设备数等上限，旧面板用空值或 0 表示不限。
func legacyLimit(value *int64, high int64) *int64 {
	if value == nil || *value <= 0 {
		return nil
	}
	return new(min(*value, high))
}

func legacyTags(row legacy.Row) billing.Tags {
	tags := billing.Tags{}
	for _, tag := range row.List("tags") {
		if tag = clip(tag, 64); tag != "" && len(tags) < maxTags {
			tags = append(tags, tag)
		}
	}
	return tags
}

const (
	maxSpeedLimit  = 1_000_000
	maxDeviceLimit = 10_000
)

func (r *importRun) importPlans() error {
	return r.each("套餐", "v2_plan", []string{"group_id", "transfer_enable"}, func(row legacy.Row) (bool, error) {
		id, group := row.Int("id"), row.Int("group_id")
		if !r.groups[group] {
			if r.noGroup == 0 {
				result, err := r.tx.ExecContext(r.ctx, "INSERT INTO server_group (name) VALUES (?)", "未分组")
				if err != nil {
					return false, err
				}
				if r.noGroup, err = result.LastInsertId(); err != nil {
					return false, err
				}
			}
			group = r.noGroup
			r.report.note("没有权限组的套餐，已放入权限组“未分组”", fmt.Sprintf("套餐 %d", id))
		}
		prices, err := legacyPrices(row)
		if err != nil {
			return false, err
		}
		reset, err := legacyResetMethod(row.Optional("reset_traffic_method"))
		if err != nil {
			return false, err
		}
		if reset == ResetSystem && r.config == nil {
			r.report.note("流量重置跟随系统设置的套餐，请把系统设置中的“默认流量重置方式”设为与旧面板相同", fmt.Sprintf("套餐 %d", id))
		}
		description := strings.ToValidUTF8(row.Text("content"), "")
		if utf8.RuneCountInString(description) > maxPlanDescription {
			description = ""
			r.report.note("描述过长的套餐，没有导入描述", fmt.Sprintf("套餐 %d", id))
		}
		visible := row.Bool("show")
		sellable := visible
		if row.Has("sell") {
			sellable = row.Bool("sell")
		}
		var capacity *int64
		if limit := row.Optional("capacity_limit"); limit != nil {
			capacity = new(min(max(*limit, 0), maxCouponUses))
		}
		name, err := r.named(id, row.Text("name"), func(name string) error {
			return r.exec(`INSERT INTO plan (id, name, group_id, traffic_limit, speed_limit, device_limit, reset_method, prices, visible, sellable, renewable,
				capacity, tags, description, sort, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				id, name, group, min(max(row.Int("transfer_enable"), 0), maxTraffic>>30)<<30, legacyLimit(row.Optional("speed_limit"), maxSpeedLimit),
				legacyLimit(row.Optional("device_limit"), maxDeviceLimit), string(reset), prices, visible, sellable, row.Bool("renew"),
				capacity, legacyTags(row), description, row.Int("sort"), r.time(row, "created_at"))
		})
		r.plans[id] = importedPlan{name, row.Int("group_id"), reset, legacyLimit(row.Optional("device_limit"), maxDeviceLimit) == nil}
		return true, err
	})
}

// time 返回一列时间，没有时使用当前时间。
func (r *importRun) time(row legacy.Row, column string) time.Time {
	if t := row.Time(column); t != nil {
		return *t
	}
	return r.now.UTC()
}

func (r *importRun) importUsers() error {
	// 无法校验的旧密码使用随机密码的哈希，用户通过找回密码重新设置
	unusable, err := bcrypt.GenerateFromPassword([]byte(rand.Text()), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	emails, tokens, telegrams, inviters := map[string]bool{}, map[string]bool{}, map[int64]bool{}, map[int64]int64{}
	users := r.insert(`user (id, email, password_hash, is_admin, banned, uuid, subscribe_token, plan_id, upload, download, traffic_limit,
		speed_limit, device_limit, expired_at, next_reset_at, balance, commission_balance, discount, commission_mode, commission_rate, telegram_id,
		remarks, remind_expire, remind_traffic, last_login_at, created_at)`)
	err = r.each("用户", "v2_user", []string{"email", "password", "uuid", "token", "transfer_enable", "expired_at"}, func(row legacy.Row) (bool, error) {
		id := row.Int("id")
		example := fmt.Sprintf("用户 %d", id)
		email, err := normalizeEmail(row.Text("email"))
		if err != nil {
			r.report.note("邮箱格式不支持的用户，没有导入", example)
			return false, nil
		}
		if emails[email] {
			r.report.note("邮箱与其他用户只有大小写不同的用户，没有导入", example)
			return false, nil
		}
		emails[email] = true

		hash := row.Text("password")
		if _, err := bcrypt.Cost([]byte(hash)); err != nil || row.Text("password_algo") != "" {
			hash = string(unusable)
			r.report.note("密码使用旧算法的用户，需要通过找回密码重新设置", example)
		}
		credential := row.Text("uuid")
		if len(credential) != 36 || uuid.Validate(credential) != nil {
			credential = uuid.NewString()
			r.report.note("UUID 不正确的用户，已重新生成，需要更新订阅", example)
		}
		token := row.Text("token")
		if !tokenPattern.MatchString(token) || tokens[token] {
			token = newSubscribeToken()
			r.report.note("订阅令牌不正确或重复的用户，已重新生成，需要重新导入订阅", example)
		}
		tokens[token] = true

		var planID *int64
		var expiredAt, nextResetAt *time.Time
		traffic := min(max(row.Int("transfer_enable"), 0), maxTraffic)
		if plan, ok := r.plans[row.Int("plan_id")]; ok {
			planID = new(row.Int("plan_id"))
			if row.Optional("expired_at") != nil {
				if expiredAt = row.Time("expired_at"); expiredAt == nil {
					// 旧面板用 0 表示从未开通，这里空值表示长期有效
					expiredAt = new(r.time(row, "created_at"))
				}
			}
			nextResetAt = r.settings.NextReset(plan.reset, r.now, expiredAt)
			if group := row.Int("group_id"); group != plan.group {
				r.report.note("权限组与套餐不同的用户，导入后使用套餐的权限组", example)
			}
		} else if expiry := row.Optional("expired_at"); traffic > 0 && (expiry == nil || *expiry > r.now.Unix()) {
			r.report.note("没有套餐但仍有流量的用户，导入后不能使用节点，请给他们分配套餐", example)
		}
		telegram := row.Optional("telegram_id")
		if telegram != nil && (*telegram == 0 || telegrams[*telegram]) {
			if *telegram != 0 {
				r.report.note("Telegram 账号已被其他用户绑定的用户，已解除绑定", example)
			}
			telegram = nil
		}
		if telegram != nil {
			telegrams[*telegram] = true
		}
		balance, commission := row.Int("balance"), row.Int("commission_balance")
		if balance < 0 || commission < 0 {
			balance, commission = max(balance, 0), max(commission, 0)
			r.report.note("余额为负数的用户，已改为 0", example)
		}
		mode, err := legacyCommissionMode(row.Int("commission_type"))
		if err != nil {
			return false, err
		}
		remind := func(column string) bool { return row.Optional(column) == nil || row.Bool(column) }
		if inviter := row.Int("invite_user_id"); inviter > 0 && inviter != id {
			inviters[id] = inviter
		}
		r.users[id] = email
		return true, users.add(id, email, hash, row.Bool("is_admin"), row.Bool("banned"), credential, token, planID,
			max(row.Int("u"), 0), max(row.Int("d"), 0), traffic, legacyLimit(row.Optional("speed_limit"), maxSpeedLimit),
			legacyLimit(row.Optional("device_limit"), maxDeviceLimit), expiredAt, nextResetAt, balance, commission,
			legacyLimit(row.Optional("discount"), 100), string(mode), legacyLimit(row.Optional("commission_rate"), 100), telegram,
			clip(row.Text("remarks"), 500), remind("remind_expire"), remind("remind_traffic"), row.Time("last_login_at"), r.time(row, "created_at"))
	})
	if err := firstError(err, users.flush()); err != nil {
		return err
	}
	return r.linkInviters(inviters)
}

func legacyCommissionMode(value int64) (CommissionMode, error) {
	switch value {
	case 0:
		return CommissionSystem, nil
	case 1:
		return CommissionEvery, nil
	case 2:
		return CommissionFirst, nil
	default:
		return "", fmt.Errorf("未知的返佣方式 %d", value)
	}
}

// linkInviters 在全部用户写入后填写邀请人，邀请人的 ID 不一定比被邀请的用户小。
func (r *importRun) linkInviters(inviters map[int64]int64) error {
	links := newBatch(0, 2)
	flush := func() error {
		if links.n == 0 {
			return nil
		}
		err := links.updateUsers(r.ctx, r.tx, "id, inviter", "user.inviter_id = t.inviter")
		links = newBatch(0, 2)
		return err
	}
	for id, inviter := range inviters {
		if _, ok := r.users[inviter]; !ok {
			continue
		}
		if links.add(id, inviter); links.n == batchSize {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	return flush()
}

func (r *importRun) importCoupons() error {
	codes := map[string]bool{}
	coupons := r.insert("coupon (id, code, name, type, value, enabled, max_uses, max_per_user, used_count, plan_ids, periods, starts_at, ends_at, created_at)")
	err := r.each("优惠券", "v2_coupon", []string{"code", "type", "value", "limit_period"}, func(row legacy.Row) (bool, error) {
		id := row.Int("id")
		skip := func(reason string) (bool, error) {
			r.report.note(reason+"的优惠券，没有导入", fmt.Sprintf("优惠券 %d", id))
			return false, nil
		}
		code := normalizeCode(row.Text("code"))
		if !couponCodePattern.MatchString(code) || codes[code] {
			return skip("券码重复或格式不支持")
		}
		value := row.Int("value")
		kind := CouponAmount
		switch row.Int("type") {
		case 1:
		case 2:
			kind, value = CouponPercent, min(value, 100)
		default:
			return skip("类型不支持")
		}
		if value < 1 || value > billing.MaxAmount {
			return skip("减免金额不正确")
		}
		periods, plans := billing.Periods{}, billing.PlanIDs{}
		names := row.List("limit_period")
		for _, name := range names {
			if period, ok := legacyPeriod(name); ok {
				periods = append(periods, period)
			}
		}
		ids := row.List("limit_plan_ids")
		for _, text := range ids {
			if n, ok := new(big.Int).SetString(text, 10); ok && n.IsInt64() {
				plans = append(plans, n.Int64())
			}
		}
		// 空数组表示不限定，不能把无法识别的限定变成不限定
		enabled := row.Bool("show")
		if len(periods) < len(names) || len(plans) < len(ids) {
			enabled = false
			r.report.note("限定的周期或套餐不支持的优惠券，已停用，请重新设置限定范围", fmt.Sprintf("优惠券 %d", id))
		}
		// 旧面板的 limit_use 是剩余次数
		maxUses, used := row.Optional("limit_use"), 0
		if maxUses != nil {
			if *maxUses <= 0 {
				maxUses, used = new(int64(1)), 1
			}
			maxUses = new(min(*maxUses, maxCouponUses))
		}
		name := clip(row.Text("name"), 64)
		if name == "" {
			name = code
		}
		codes[code], r.coupons[id] = true, true
		return true, coupons.add(id, code, name, string(kind), value, enabled, maxUses, legacyLimit(row.Optional("limit_use_with_user"), maxCouponUses),
			used, plans, periods, row.Time("started_at"), row.Time("ended_at"), r.time(row, "created_at"))
	})
	return firstError(err, coupons.flush())
}

// legacyOrderType 返回订单类型。流量重置包以周期为准，较早的版本没有单独的类型。
func legacyOrderType(value int64, period billing.Period) (billing.OrderType, error) {
	if period == billing.ResetTraffic {
		return billing.OrderResetTraffic, nil
	}
	switch value {
	case 1:
		return billing.OrderNew, nil
	case 2:
		return billing.OrderRenewal, nil
	case 3:
		return billing.OrderChange, nil
	default:
		return "", fmt.Errorf("未知的订单类型 %d", value)
	}
}

// 旧面板的订单状态与佣金状态。
const (
	legacyOrderPending = iota
	legacyOrderProcessing
	legacyOrderCancelled
	legacyOrderCompleted
	legacyOrderSurplused
)

const (
	legacyCommissionPending = iota
	legacyCommissionPaying
	legacyCommissionPaid
	legacyCommissionInvalid
)

// importOrders 导入订单。未支付的按取消处理，已付款而没有开通的由本程序开通。
func (r *importRun) importOrders() error {
	orders := r.insert(`orders (id, order_no, user_id, user_email, plan_id, plan_name, type, period, status, price, coupon_id, coupon_discount, user_discount,
		surplus_amount, surplus_credit, balance_amount, total_amount, handling_amount, inviter_id, commission_status, commission_amount, commission_paid,
		created_at, paid_at, completed_at, payment_id)`)
	sources, unopened := map[int64][]int64{}, []int64{}
	err := r.each("订单", "v2_order", []string{"period", "status", "total_amount"}, func(row legacy.Row) (bool, error) {
		id, userID := row.Int("id"), row.Int("user_id")
		example := fmt.Sprintf("订单 %d", id)
		skip := func(reason string) (bool, error) {
			r.report.note(reason+"，没有导入", example)
			return false, nil
		}
		email, ok := r.users[userID]
		if !ok {
			return skip("用户不存在的订单")
		}
		balance := max(row.Int("balance_amount"), 0)
		pending := row.Int("status") == legacyOrderPending
		if pending && balance > 0 {
			r.refunds[userID] += balance
			r.report.note("未支付的订单，已取消并退回抵扣的余额", example)
		}
		period, ok := legacyPeriod(row.Text("period"))
		if !ok {
			if row.Int("status") == legacyOrderProcessing {
				return skip("已付款但尚未完成的充值等订单，请先在旧面板中处理")
			}
			return skip("周期不支持的订单，如充值")
		}
		var status billing.OrderStatus
		switch row.Int("status") {
		case legacyOrderPending, legacyOrderCancelled:
			status = billing.OrderCancelled
		case legacyOrderProcessing:
			status = billing.OrderProcessing
		case legacyOrderCompleted:
			status = billing.OrderCompleted
		case legacyOrderSurplused:
			status = billing.OrderSurplused
		default:
			return false, fmt.Errorf("未知的订单状态 %d", row.Int("status"))
		}
		plan, ok := r.plans[row.Int("plan_id")]
		if !ok {
			return skip("套餐不存在的订单")
		}
		no := row.Text("trade_no")
		if no == "" || len(no) > 32 || !isVisibleASCII(no) {
			return skip("订单号格式不支持的订单")
		}
		kind, err := legacyOrderType(row.Int("type"), period)
		if err != nil {
			return false, err
		}

		total, surplus := max(row.Int("total_amount"), 0), max(row.Int("surplus_amount"), 0)
		// v2board 与较早的 Xboard 使用 refund_amount
		credit := min(max(row.Int("surplus_credit"), row.Int("refund_amount"), 0), surplus)
		// 旧面板只记录优惠券与专属折扣的合计
		couponDiscount, userDiscount := int64(0), max(row.Int("discount_amount"), 0)
		var couponID *int64
		if coupon := row.Int("coupon_id"); coupon > 0 {
			couponDiscount, userDiscount = userDiscount, 0
			if r.coupons[coupon] {
				couponID = &coupon
			}
		}
		price := couponDiscount + userDiscount + surplus - credit + balance + total

		commission := r.orderCommission(row, status, total, example)
		paid := r.time(row, "created_at")
		for _, column := range []string{"updated_at", "paid_at"} {
			if t := row.Time(column); t != nil {
				paid = *t
			}
		}
		handling := max(row.Int("handling_amount"), 0)
		paidAt, completedAt := &paid, &paid
		var paymentID *int64
		if payment := row.Int("payment_id"); r.payments[payment] != "" {
			paymentID = &payment
		}
		switch status {
		case billing.OrderCancelled:
			paidAt, completedAt = nil, nil
		case billing.OrderProcessing:
			completedAt = nil
			unopened = append(unopened, id)
			r.report.note("已付款但尚未开通的订单，启动面板后自动开通", example)
		case billing.OrderPending, billing.OrderCompleted, billing.OrderSurplused:
		}
		if paidAt != nil && total+handling > 0 {
			r.received = append(r.received, r.receipt(row, total+handling, paid))
		}
		for _, text := range row.List("surplus_order_ids") {
			if source, err := strconv.ParseInt(text, 10, 64); err == nil && source != id {
				sources[id] = append(sources[id], source)
			}
		}
		r.orders[no] = id
		return true, orders.add(id, no, userID, email, row.Int("plan_id"), plan.name, string(kind), string(period), string(status), price, couponID,
			couponDiscount, userDiscount, surplus, credit, balance, total, handling, commission.inviter, commission.status,
			commission.amount, commission.paid, r.time(row, "created_at"), paidAt, completedAt, paymentID)
	})
	if err := firstError(err, orders.flush()); err != nil {
		return err
	}
	for _, id := range slices.Sorted(maps.Keys(sources)) {
		for _, source := range sources[id] {
			// 被折抵的订单可能没有导入
			if err := r.exec("INSERT IGNORE INTO order_surplus (order_id, source_id) SELECT ?, id FROM orders WHERE id = ?", id, source); err != nil {
				return err
			}
		}
	}
	for _, id := range unopened {
		if err := r.openLater(id); err != nil {
			return err
		}
	}
	for id, amount := range r.refunds {
		if err := r.exec("UPDATE user SET balance = balance + ? WHERE id = ?", amount, id); err != nil {
			return err
		}
	}
	return nil
}

// openLater 安排在面板启动后开通订单。
func (r *importRun) openLater(order int64) error {
	payload, err := marshalStored(openOrderJob{OrderID: order})
	if err != nil {
		return err
	}
	return r.q.EnqueueJob(r.ctx, db.EnqueueJobParams{
		Kind: jobOpenOrder, DedupeKey: sql.NullString{String: fmt.Sprint(order), Valid: true}, Payload: payload, RunAt: jobTime(r.now),
	})
}

type importedCommission struct {
	inviter      *int64
	status       sql.NullString
	amount, paid int64
}

func (r *importRun) orderCommission(row legacy.Row, status billing.OrderStatus, total int64, example string) (out importedCommission) {
	inviter := row.Int("invite_user_id")
	_, known := r.users[inviter]
	if known {
		out.inviter = &inviter
	}
	earned := row.Int("commission_balance")
	// 原版 v2board 按抵扣余额之前的金额计算佣金，可能超过实付金额
	out.amount = min(max(earned, 0), total)
	if out.amount == 0 {
		return out
	}
	state := row.Int("commission_status")
	switch {
	case state == legacyCommissionPaid:
		out.status, out.paid = CommissionPaid.column(), out.amount
		if paid := row.Optional("actual_commission_balance"); paid != nil {
			out.paid = min(max(*paid, 0), out.amount)
		}
	// 旧面板不会给已折抵的订单自动确认佣金
	case !known, status == billing.OrderCancelled, state == legacyCommissionInvalid, state == legacyCommissionPending && status == billing.OrderSurplused:
		out.status = CommissionInvalid.column()
	case state == legacyCommissionPending, state == legacyCommissionPaying:
		out.status = CommissionPending.column()
		if earned > total {
			r.report.note("待发放的佣金超过实付金额的订单，佣金已减少到实付金额", example)
		}
		// 自动确认时，待确认的佣金满 3 天就会改变状态
		if updated := row.Time("updated_at"); state == legacyCommissionPending && status == billing.OrderCompleted && updated != nil && r.now.Sub(*updated) > commissionHold+24*time.Hour {
			r.overdueCommissions = append(r.overdueCommissions, example)
		}
	default:
		out.status = CommissionInvalid.column()
		r.report.note("佣金状态无法识别的订单，佣金已作废", example)
	}
	return out
}

// keepManualCommission 在旧面板由管理员确认佣金时关闭自动确认，否则启动后会发放全部积压的佣金。
func (r *importRun) keepManualCommission() error {
	if len(r.overdueCommissions) == 0 || !r.settings.Invite.CommissionAutoConfirm {
		return nil
	}
	next, err := r.settings.clone()
	if err != nil {
		return err
	}
	next.Invite.CommissionAutoConfirm = false
	r.settings = next
	for _, example := range r.overdueCommissions {
		r.report.note("佣金超过 3 天仍未确认的订单，已关闭系统设置中的“自动确认佣金”，请逐笔确认", example)
	}
	return r.saveSettings("invite")
}

func (r *importRun) importCommissions() error {
	levels := map[int64]int{}
	logs := r.insert("commission_log (order_id, level, user_id, amount, created_at)")
	err := r.each("佣金记录", "v2_commission_log", []string{"trade_no", "get_amount"}, func(row legacy.Row) (bool, error) {
		order, ok := r.orders[row.Text("trade_no")]
		amount := row.Int("get_amount")
		if !ok || amount <= 0 || levels[order] == 3 {
			return false, nil
		}
		// 旧面板没有记录级别，从直接邀请人开始依次写入
		levels[order]++
		var receiver *int64
		if id := row.Int("invite_user_id"); r.users[id] != "" {
			receiver = &id
		}
		return true, logs.add(order, levels[order], receiver, amount, r.time(row, "created_at"))
	})
	return firstError(err, logs.flush())
}

func (r *importRun) importInviteCodes() error {
	seen := map[string]bool{}
	codes := r.insert("invite_code (id, user_id, code, visits, created_at, used_at)")
	err := r.each("邀请码", "v2_invite_code", []string{"code", "status"}, func(row legacy.Row) (bool, error) {
		id, code := row.Int("id"), normalizeInviteCode(row.Text("code"))
		if r.users[row.Int("user_id")] == "" {
			return false, nil
		}
		if code == "" || seen[code] {
			r.report.note("与其他邀请码只有大小写不同或格式不支持的邀请码，没有导入", fmt.Sprintf("邀请码 %d", id))
			return false, nil
		}
		seen[code] = true
		var used *time.Time
		if row.Bool("status") {
			used = new(r.time(row, "updated_at"))
		}
		return true, codes.add(id, row.Int("user_id"), code, max(row.Int("pv"), 0), r.time(row, "created_at"), used)
	})
	return firstError(err, codes.flush())
}

// openBalances 为已有的余额各写一条流水，使之后的流水可以对账。
func (r *importRun) openBalances() error {
	for account, column := range map[Account]string{AccountBalance: "balance", AccountCommission: "commission_balance"} {
		err := r.exec("INSERT INTO balance_log (user_id, account, kind, amount, balance_after, note) SELECT id, ?, ?, "+column+", "+column+", ? FROM user WHERE "+column+" > 0",
			string(account), string(BalanceByAdmin), "从旧面板导入")
		if err != nil {
			return err
		}
	}
	return nil
}

type importedTicket struct {
	id, user        int64
	subject         string
	level           TicketLevel
	open            bool
	created, lastAt time.Time
	waitingSince    *time.Time
	replied, spoken bool
}

func (r *importRun) importTickets() error {
	var list []*importedTicket
	tickets := map[int64]*importedTicket{}
	err := r.each("工单", "v2_ticket", []string{"subject", "level", "status"}, func(row legacy.Row) (bool, error) {
		t := &importedTicket{
			id: row.Int("id"), user: row.Int("user_id"), subject: clip(row.Text("subject"), maxTicketSubject), open: !row.Bool("status"),
			created: r.time(row, "created_at"),
		}
		if r.users[t.user] == "" {
			return false, nil
		}
		switch row.Int("level") {
		case 0:
			t.level = TicketLow
		case 1:
			t.level = TicketMedium
		case 2:
			t.level = TicketHigh
		default:
			return false, fmt.Errorf("未知的工单级别 %d", row.Int("level"))
		}
		t.lastAt, t.waitingSince = t.created, &t.created
		list, tickets[t.id] = append(list, t), t
		return true, nil
	})
	if err != nil {
		return err
	}
	// 回复状态从消息推算：旧面板各版本 reply_status 的含义相反
	err = r.source.Each(r.ctx, "v2_ticket_message", []string{"ticket_id", "user_id", "message"}, func(row legacy.Row) error {
		t := tickets[row.Int("ticket_id")]
		if t == nil {
			return nil
		}
		t.lastAt = r.time(row, "created_at")
		switch fromAdmin := row.Int("user_id") != t.user; {
		case fromAdmin:
			t.replied, t.waitingSince = true, nil
		case t.replied || !t.spoken:
			t.replied, t.waitingSince = false, new(t.lastAt)
		}
		t.spoken = true
		return nil
	})
	if err != nil {
		return err
	}
	rows := r.insert("ticket (id, user_id, subject, level, status, reply_status, created_at, last_message_at, waiting_since)")
	opened := map[int64]bool{}
	for _, t := range slices.Backward(list) {
		// 每个用户最多有一个未关闭的工单，保留最新的
		if t.open && opened[t.user] {
			t.open = false
			r.report.note("用户有多个未关闭的工单，只保留最新的，其余已关闭", fmt.Sprintf("工单 %d", t.id))
		}
		status, reply := TicketClosed, TicketWaiting
		if t.replied {
			reply = TicketReplied
		}
		if t.open {
			opened[t.user], status = true, TicketOpen
		} else {
			t.waitingSince = nil
		}
		if err := rows.add(t.id, t.user, t.subject, string(t.level), string(status), string(reply), t.created, t.lastAt, t.waitingSince); err != nil {
			return err
		}
	}
	if err := rows.flush(); err != nil {
		return err
	}
	messages := r.insert("ticket_message (ticket_id, from_admin, content, created_at)")
	err = r.each("工单消息", "v2_ticket_message", nil, func(row legacy.Row) (bool, error) {
		t := tickets[row.Int("ticket_id")]
		if t == nil {
			return false, nil
		}
		return true, messages.add(t.id, row.Int("user_id") != t.user, strings.ToValidUTF8(row.Text("message"), ""), r.time(row, "created_at"))
	})
	return firstError(err, messages.flush())
}

func (r *importRun) importNotices() error {
	notices := r.insert("notice (id, title, content, image_url, tags, popup, visible, sort, created_at, updated_at)")
	err := r.each("公告", "v2_notice", []string{"title", "content"}, func(row legacy.Row) (bool, error) {
		in := NoticeInput{Title: clip(row.Text("title"), maxTitle), Content: strings.ToValidUTF8(row.Text("content"), ""), ImageURL: row.Text("img_url")}
		example := fmt.Sprintf("公告 %d", row.Int("id"))
		if normalizeImageURL("公告图片", &in.ImageURL) != nil {
			in.ImageURL = ""
			r.report.note("图片不是 https 网址的公告，没有导入图片", example)
		}
		for _, tag := range row.List("tags") {
			// 旧面板用这个标签标记弹窗公告
			if tag == "弹窗" {
				in.Popup = true
			} else if tag = clip(tag, 20); tag != "" && len(in.Tags) < maxNoticeTags {
				in.Tags = append(in.Tags, tag)
			}
		}
		if in.normalize() != nil {
			r.report.note("标题或内容为空的公告，没有导入", example)
			return false, nil
		}
		return true, notices.add(row.Int("id"), in.Title, in.Content, in.ImageURL, in.Tags, in.Popup, row.Bool("show"), row.Int("sort"),
			r.time(row, "created_at"), r.time(row, "updated_at"))
	})
	return firstError(err, notices.flush())
}

func (r *importRun) importKnowledge() error {
	articles := r.insert("knowledge (id, language, category, title, body, public_body, visible, sort, created_at, updated_at)")
	err := r.each("知识库", "v2_knowledge", []string{"language", "category", "title", "body"}, func(row legacy.Row) (bool, error) {
		id, language := row.Int("id"), row.Text("language")
		example := fmt.Sprintf("文章 %d", id)
		title, body, category := clip(row.Text("title"), maxTitle), strings.ToValidUTF8(row.Text("body"), ""), clip(row.Text("category"), 64)
		if normalizeArticle(&title, &body) != nil {
			r.report.note("标题或内容为空的知识库文章，没有导入", example)
			return false, nil
		}
		visible := row.Bool("show")
		if !httpx.SupportedLanguage(language) || category == "" {
			language, category, visible = "zh-CN", cmp.Or(category, "未分类"), false
			r.report.note("语言不支持或没有分类的知识库文章，已隐藏，请选择语言和分类后再显示", example)
		}
		if articleBody(body).validate() != nil {
			visible = false
			r.report.note("受限内容标记不正确的知识库文章，已隐藏，请修改后再显示", example)
		}
		return true, articles.add(id, language, category, title, body, string(articleBody(body).public("\n")), visible, row.Int("sort"),
			r.time(row, "created_at"), r.time(row, "updated_at"))
	})
	return firstError(err, articles.flush())
}
