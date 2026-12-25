package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/node"
	"goboard/internal/online"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// Catalog 管理权限组、套餐和节点。
type Catalog struct {
	store    *store.Store
	settings *SettingsStore
	tracker  *online.Tracker
}

func NewCatalog(s *store.Store, settings *SettingsStore, tracker *online.Tracker) *Catalog {
	return &Catalog{store: s, settings: settings, tracker: tracker}
}

func (c *Catalog) CreateGroup(ctx context.Context, name string) (int64, error) {
	name, err := normalizeName(name)
	if err != nil {
		return 0, err
	}
	id, err := c.store.CreateGroup(ctx, name)
	return id, translate(err)
}

func (c *Catalog) UpdateGroup(ctx context.Context, id int64, name string) error {
	name, err := normalizeName(name)
	if err != nil {
		return err
	}
	return translate(affected(c.store.UpdateGroup(ctx, db.UpdateGroupParams{Name: name, ID: id})))
}

func (c *Catalog) DeleteGroup(ctx context.Context, id int64) error {
	return translate(affected(c.store.DeleteGroup(ctx, id)))
}

type PlanInput struct {
	Name         string         `json:"name"`
	GroupID      int64          `json:"group_id"`
	TrafficLimit int64          `json:"traffic_limit"`
	SpeedLimit   *int32         `json:"speed_limit"`
	DeviceLimit  *int32         `json:"device_limit"`
	ResetMethod  ResetMethod    `json:"reset_method"`
	Prices       billing.Prices `json:"prices"`
	Visible      bool           `json:"visible"`
	Sellable     bool           `json:"sellable"`
	Renewable    bool           `json:"renewable"`
	// Capacity 是人数上限，nil 表示不限
	Capacity    *int32       `json:"capacity"`
	Tags        billing.Tags `json:"tags"`
	Description string       `json:"description"`
	Sort        int32        `json:"sort"`
}

const (
	maxTags            = 20
	maxPlanDescription = 10_000
)

func (in *PlanInput) normalize() (err error) {
	if in.Name, err = normalizeName(in.Name); err != nil {
		return err
	}
	if !in.ResetMethod.valid() {
		return httpx.Invalid("流量重置方式不正确")
	}
	if err := in.Prices.Validate(); err != nil {
		return err
	}
	if in.Capacity != nil && *in.Capacity < 0 {
		return httpx.Invalid("人数上限不能小于 0")
	}
	if err := normalizeTags(in.Tags); err != nil {
		return err
	}
	if utf8.RuneCountInString(in.Description) > maxPlanDescription {
		return httpx.Invalidf("套餐描述最多 %d 个字符", maxPlanDescription)
	}
	return validateLimits(in.TrafficLimit, in.SpeedLimit, in.DeviceLimit)
}

func normalizeTags(tags billing.Tags) (err error) {
	if len(tags) > maxTags {
		return httpx.Invalidf("标签最多 %d 个", maxTags)
	}
	for i, tag := range tags {
		if tags[i], err = normalizeName(tag); err != nil {
			return err
		}
	}
	return nil
}

func (c *Catalog) CreatePlan(ctx context.Context, in PlanInput) (int64, error) {
	if err := in.normalize(); err != nil {
		return 0, err
	}
	id, err := c.store.CreatePlan(ctx, db.CreatePlanParams{
		Name: in.Name, GroupID: in.GroupID, TrafficLimit: in.TrafficLimit, SpeedLimit: in.SpeedLimit,
		DeviceLimit: in.DeviceLimit, ResetMethod: string(in.ResetMethod), Prices: in.Prices, Visible: in.Visible,
		Sellable: in.Sellable, Renewable: in.Renewable, Capacity: in.Capacity, Tags: in.Tags,
		Description: in.Description, Sort: in.Sort,
	})
	return id, translate(err)
}

// UpdatePlan 修改套餐，syncUsers 为真时把额度、限速和设备数同步给已有用户。
func (c *Catalog) UpdatePlan(ctx context.Context, id int64, in PlanInput, syncUsers bool) error {
	if err := in.normalize(); err != nil {
		return err
	}
	return translate(c.store.Tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		old, err := q.LockPlan(ctx, id)
		if err != nil {
			return notFound(err)
		}
		err = q.UpdatePlan(ctx, db.UpdatePlanParams{
			Name: in.Name, GroupID: in.GroupID, TrafficLimit: in.TrafficLimit, SpeedLimit: in.SpeedLimit,
			DeviceLimit: in.DeviceLimit, ResetMethod: string(in.ResetMethod), Prices: in.Prices, Visible: in.Visible,
			Sellable: in.Sellable, Renewable: in.Renewable, Capacity: in.Capacity, Tags: in.Tags,
			Description: in.Description, Sort: in.Sort, ID: id,
		})
		if err != nil {
			return err
		}
		if old.ResetMethod != string(in.ResetMethod) {
			if err := c.settings.Get().rescheduleResets(ctx, tx, q, id, in.ResetMethod); err != nil {
				return err
			}
		}
		if !syncUsers {
			return nil
		}
		return q.SyncPlanUsers(ctx, db.SyncPlanUsersParams{
			TrafficLimit: in.TrafficLimit, SpeedLimit: in.SpeedLimit, DeviceLimit: in.DeviceLimit, PlanID: &id,
		})
	}))
}

// PlanSwitches 是列表中可以直接切换的开关。
type PlanSwitches struct {
	Visible   bool `json:"visible"`
	Sellable  bool `json:"sellable"`
	Renewable bool `json:"renewable"`
}

func (c *Catalog) SetPlanSwitches(ctx context.Context, id int64, in PlanSwitches) error {
	return affected(c.store.UpdatePlanSwitches(ctx, db.UpdatePlanSwitchesParams{
		Visible: in.Visible, Sellable: in.Sellable, Renewable: in.Renewable, ID: id,
	}))
}

// SortPlans 按 ids 的顺序排列套餐，ids 必须包含全部套餐。
func (c *Catalog) SortPlans(ctx context.Context, ids []int64) error {
	return c.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		plans, err := q.LockPlans(ctx)
		if err != nil {
			return err
		}
		existing := make([]int64, len(plans))
		for i, plan := range plans {
			existing[i] = plan.ID
		}
		if !slices.Equal(slices.Sorted(slices.Values(ids)), existing) {
			return httpx.Conflict("套餐列表已变化，请刷新后重试")
		}
		for i, id := range ids {
			if err := q.UpdatePlanSort(ctx, db.UpdatePlanSortParams{Sort: int32(i + 1), ID: id}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (c *Catalog) DeletePlan(ctx context.Context, id int64) error {
	return translate(c.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if _, err := q.LockPlan(ctx, id); err != nil {
			return notFound(err)
		}
		if trial := c.settings.Get().Site.TrialPlanID; trial != nil && *trial == id {
			return httpx.Conflict("该套餐是试用套餐，不能删除")
		}
		return affected(q.DeletePlan(ctx, id))
	}))
}

func normalizeName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if n := utf8.RuneCountInString(s); n < 1 || n > 64 || !utf8.ValidString(s) || strings.ContainsFunc(s, node.Unprintable) {
		return "", httpx.Invalid("名称长度应为 1 到 64 个字符")
	}
	return s, nil
}

func newAPIKey() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// newConfigToken 的格式与 FillConfigTokens 相同。
func newConfigToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

var configTokenPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// translate 把数据库约束错误转成可以展示给管理员的错误。
func translate(err error) error {
	var e *httpx.Error
	switch {
	case err == nil || errors.As(err, &e):
		return err
	case store.IsDuplicate(err) && strings.Contains(err.Error(), "uk_node_id"):
		return httpx.Conflict("节点 ID 已被使用")
	case store.IsDuplicate(err):
		return httpx.Conflict("名称已被使用")
	case store.IsReferenced(err):
		return httpx.Conflict("仍在使用中，不能删除")
	case store.IsMissingReference(err) && strings.Contains(err.Error(), "fk_server_machine"):
		return httpx.Invalid("机器不存在")
	case store.IsMissingReference(err) && strings.Contains(err.Error(), "fk_rule_outbound"):
		return httpx.Invalid("出站不存在")
	case store.IsMissingReference(err):
		return httpx.Invalid("权限组不存在")
	default:
		return err
	}
}
