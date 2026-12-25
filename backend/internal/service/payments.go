package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/pay"
	"goboard/internal/ratelimit"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// Payments 管理支付方式、发起支付并处理回调。收款由 Orders.Pay 入账。
type Payments struct {
	store    *store.Store
	settings *SettingsStore
	orders   *Orders
	// Client 访问支付平台
	Client *pay.Client
	// creating 合并同一订单同时发起的相同支付，避免在支付平台重复下单
	creating singleflight.Group
	// checkouts 按用户限制发起支付的次数，rejected 按来源限制未被接受的回调
	checkouts *ratelimit.Limiter
	rejected  *ratelimit.Visitors
	// syncs 按管理员限制主动查询的次数
	syncs *ratelimit.Limiter
	// SyncTime 之后不再开始新的查询，加上单次查询的时间应小于反向代理默认的 60 秒超时
	SyncTime time.Duration
}

func NewPayments(s *store.Store, settings *SettingsStore, orders *Orders) *Payments {
	return &Payments{
		store: s, settings: settings, orders: orders, Client: pay.NewClient(),
		checkouts: ratelimit.New(30, 10*time.Minute), rejected: ratelimit.NewVisitors(120, 600, 10*time.Minute),
		syncs: ratelimit.New(100, 10*time.Minute), SyncTime: 30 * time.Second,
	}
}

// PaymentInput 是管理员可编辑的支付方式。
type PaymentInput struct {
	Name    string `json:"name"`
	IconURL string `json:"icon_url"`
	// Gateway 创建后不能修改
	Gateway string `json:"gateway"`
	// Config 中的密钥为 SecretMask 时表示不修改
	Config pay.Config `json:"config"`
	// NotifyOrigin 是接收回调的网址，为空时使用用户端网址
	NotifyOrigin string `json:"notify_origin"`
	FeeFixed     int64  `json:"fee_fixed"`
	// FeeRate 的单位为 0.01%
	FeeRate int32 `json:"fee_rate"`
	// ExchangeRate 是 1 单位站点货币折合的结算货币，两者相同时为空
	ExchangeRate string `json:"exchange_rate"`
	Enabled      bool   `json:"enabled"`
}

// PaymentMethod 是一个支付方式及其配置。
type PaymentMethod struct {
	db.Payment
	Gateway pay.Gateway
	config  pay.Config
}

func newPaymentMethod(row *db.Payment) (*PaymentMethod, error) {
	m := &PaymentMethod{Payment: *row, Gateway: pay.Find(row.Gateway)}
	if m.Gateway == nil {
		return nil, fmt.Errorf("支付方式 %d 使用了未知的支付平台：%s", row.ID, row.Gateway)
	}
	if err := json.Unmarshal(row.GatewayConfig, &m.config); err != nil {
		return nil, fmt.Errorf("支付方式 %d 的配置不正确：%w", row.ID, err)
	}
	return m, nil
}

// MaskedConfig 返回可以显示的配置，密钥已遮盖。
func (m *PaymentMethod) MaskedConfig() pay.Config {
	out := pay.Config{}
	for _, f := range m.Gateway.Info().Fields {
		if out[f.Key] = m.config[f.Key]; f.Kind == pay.FieldSecret {
			out[f.Key] = Secret(m.config[f.Key]).masked()
		}
	}
	return out
}

// Currency 是结算货币。
func (m *PaymentMethod) Currency() string { return m.Gateway.Info().CurrencyOf(m.config) }

// rate 返回从站点货币换算到结算货币的汇率，不需要换算时为空；需要换算而没有填写汇率时返回 false。
func (m *PaymentMethod) rate(site string) (string, bool) {
	if m.Currency() == site {
		return "", true
	}
	return m.ExchangeRate, m.ExchangeRate != ""
}

// fee 计算手续费，百分比部分四舍五入到分。
func (m *PaymentMethod) fee(total int64) int64 {
	return (total*int64(m.FeeRate)+5000)/10_000 + m.FeeFixed
}

// NotifyURL 返回回调地址，没有设置网址时返回空串。
func (p *Payments) NotifyURL(m *PaymentMethod) string {
	origin := m.NotifyOrigin
	if origin == "" {
		origin = p.settings.Get().Site.SiteURL
	}
	if origin == "" {
		return ""
	}
	return origin + "/api/v1/user/payments/notify/" + m.Token
}

func (p *Payments) List(ctx context.Context) ([]*PaymentMethod, error) {
	rows, err := p.store.ListPayments(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*PaymentMethod, len(rows))
	for i := range rows {
		if out[i], err = newPaymentMethod(&rows[i]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// normalize 整理并校验 in，old 是修改前的配置。
func (in *PaymentInput) normalize(site SiteSettings, old pay.Config) (err error) {
	gateway := pay.Find(in.Gateway)
	if gateway == nil {
		return httpx.Invalid("支付平台不正确")
	}
	if site.SiteURL == "" {
		return httpx.Invalid("请先在系统设置中填写用户端网址")
	}
	if in.Name, err = normalizeName(in.Name); err != nil {
		return err
	}
	if err := normalizeImageURL("图标地址", &in.IconURL); err != nil {
		return err
	}
	if !normalizeOrigin(&in.NotifyOrigin) || len(in.NotifyOrigin) > 255 {
		return httpx.Invalid("回调网址格式应为 https://域名")
	}
	if in.FeeFixed < 0 || in.FeeFixed > billing.MaxAmount {
		return httpx.Invalid("固定手续费不正确")
	}
	if in.FeeRate < 0 || in.FeeRate > 10_000 {
		return httpx.Invalid("手续费比例应在 0 到 100% 之间")
	}
	info := gateway.Info()
	var kept []httpx.Term
	for _, f := range info.Fields {
		if f.Kind == pay.FieldSecret && in.Config[f.Key] == SecretMask && old[f.Key] != "" {
			kept = append(kept, f.Label)
		}
	}
	config := pay.Config{}
	for key, value := range in.Config {
		if value == SecretMask {
			value = old[key]
		}
		config[key] = value
	}
	if in.Config, err = info.Normalize(config); err != nil {
		return err
	}
	if err := gateway.Validate(in.Config); err != nil {
		return err
	}
	for _, f := range info.Fields {
		if f.Kind != pay.FieldURL {
			continue
		}
		if err := checkHost(f.Label, hostname(old[f.Key]), hostname(in.Config[f.Key]), kept); err != nil {
			return err
		}
	}
	in.ExchangeRate = strings.TrimSpace(in.ExchangeRate)
	if err := pay.ValidateRate(in.ExchangeRate); err != nil {
		return err
	}
	if currency := info.CurrencyOf(in.Config); currency == site.Currency {
		in.ExchangeRate = ""
	} else if in.ExchangeRate == "" {
		return httpx.Invalidf("结算货币 %s 与站点货币不同，请填写汇率", currency)
	}
	return nil
}

func (p *Payments) Create(ctx context.Context, operator Actor, in PaymentInput) (id int64, err error) {
	if err := in.normalize(p.settings.Get().Site, nil); err != nil {
		return 0, err
	}
	config, err := json.Marshal(in.Config)
	if err != nil {
		return 0, err
	}
	err = p.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if err := operator.confirm(ctx, q); err != nil {
			return err
		}
		id, err = q.CreatePayment(ctx, db.CreatePaymentParams{
			Token: rand.Text(), Gateway: in.Gateway, Name: in.Name, IconUrl: in.IconURL, GatewayConfig: config, NotifyOrigin: in.NotifyOrigin,
			FeeFixed: in.FeeFixed, FeeRate: in.FeeRate, ExchangeRate: in.ExchangeRate, Enabled: in.Enabled,
		})
		return err
	})
	return id, err
}

func (p *Payments) Update(ctx context.Context, operator Actor, id int64, in PaymentInput) error {
	return p.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		row, err := q.LockPayment(ctx, id)
		if err != nil {
			return notFound(err)
		}
		if err := operator.confirm(ctx, q); err != nil {
			return err
		}
		old, err := newPaymentMethod(&row)
		if err != nil {
			return err
		}
		if in.Gateway != row.Gateway {
			return httpx.Invalid("不能更换支付平台，请新建支付方式")
		}
		// 事务可能重新执行，不能修改 in
		next := in
		if err := next.normalize(p.settings.Get().Site, old.config); err != nil {
			return err
		}
		config, err := json.Marshal(next.Config)
		if err != nil {
			return err
		}
		return q.UpdatePayment(ctx, db.UpdatePaymentParams{
			Name: next.Name, IconUrl: next.IconURL, GatewayConfig: config, NotifyOrigin: next.NotifyOrigin, FeeFixed: next.FeeFixed,
			FeeRate: next.FeeRate, ExchangeRate: next.ExchangeRate, Enabled: next.Enabled, ID: id,
		})
	})
}

// SetEnabled 启用或停用支付方式。停用后仍处理已发起支付的回调。
func (p *Payments) SetEnabled(ctx context.Context, id int64, enabled bool) error {
	return affected(p.store.SetPaymentEnabled(ctx, db.SetPaymentEnabledParams{Enabled: enabled, ID: id}))
}

// paymentGrace 是发起支付后仍可能收到付款的时间，期间不能删除支付方式，否则无法处理回调。
const paymentGrace = 24 * time.Hour

func (p *Payments) Delete(ctx context.Context, id int64) error {
	return p.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if _, err := q.LockPayment(ctx, id); err != nil {
			return notFound(err)
		}
		used, err := q.PaymentUsedSince(ctx, db.PaymentUsedSinceParams{PaymentID: id, CreatedAt: time.Now().UTC().Add(-paymentGrace)})
		if err != nil {
			return err
		}
		if used {
			return httpx.Conflict("24 小时内有订单使用该支付方式，请先停用，稍后再删除")
		}
		return q.DeletePayment(ctx, id)
	})
}

// Sort 按 ids 的顺序排列，ids 必须包含全部支付方式。
func (p *Payments) Sort(ctx context.Context, ids []int64) error {
	return p.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		existing, err := q.LockPayments(ctx)
		if err != nil {
			return err
		}
		if !slices.Equal(slices.Sorted(slices.Values(ids)), existing) {
			return httpx.Conflict("支付方式列表已变化，请刷新后重试")
		}
		for i, id := range ids {
			if err := q.UpdatePaymentSort(ctx, db.UpdatePaymentSortParams{Sort: int32(i + 1), ID: id}); err != nil {
				return err
			}
		}
		return nil
	})
}

// PaymentOffer 是订单使用某个支付方式时的金额。
type PaymentOffer struct {
	*PaymentMethod
	// Handling 是手续费，Payable 是含手续费的应付金额
	Handling, Payable int64
	// Charge 是以结算货币计的应付金额
	Charge string
	// Converted 表示结算货币与站点货币不同
	Converted bool
	// previous 是该订单上次以相同条件发起的支付，没有时为 nil
	previous *db.PaymentCheckout
}

// offer 计算金额，不能使用时返回 nil。checkouts 是订单已发起的支付，最近的在前。
func (p *Payments) offer(m *PaymentMethod, order *db.Order, checkouts []db.PaymentCheckout) *PaymentOffer {
	site := p.settings.Get().Site
	rate, ok := m.rate(site.Currency)
	if !ok || site.SiteURL == "" {
		return nil
	}
	out := &PaymentOffer{PaymentMethod: m, Handling: m.fee(order.TotalAmount), Converted: rate != ""}
	out.Payable = order.TotalAmount + out.Handling
	out.Charge = pay.Convert(out.Payable, rate, m.Currency())
	i := slices.IndexFunc(checkouts, func(c db.PaymentCheckout) bool {
		return c.PaymentID == m.ID && c.Currency == m.Currency() && c.Charge == out.Charge && c.Amount == out.Payable &&
			c.HandlingAmount == out.Handling && c.CreatedAt.After(m.UpdatedAt)
	})
	if i >= 0 {
		out.previous = &checkouts[i]
	}
	return out
}

// Offers 返回用户的待支付订单可以使用的支付方式。
func (p *Payments) Offers(ctx context.Context, userID int64, orderNo string) ([]*PaymentOffer, error) {
	order, err := p.orders.ByNo(ctx, userID, orderNo)
	if err != nil || order.Status != billing.OrderPending {
		return nil, err
	}
	rows, err := p.store.EnabledPayments(ctx)
	if err != nil {
		return nil, err
	}
	checkouts, err := p.store.OrderCheckouts(ctx, order.ID)
	if err != nil {
		return nil, err
	}
	var out []*PaymentOffer
	for i := range rows {
		m, err := newPaymentMethod(&rows[i])
		if err != nil {
			return nil, err
		}
		if offer := p.offer(m, order, checkouts); offer != nil {
			out = append(out, offer)
		}
	}
	return out, nil
}

// CheckoutRequest 是用户选择的支付方式，Payable 是页面上显示的应付金额。
type CheckoutRequest struct {
	PaymentID int64 `json:"payment_id"`
	Payable   int64 `json:"payable"`
}

const (
	// checkoutReuse 是重复点击时沿用上次付款入口的时间
	checkoutReuse = 10 * time.Minute
	// checkoutMargin 内即将失效的付款入口不再使用
	checkoutMargin = time.Minute
	// minCheckoutLeft 是发起支付时订单至少剩余的时间
	minCheckoutLeft = time.Minute
)

var errPaymentUnavailable = httpx.New(http.StatusBadGateway, "payment_unavailable", "暂时无法发起支付，请稍后重试或更换支付方式")

// Checkout 发起支付，返回付款入口。
func (p *Payments) Checkout(ctx context.Context, userID int64, orderNo string, in CheckoutRequest) (*pay.Checkout, error) {
	order, err := p.orders.ByNo(ctx, userID, orderNo)
	if err != nil {
		return nil, err
	}
	if !p.checkouts.Take(fmt.Sprint(userID)) {
		return nil, httpx.ErrRateLimited
	}
	// 用户在等待期间离开页面时继续完成，使同时发起的另一个请求仍能得到结果
	ctx = context.WithoutCancel(ctx)
	out, err, _ := p.creating.Do(fmt.Sprint(order.ID, " ", in.PaymentID, " ", in.Payable), func() (any, error) {
		return p.checkout(ctx, order.ID, in)
	})
	if err != nil {
		return nil, err
	}
	return out.(*pay.Checkout), nil
}

func (p *Payments) checkout(ctx context.Context, orderID int64, in CheckoutRequest) (*pay.Checkout, error) {
	order, err := p.store.OrderByID(ctx, orderID)
	if err != nil {
		return nil, err
	}
	deadline := order.CreatedAt.Add(OrderTTL)
	if order.Status != billing.OrderPending || time.Until(deadline) < minCheckoutLeft {
		return nil, errNotPending
	}
	row, err := p.store.PaymentByID(ctx, in.PaymentID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !row.Enabled {
		return nil, httpx.Conflict("该支付方式已停用，请重新选择")
	}
	if err != nil {
		return nil, err
	}
	m, err := newPaymentMethod(&row)
	if err != nil {
		return nil, err
	}
	checkouts, err := p.store.OrderCheckouts(ctx, order.ID)
	if err != nil {
		return nil, err
	}
	offer := p.offer(m, &order, checkouts)
	if offer == nil {
		return nil, httpx.Conflict("该支付方式已停用，请重新选择")
	}
	if offer.Payable != in.Payable {
		return nil, httpx.New(http.StatusConflict, "quote_changed", "支付金额已更新，请确认后重新支付")
	}
	if c := offer.previous; c != nil && time.Since(c.CreatedAt) < checkoutReuse && (c.ExpiresAt == nil || time.Until(*c.ExpiresAt) > checkoutMargin) {
		out := &pay.Checkout{Kind: pay.CheckoutKind(c.Kind), Target: c.Target, Reference: c.Reference, ExpiresAt: c.ExpiresAt}
		return out, p.selectPayment(ctx, order.ID, offer, nil)
	}

	site := p.settings.Get().Site
	// 以订单号开头，便于在支付平台核对；易支付等平台的商户订单号最长 32 位
	no, notifyURL := order.OrderNo+rand.Text()[:5], p.NotifyURL(m)
	out, err := m.Gateway.Create(ctx, p.Client, m.config, pay.Order{
		No: no, Amount: offer.Charge, Currency: m.Currency(), SiteName: site.Name,
		NotifyURL: notifyURL, ReturnURL: site.SiteURL + "/orders/" + order.OrderNo, Deadline: deadline,
	})
	if err == nil && (len(out.Reference) > 128 || !isVisibleASCII(out.Reference) || len(out.Target) > 8<<10) {
		err = errors.New("支付平台返回的付款地址不正确")
	}
	if err != nil {
		p.report(ctx, m, paymentIssue{Kind: issueCheckout, OrderNo: order.OrderNo, Received: m.describe(err)})
		return nil, errPaymentUnavailable
	}
	return out, p.selectPayment(ctx, order.ID, offer, &createdCheckout{out, no, notifyURL})
}

// createdCheckout 是新的付款入口，以及发起时交给支付平台的商户订单号和回调地址。
type createdCheckout struct {
	*pay.Checkout
	no, notifyURL string
}

// selectPayment 把支付方式和手续费写入订单。created 不为 nil 时一并保存新的付款入口，
// 必须在返回给用户之前完成，处理回调时要用到它。
func (p *Payments) selectPayment(ctx context.Context, orderID int64, offer *PaymentOffer, created *createdCheckout) error {
	return p.store.TxReadCommitted(ctx, func(_ *sql.Tx, q *db.Queries) error {
		_, order, err := p.orders.lock(ctx, q, orderID)
		if err != nil {
			return err
		}
		if order.Status != billing.OrderPending {
			return errNotPending
		}
		if created != nil {
			err := q.CreateCheckout(ctx, db.CreateCheckoutParams{
				OrderID: orderID, PaymentID: offer.ID, CheckoutNo: created.no, NotifyUrl: created.notifyURL, Amount: offer.Payable, HandlingAmount: offer.Handling, Currency: offer.Currency(),
				Charge: offer.Charge, Reference: created.Reference, Kind: string(created.Kind), Target: created.Target, ExpiresAt: created.ExpiresAt,
			})
			if store.IsMissingReference(err) {
				return httpx.Conflict("该支付方式已停用，请重新选择")
			}
			if err != nil {
				return err
			}
		}
		return q.SelectOrderPayment(ctx, db.SelectOrderPaymentParams{PaymentID: &offer.ID, HandlingAmount: offer.Handling, ID: orderID})
	})
}

type paymentIssueKind string

const (
	issueSignature paymentIssueKind = "signature"
	issueMerchant  paymentIssueKind = "merchant"
	issueMalformed paymentIssueKind = "malformed"
	// issueOrder 表示订单不存在，或没有用该支付方式发起过支付
	issueOrder    paymentIssueKind = "order"
	issueCurrency paymentIssueKind = "currency"
	issueAmount   paymentIssueKind = "amount"
	// issueUncredited 表示平台收到了款项，但没有全部入账，需要人工处理
	issueUncredited paymentIssueKind = "uncredited"
	// issueDuplicate 表示流水号与该订单在其他支付方式下的收款相同，这笔款项没有入账
	issueDuplicate paymentIssueKind = "duplicate"
	// issueCheckout、issueQuery 表示支付平台拒绝或无法处理面板的请求
	issueCheckout paymentIssueKind = "checkout"
	issueQuery    paymentIssueKind = "query"
)

// paymentIssue 是需要管理员关注的问题。Expected、Received 会显示给管理员，不能包含密钥。
type paymentIssue struct {
	Kind paymentIssueKind
	// OrderNo 是订单号或商户订单号。TransactionNo 区分同一订单的不同付款
	OrderNo, TransactionNo, Expected, Received string
	IP                                         string
}

// clean 去掉密钥和控制字符并限制长度，用于要保存或显示的文字。
func (m *PaymentMethod) clean(s string) string {
	return oneLine(m.Gateway.Info().Redact(m.config, s), 255)
}

// describe 把支付平台返回的错误转换为可以保存、只显示给管理员的文字，不含密钥和签名。
func (m *PaymentMethod) describe(err error) string {
	text := err.Error()
	if e, ok := errors.AsType[*pay.StatusError](err); ok {
		text = strings.TrimSpace(fmt.Sprintf("HTTP %d %s", e.Status, e.Body))
	}
	return m.clean(hideSignatures(m.Gateway.Info().Redact(m.config, text)))
}

// resolveOrderNo 把商户订单号转换为订单号，不是面板发起的支付时原样返回。
func (p *Payments) resolveOrderNo(ctx context.Context, no string) string {
	if !validOrderNo(no) {
		return no
	}
	c, err := p.store.CheckoutByNo(ctx, no)
	if err != nil {
		return no
	}
	order, err := p.store.OrderByID(ctx, c.OrderID)
	if err != nil {
		return no
	}
	return order.OrderNo
}

// report 保存问题并写入日志。保存失败不影响调用方。
func (p *Payments) report(ctx context.Context, m *PaymentMethod, issue paymentIssue) {
	if issue.OrderNo = p.resolveOrderNo(ctx, issue.OrderNo); !validOrderNo(issue.OrderNo) {
		issue.Received = strings.TrimSpace(issue.OrderNo + " " + issue.Received)
		issue.OrderNo = ""
	}
	if len(issue.TransactionNo) > 255 || !isVisibleASCII(issue.TransactionNo) {
		issue.TransactionNo = ""
	}
	issue.Expected, issue.Received = m.clean(issue.Expected), m.clean(issue.Received)
	slog.WarnContext(ctx, "支付异常", "payment", m.ID, "gateway", m.Payment.Gateway, "kind", issue.Kind, "order", issue.OrderNo, "transaction", issue.TransactionNo,
		"expected", issue.Expected, "received", issue.Received, "ip", issue.IP)
	err := p.store.RecordPaymentIssue(ctx, db.RecordPaymentIssueParams{
		PaymentID: m.ID, Kind: string(issue.Kind), OrderNo: issue.OrderNo, TransactionNo: issue.TransactionNo, Expected: issue.Expected, Received: issue.Received, Ip: issue.IP,
	})
	if err != nil {
		slog.ErrorContext(ctx, "保存支付异常失败", "err", err)
	}
}

// Issues 返回支付异常，最近发生的在前。
func (p *Payments) Issues(ctx context.Context, page httpx.Page) ([]db.ListPaymentIssuesRow, int64, error) {
	total, err := p.store.CountPaymentIssues(ctx)
	if err != nil {
		return nil, 0, err
	}
	rows, err := p.store.ListPaymentIssues(ctx, db.ListPaymentIssuesParams{Limit: page.Limit, Offset: page.Offset})
	return rows, total, err
}

// PurgeIssues 删除 90 天没有再次发生的支付异常。
func (p *Payments) PurgeIssues(ctx context.Context) error {
	return p.store.PurgePaymentIssues(ctx, time.Now().UTC().AddDate(0, 0, -90))
}
