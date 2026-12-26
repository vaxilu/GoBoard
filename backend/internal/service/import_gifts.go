package service

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"time"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/legacy"
)

func (r *importRun) importGifts() error {
	for _, step := range []func() error{r.importGiftTemplates, r.importGiftCodes, r.importGiftUsages, r.importGiftcards} {
		if err := step(); err != nil {
			return err
		}
	}
	// 兑换赠送套餐的礼品卡之前的订单不再参与折抵，见 LockSubscriptionOrders
	return r.exec(`UPDATE gift_card_usage u SET reset_log_id =
		(SELECT COALESCE(MAX(l.id), 0) FROM traffic_reset_log l WHERE l.user_id = u.user_id AND l.created_at <= u.created_at) WHERE plan_name <> ''`)
}

// legacyReward 转换一份奖励，其中的套餐不包括在内。
func legacyReward(s legacySettings) billing.GiftReward {
	amount := func(name string, high int64) int64 {
		n, _, _ := legacyHundredths(s.text(name))
		return min(max(n/100, 0), high)
	}
	return billing.GiftReward{
		Balance: amount("balance", billing.MaxAmount), Traffic: amount("transfer_enable", maxGiftTraffic), Days: int32(amount("expire_days", maxGiftDays)),
		Devices: int32(amount("device_limit", 1000)), ResetTraffic: s.flag("reset_package"),
	}
}

// saveGiftTemplate 检查并写入模板，不符合要求时返回 false。
func (r *importRun) saveGiftTemplate(id int64, in GiftTemplateInput, created time.Time) (bool, error) {
	if err := in.normalize(r.ctx, r.q, billing.GiftRules{}); err != nil {
		r.report.note("不能使用的礼品卡，没有导入", fmt.Sprintf("%s（%s）", cmp.Or(in.Name, fmt.Sprint("礼品卡 ", id)), httpx.Text(err)))
		return false, nil
	}
	r.giftTemplates[id] = in
	return true, r.exec(`INSERT INTO gift_card_template (id, name, description, type, enabled, plan_id, plan_days, reward, pool, rules, sort, icon_url, background_url, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, in.Name, in.Description, string(in.Type), in.Enabled, in.PlanID, in.PlanDays, in.Reward,
		in.Pool, in.Rules, in.Sort, in.IconURL, in.BackgroundURL, created)
}

func (r *importRun) importGiftTemplates() error {
	return r.optional("礼品卡模板", "v2_gift_card_template", []string{"name", "type", "rewards"}, func(row legacy.Row) (bool, error) {
		id := row.Int("id")
		rewards, conditions, limits := legacySettings(row.Object("rewards")), legacySettings(row.Object("conditions")), legacySettings(row.Object("limits"))
		in := GiftTemplateInput{
			Name: cmp.Or(clip(row.Text("name"), 64), fmt.Sprintf("礼品卡 %d", id)), Description: clip(row.Text("description"), 500), Enabled: row.Bool("status"),
			Reward: legacyReward(rewards), Sort: int32(min(max(row.Int("sort"), 0), 1_000_000)), IconURL: row.Text("icon"), BackgroundURL: row.Text("background_image"),
			Rules: billing.GiftRules{
				PaidUsersOnly: conditions.flag("paid_user_only"), InvitedOnly: conditions.flag("require_invite"),
				MaxPerUser:    legacyGiftLimit(limits.number("max_use_per_user"), maxCouponUses),
				CooldownHours: legacyGiftLimit(limits.number("cooldown_hours"), 24*365),
			},
		}
		for _, image := range []*string{&in.IconURL, &in.BackgroundURL} {
			if normalizeImageURL("图标地址", image) != nil {
				*image = ""
				r.report.note("图标或背景图不是 https 网址的礼品卡，没有导入图片", in.Name)
			}
		}
		if conditions.flag("new_user_only") {
			in.Rules.NewUserDays = legacyGiftLimit(cmp.Or(conditions.number("new_user_max_days"), 7), maxGiftDays)
		}
		if rate, _, ok := legacyHundredths(rewards.text("invite_reward_rate")); ok {
			in.Rules.InviterPercent = int32(min(max(rate, 0), 100))
		}
		r.readGiftBonus(&in, row)
		disable := func(reason string) {
			in.Enabled = false
			r.report.note(reason+"的礼品卡，已停用", in.Name)
		}
		switch row.Int("type") {
		case 1:
			in.Type = GiftGeneral
		case 2:
			in.Type = GiftPlan
			// 旧面板的套餐礼品卡只使用套餐自己的有效期
			in.Reward.Days, in.Reward.ResetTraffic = 0, false
			if plan := int64(rewards.number("plan_id")); r.plans[plan].name != "" {
				in.PlanID, in.PlanDays = &plan, legacyGiftLimit(rewards.number("plan_validity_days"), maxGiftDays)
				if in.Reward.Devices > 0 && r.plans[plan].unlimitedDevices {
					in.Reward.Devices = 0
				}
			}
		case 3:
			in.Type = GiftMystery
			items, _ := rewards.find("random_rewards").([]any)
			for _, item := range items {
				fields, _ := item.(map[string]any)
				in.Pool = append(in.Pool, billing.GiftPoolItem{GiftReward: legacyReward(fields), Weight: int32(legacySettings(fields).number("weight"))})
			}
		default:
			r.report.note("类型不支持的礼品卡，没有导入", in.Name)
			return false, nil
		}
		if allowed := conditions.list("allowed_plans"); in.Type != GiftPlan && len(allowed) > 0 {
			for _, text := range allowed {
				if plan, err := strconv.ParseInt(text, 10, 64); err == nil && r.plans[plan].name != "" {
					in.Rules.PlanIDs = append(in.Rules.PlanIDs, plan)
				}
			}
			if len(in.Rules.PlanIDs) == 0 {
				disable("限定的套餐都不存在")
			}
		}
		return r.saveGiftTemplate(id, in, r.time(row, "created_at"))
	})
}

// legacyGiftLimit 返回次数或天数的上限，旧面板用 0 表示不限。
func legacyGiftLimit(n int, high int64) *int32 {
	if limit := legacyLimit(new(int64(n)), high); limit != nil {
		return new(int32(*limit))
	}
	return nil
}

// readGiftBonus 读取节日倍数。旧面板要求同时有开始和结束时间，否则不生效。
func (r *importRun) readGiftBonus(in *GiftTemplateInput, row legacy.Row) {
	special := legacySettings(row.Object("special_config"))
	bonus, _, ok := legacyHundredths(special.text("festival_bonus"))
	from, to := int64(special.number("start_time")), int64(special.number("end_time"))
	if ok && bonus > 100 && from > 0 && to > 0 {
		in.Rules.BonusPercent = new(int32(min(bonus, 1000)))
		in.Rules.BonusFrom, in.Rules.BonusTo = new(time.Unix(from, 0).UTC()), new(time.Unix(to, 0).UTC())
	}
}

// giftBatch 返回旧面板一个批次对应的批次 ID，用到时才创建。
func (r *importRun) giftBatch(template int64, name string, created time.Time) (int64, error) {
	// 批次号在旧面板中可以是任意文字
	sum := sha256.Sum256([]byte(name))
	hash := hex.EncodeToString(sum[:])
	key := fmt.Sprintf("import-%d-%s", template, hash[:32])
	if id := r.giftBatches[key]; id > 0 {
		return id, nil
	}
	result, err := r.tx.ExecContext(r.ctx, "INSERT INTO gift_card_batch (template_id, request_id, request_hash, created_at) VALUES (?, ?, ?, ?)", template, key, hash, created)
	if err != nil {
		return 0, err
	}
	r.giftBatches[key], err = result.LastInsertId()
	return r.giftBatches[key], err
}

func (r *importRun) importGiftCodes() error {
	seen := map[string]bool{}
	codes := r.insert("gift_card_code (id, code, template_id, batch_id, enabled, max_uses, used_count, expires_at, created_at)")
	err := r.optional("礼品卡兑换码", "v2_gift_card_code", []string{"template_id", "code", "status"}, func(row legacy.Row) (bool, error) {
		id, template, code := row.Int("id"), row.Int("template_id"), normalizeCode(row.Text("code"))
		if _, ok := r.giftTemplates[template]; !ok {
			return false, nil
		}
		if !giftCodePattern.MatchString(code) || seen[code] {
			r.report.note("重复或格式不支持的礼品卡兑换码，没有导入", fmt.Sprintf("兑换码 %d", id))
			return false, nil
		}
		seen[code] = true
		used := min(max(row.Int("usage_count"), 0), maxGiftCodeUses)
		uses := min(max(row.Int("max_usage"), used, 1), maxGiftCodeUses)
		enabled := true
		switch row.Int("status") {
		case 0:
		case 1:
			// 状态为已使用而次数没有用完时，旧面板也不能再兑换
			used = max(used, 1)
			uses = used
		case 2, 3:
			enabled = false
		default:
			return false, fmt.Errorf("未知的兑换码状态 %d", row.Int("status"))
		}
		batch, err := r.giftBatch(template, row.Text("batch_id"), r.time(row, "created_at"))
		if err != nil {
			return false, err
		}
		r.giftCodes[id] = template
		return true, codes.add(id, code, template, batch, enabled, uses, used, row.Time("expires_at"), r.time(row, "created_at"))
	})
	return firstError(err, codes.flush())
}

const giftUsageColumns = "gift_card_usage (code_id, template_id, user_id, reward, plan_name, plan_days, bonus_percent, inviter_id, inviter_reward, created_at)"

func (r *importRun) importGiftUsages() error {
	type use struct{ code, user int64 }
	seen := map[use]bool{}
	usages := r.insert(giftUsageColumns)
	err := r.optional("礼品卡使用记录", "v2_gift_card_usage", []string{"code_id", "user_id", "rewards_given"}, func(row legacy.Row) (bool, error) {
		key := use{row.Int("code_id"), row.Int("user_id")}
		template, ok := r.giftCodes[key.code]
		if !ok || seen[key] {
			return false, nil
		}
		seen[key] = true
		var user, inviter *int64
		if r.users[key.user] != "" {
			user = &key.user
		}
		given := legacySettings(row.Object("rewards_given"))
		inviterReward := legacyReward(row.Object("invite_rewards"))
		if id := row.Int("invite_user_id"); r.users[id] != "" && inviterReward != (billing.GiftReward{}) {
			inviter = &id
		}
		var planName string
		var planDays *int32
		if plan, ok := r.plans[int64(given.number("plan_id"))]; ok {
			planName, planDays = plan.name, legacyGiftLimit(given.number("plan_validity_days"), maxGiftDays)
		}
		bonus, _, ok := legacyHundredths(row.Text("multiplier_applied"))
		if !ok || bonus < 100 {
			bonus = 100
		}
		return true, usages.add(key.code, template, user, legacyReward(given), planName, planDays, min(bonus, 1000), inviter, inviterReward, r.time(row, "created_at"))
	})
	return firstError(err, usages.flush())
}

// importGiftcards 导入部分 v2board 版本的礼品卡，它没有模板，每张卡单独保存奖励。奖励相同的卡共用一个模板。
func (r *importRun) importGiftcards() error {
	type content struct {
		name              string
		kind, value, plan int64
	}
	templates, seen := map[content]int64{}, map[string]bool{}
	codes := r.insert("gift_card_code (id, code, template_id, batch_id, enabled, max_uses, used_count, expires_at, created_at)")
	usages := r.insert(giftUsageColumns)
	err := r.optional("礼品卡", "v2_giftcard", []string{"code", "type", "value"}, func(row legacy.Row) (bool, error) {
		id, code := row.Int("id"), normalizeCode(row.Text("code"))
		card := content{cmp.Or(clip(row.Text("name"), 64), fmt.Sprintf("礼品卡 %d", id)), row.Int("type"), max(row.Int("value"), 0), row.Int("plan_id")}
		if !giftCodePattern.MatchString(code) || seen[code] {
			r.report.note("重复或格式不支持的礼品卡兑换码，没有导入", fmt.Sprintf("兑换码 %d", id))
			return false, nil
		}
		seen[code] = true
		created := r.time(row, "created_at")
		template, ok := templates[card]
		if !ok {
			in := GiftTemplateInput{Name: card.name, Type: GiftGeneral, Enabled: true}
			switch card.kind {
			case 1:
				in.Reward.Balance = card.value
			case 2:
				in.Reward.Days = int32(min(card.value, maxGiftDays))
			case 3:
				in.Reward.Traffic = min(card.value, maxGiftTraffic>>30) << 30
			case 4:
				in.Reward.ResetTraffic = true
			case 5:
				in.Type = GiftPlan
				if r.plans[card.plan].name != "" {
					in.PlanID, in.PlanDays = &card.plan, legacyGiftLimit(int(card.value), maxGiftDays)
				}
			default:
				r.report.note("类型不支持的礼品卡，没有导入", card.name)
				return false, nil
			}
			saved, err := r.saveGiftTemplate(id, in, created)
			if err != nil {
				return false, err
			}
			if saved {
				template = id
			}
			templates[card] = template
		}
		if template == 0 {
			return false, nil
		}
		in := r.giftTemplates[template]
		batch, err := r.giftBatch(template, "", created)
		if err != nil {
			return false, err
		}
		var users []int64
		for _, text := range row.List("used_user_ids") {
			if user, err := strconv.ParseInt(text, 10, 64); err == nil && !slices.Contains(users, user) {
				users = append(users, user)
			}
		}
		// 旧面板的 limit_use 是剩余次数，空值为不限
		used, uses := int64(len(users)), int64(maxGiftCodeUses)
		if left := row.Optional("limit_use"); left != nil {
			uses = min(max(used+max(*left, 0), 1), maxGiftCodeUses)
			if *left <= 0 && used == 0 {
				used = 1
			}
		}
		enabled := true
		if from := row.Time("started_at"); from != nil && from.After(r.now) {
			enabled = false
			r.report.note("还没有到开始时间的礼品卡，已停用，请在开始时启用", card.name)
		}
		if err := codes.add(id, code, template, batch, enabled, uses, min(used, uses), row.Time("ended_at"), created); err != nil {
			return false, err
		}
		if len(users) == 0 {
			return true, nil
		}
		// 使用记录引用兑换码，先写入兑换码
		if err := codes.flush(); err != nil {
			return false, err
		}
		var planName string
		if in.PlanID != nil {
			planName = r.plans[*in.PlanID].name
		}
		for _, user := range users {
			if r.users[user] == "" {
				continue
			}
			err := usages.add(id, template, user, in.Reward, planName, in.PlanDays, 100, nil, billing.GiftReward{}, r.time(row, "updated_at"))
			if err != nil {
				return false, err
			}
		}
		return true, nil
	})
	return firstError(err, codes.flush(), usages.flush())
}
