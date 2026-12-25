package service

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"goboard/internal/httpx"
	"goboard/internal/pay"
	"goboard/internal/store/db"
)

// Notify 处理支付平台的回调，返回应答内容。返回错误时应答失败状态，由支付平台重试。
// 停用的支付方式仍然处理，用户可能在停用前已经付款。
func (p *Payments) Notify(ctx context.Context, token string, n *pay.Notification, ip string) (ack string, err error) {
	// 回调地址会出现在用户的浏览器里，只有被接受的回调不占次数
	if !p.rejected.Take(ip) {
		return "", httpx.ErrRateLimited
	}
	defer func() {
		if err == nil {
			p.rejected.Refund(ip)
		}
	}()
	if len(token) > 32 || !isVisibleASCII(token) {
		return "", httpx.ErrNotFound
	}
	row, err := p.store.PaymentByToken(ctx, token)
	if err != nil {
		return "", notFound(err)
	}
	m, err := newPaymentMethod(&row)
	if err != nil {
		return "", err
	}
	info := m.Gateway.Info()
	if !info.Complete(m.config) {
		return "", errors.New("支付方式缺少必填的配置")
	}
	n.URL = func(reference string) string {
		if isVisibleASCII(reference) && reference != "" && len(reference) <= 128 {
			if address, err := p.store.CheckoutNotifyURL(ctx, db.CheckoutNotifyURLParams{PaymentID: m.ID, Reference: reference}); err == nil {
				return address
			}
		}
		return p.NotifyURL(m)
	}
	receipt, err := m.Gateway.Notify(ctx, p.Client, m.config, n)
	if err != nil {
		issue, rejected := m.gatewayIssue(err)
		issue.IP = ip
		p.report(ctx, m, issue)
		if rejected {
			err = httpx.ErrBadRequest
		}
		return "", err
	}
	if receipt == nil {
		return info.Ack, nil
	}
	if _, err := p.confirm(ctx, m, receipt, ip); err != nil {
		return "", err
	}
	return info.Ack, nil
}

// gatewayIssue 把支付平台的错误转换为异常记录，rejected 表示拒绝收款，而不是查询失败。
func (m *PaymentMethod) gatewayIssue(err error) (issue paymentIssue, rejected bool) {
	if r, ok := errors.AsType[*pay.Rejection](err); ok {
		return paymentIssue{
			Kind: rejectionKind(r.Reason), OrderNo: r.CheckoutNo, TransactionNo: r.TransactionNo, Expected: r.Expected, Received: r.Received,
		}, true
	}
	return paymentIssue{Kind: issueQuery, Received: m.describe(err)}, false
}

func rejectionKind(r pay.RejectReason) paymentIssueKind {
	switch r {
	case pay.BadSignature:
		return issueSignature
	case pay.WrongMerchant:
		return issueMerchant
	case pay.Malformed:
		return issueMalformed
	case pay.Uncredited:
		return issueUncredited
	default:
		panic("未知的拒绝原因：" + string(r))
	}
}

// confirm 核对支付平台确认的收款并入账，返回这笔付款入账的站点金额。收款必须来自验签通过的回调或主动查询。
// 金额与发起支付时不同仍按实付金额入账，由 Orders.Pay 存入余额，同时提醒管理员。
func (p *Payments) confirm(ctx context.Context, m *PaymentMethod, r *pay.Receipt, ip string) (int64, error) {
	report := func(kind paymentIssueKind, expected, received string) {
		p.report(ctx, m, paymentIssue{
			Kind: kind, OrderNo: r.CheckoutNo, TransactionNo: r.TransactionNo, Expected: expected, Received: received, IP: ip,
		})
	}
	reject := func(kind paymentIssueKind, expected, received string) (int64, error) {
		report(kind, expected, received)
		return 0, httpx.ErrBadRequest
	}
	if r.TransactionNo == "" || len(r.TransactionNo) > 255 || !isVisibleASCII(r.TransactionNo) {
		return reject(issueMalformed, "", strings.TrimSpace("transaction "+r.Amount+" "+r.Currency))
	}
	if !validOrderNo(r.CheckoutNo) {
		return reject(issueOrder, "", "")
	}
	// 必须由这个支付方式发起：同一商户的其他支付方式也能验证这笔收款的签名
	c, err := p.store.CheckoutByNo(ctx, r.CheckoutNo)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if err != nil || c.PaymentID != m.ID || r.Reference != "" && c.Reference != r.Reference {
		return reject(issueOrder, "", "")
	}
	// 平台没有提供币种时，单号已证明用的是当时请求的币种
	if c.Currency != r.Currency && (r.Currency != "" || r.Reference == "") {
		return reject(issueCurrency, c.Currency, r.Currency)
	}
	charge, received := c.Charge+" "+c.Currency, r.Amount+" "+c.Currency
	amount := c.Amount
	// 平台没有提供金额时，单号已证明付的是当时请求的金额
	if r.Amount != "" || r.Reference == "" {
		var ok bool
		if amount, ok = pay.Restore(r.Amount, c.Charge, c.Amount); !ok || amount <= 0 {
			return reject(issueAmount, charge, received)
		}
		if !pay.SameAmount(r.Amount, c.Charge) {
			report(issueAmount, charge, received)
		}
	}
	order, err := p.store.OrderByID(ctx, c.OrderID)
	if err != nil {
		return 0, err
	}
	err = p.orders.Pay(ctx, Payment{
		OrderNo: order.OrderNo, PaymentID: m.ID, Gateway: m.Payment.Gateway, TransactionNo: r.TransactionNo, Amount: amount, Handling: c.HandlingAmount,
	})
	if err != nil {
		return 0, err
	}
	known, err := p.store.CreditedTransaction(ctx, db.CreditedTransactionParams{
		OrderID: order.ID, Gateway: sql.NullString{String: m.Payment.Gateway, Valid: true}, TransactionNo: r.TransactionNo,
	})
	if err != nil {
		return 0, err
	}
	// 流水已由另一个支付方式入账：两者是不同的商户，流水号碰巧相同，这笔款项没有入账
	if known.PaymentID == nil || *known.PaymentID != m.ID {
		report(issueDuplicate, charge, cmp.Or(r.Amount, c.Charge)+" "+c.Currency)
		return amount, nil
	}
	// 同一流水只入账一次，之后又收到的款项（如少付的发票继续付款）只能由人工处理
	if known.Amount < amount {
		report(issueUncredited, charge, received)
	}
	return known.Amount, nil
}

// SyncResult 是主动查询一个订单的结果。
type SyncResult struct {
	// Checked 是查询过的支付次数，Unsupported 是平台不支持查询的次数，Failed 是查询失败或核对不符的次数，
	// Remaining 是时间用尽、没有查询的次数
	Checked     int `json:"checked"`
	Unsupported int `json:"unsupported"`
	Failed      int `json:"failed"`
	Remaining   int `json:"remaining"`
	// Received 是支付平台确认已收到的金额（分），包括此前已入账的
	Received int64 `json:"received"`
	// Errors 是支付平台返回的失败原因，已去重
	Errors []string `json:"errors"`
}

const syncWorkers = 8

// Sync 向支付平台查询订单的付款情况，补上丢失的回调。重复执行不会重复入账。
func (p *Payments) Sync(ctx context.Context, adminID, orderID int64) (*SyncResult, error) {
	if !p.syncs.Take(fmt.Sprint(adminID)) {
		return nil, httpx.ErrRateLimited
	}
	if _, err := p.store.OrderByID(ctx, orderID); err != nil {
		return nil, notFound(err)
	}
	checkouts, err := p.store.OrderCheckouts(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if len(checkouts) == 0 {
		return nil, httpx.Conflict("该订单没有发起过在线支付")
	}
	methods := map[int64]*PaymentMethod{}
	for _, c := range checkouts {
		if methods[c.PaymentID] != nil {
			continue
		}
		row, err := p.store.PaymentByID(ctx, c.PaymentID)
		if err != nil {
			return nil, err
		}
		if methods[c.PaymentID], err = newPaymentMethod(&row); err != nil {
			return nil, err
		}
	}
	var (
		out      = &SyncResult{Errors: []string{}}
		mu       sync.Mutex
		workers  errgroup.Group
		deadline = time.Now().Add(p.SyncTime)
	)
	workers.SetLimit(syncWorkers)
	for _, c := range checkouts {
		m := methods[c.PaymentID]
		querier, ok := m.Gateway.(pay.Querier)
		if !ok {
			mu.Lock()
			out.Unsupported++
			mu.Unlock()
			continue
		}
		workers.Go(func() error {
			if time.Now().After(deadline) {
				mu.Lock()
				defer mu.Unlock()
				out.Remaining++
				return nil
			}
			received, reason, err := p.query(ctx, m, querier, &c)
			if err != nil && !errors.Is(err, httpx.ErrBadRequest) {
				return err
			}
			mu.Lock()
			defer mu.Unlock()
			if reason != "" && !slices.Contains(out.Errors, reason) {
				out.Errors = append(out.Errors, reason)
			}
			if err != nil {
				out.Failed++
				return nil
			}
			out.Checked++
			out.Received += received
			return nil
		})
	}
	return out, workers.Wait()
}

// query 查询一次支付并入账。查询失败或核对不符时返回 httpx.ErrBadRequest，reason 是可以显示给管理员的原因。
func (p *Payments) query(ctx context.Context, m *PaymentMethod, q pay.Querier, c *db.PaymentCheckout) (received int64, reason string, err error) {
	receipt, err := q.Query(ctx, p.Client, m.config, c.CheckoutNo, c.Reference)
	if err != nil {
		issue, rejected := m.gatewayIssue(err)
		issue.OrderNo = c.CheckoutNo
		p.report(ctx, m, issue)
		if !rejected {
			reason = m.Name + "：" + m.describe(err)
		}
		return 0, reason, httpx.ErrBadRequest
	}
	if receipt == nil {
		return 0, "", nil
	}
	if receipt.CheckoutNo != c.CheckoutNo {
		p.report(ctx, m, paymentIssue{
			Kind: issueOrder, OrderNo: c.CheckoutNo, TransactionNo: receipt.TransactionNo, Expected: c.CheckoutNo, Received: receipt.CheckoutNo,
		})
		return 0, "", httpx.ErrBadRequest
	}
	received, err = p.confirm(ctx, m, receipt, "")
	return received, "", err
}
