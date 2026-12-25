package service

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"goboard/internal/httpx"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

type WithdrawalStatus string

const (
	WithdrawalPending  WithdrawalStatus = "pending"
	WithdrawalApproved WithdrawalStatus = "approved"
	// WithdrawalRejected 的金额已退回佣金余额
	WithdrawalRejected WithdrawalStatus = "rejected"
)

func (s WithdrawalStatus) valid() bool {
	switch s {
	case WithdrawalPending, WithdrawalApproved, WithdrawalRejected:
		return true
	default:
		return false
	}
}

const maxWithdrawalAccount = 255

// Withdrawals 管理佣金提现。
type Withdrawals struct {
	store    *store.Store
	settings *SettingsStore
	tickets  *Tickets
}

func NewWithdrawals(s *store.Store, settings *SettingsStore, tickets *Tickets) *Withdrawals {
	return &Withdrawals{store: s, settings: settings, tickets: tickets}
}

type WithdrawalInput struct {
	Amount  int64  `json:"amount"`
	Method  string `json:"method"`
	Account string `json:"account"`
}

// Request 申请提现：立即从佣金余额扣除，并在工单中告知客服，返回工单 ID。
// 工单不写收款账号，它只在提现记录中保存。每个用户同时只能有一笔待审核的提现。
func (w *Withdrawals) Request(ctx context.Context, actor Actor, lang httpx.Language, in WithdrawalInput) (ticketID int64, err error) {
	settings := w.settings.Get()
	if !settings.Invite.WithdrawEnabled {
		return 0, httpx.Conflict("暂不支持提现")
	}
	if !slices.Contains(settings.Invite.WithdrawMethods, in.Method) {
		return 0, httpx.Invalid("提现方式不正确")
	}
	if err := requireText("收款账号", &in.Account, maxWithdrawalAccount); err != nil {
		return 0, err
	}
	if in.Amount <= 0 || in.Amount < settings.Invite.WithdrawMin {
		return 0, httpx.Invalid("未达到最低提现金额")
	}
	userID := actor.UserID
	err = w.store.TxReadCommitted(ctx, func(_ *sql.Tx, q *db.Queries) error {
		user, err := actor.lock(ctx, q, userID)
		if err != nil {
			return err
		}
		pending, err := q.HasPendingWithdrawal(ctx, &userID)
		if err != nil {
			return err
		}
		if pending {
			return httpx.Conflict("有待审核的提现，请等待审核后再申请")
		}
		ticketID, err = w.tickets.Submit(ctx, q, userID, TicketInput{
			Subject: lang.Text("提现申请"), Level: TicketHigh,
			Content: lang.Text("申请提现 %s，提现方式：%s", settings.Site.CurrencySymbol+csvMoney(in.Amount), in.Method),
		})
		if err != nil {
			return err
		}
		id, err := q.CreateWithdrawal(ctx, db.CreateWithdrawalParams{
			UserID: &userID, UserEmail: user.Email, Amount: in.Amount, Method: in.Method, Account: in.Account,
			TicketID: ticketID, Language: string(lang),
		})
		if err != nil {
			return err
		}
		return BalanceChange{UserID: userID, Account: AccountCommission, Kind: BalanceWithdraw, Amount: -in.Amount, Ref: withdrawalRef(id)}.Apply(ctx, q)
	})
	return ticketID, err
}

// withdrawalRef 是余额流水中的关联编号。
func withdrawalRef(id int64) string { return fmt.Sprintf("W%d", id) }

// Review 由管理员 operator 审核提现，驳回时退回佣金余额，结果回复到工单。每笔提现只能审核一次。
func (w *Withdrawals) Review(ctx context.Context, operator Actor, id int64, status WithdrawalStatus, note string) error {
	if err := normalizeText("备注", &note, maxNote); err != nil {
		return err
	}
	return w.store.TxReadCommitted(ctx, func(_ *sql.Tx, q *db.Queries) error {
		found, err := q.WithdrawalByID(ctx, id)
		if err != nil {
			return notFound(err)
		}
		// 有待审核提现的用户不能删除，因此用户已删除的都审核过
		if found.UserID == nil {
			return errWithdrawalReviewed
		}
		if _, err := operator.lock(ctx, q, *found.UserID); err != nil {
			return err
		}
		row, err := q.LockWithdrawal(ctx, id)
		if err != nil {
			return err
		}
		if WithdrawalStatus(row.Status) != WithdrawalPending {
			return errWithdrawalReviewed
		}
		if err := q.ReviewWithdrawal(ctx, db.ReviewWithdrawalParams{Status: string(status), Note: note, OperatorID: &operator.UserID, ID: id}); err != nil {
			return err
		}
		lang, amount := httpx.Language(row.Language), w.settings.Get().Site.CurrencySymbol+csvMoney(row.Amount)
		var reply string
		switch status {
		case WithdrawalApproved:
			reply = lang.Text("提现 %s 已通过。", amount)
		case WithdrawalRejected:
			reply = lang.Text("提现 %s 已驳回，金额已退回佣金余额。", amount)
			err := BalanceChange{
				UserID: *row.UserID, Account: AccountCommission, Kind: BalanceWithdraw, Amount: row.Amount, Ref: withdrawalRef(id),
				OperatorID: &operator.UserID, Note: note,
			}.Apply(ctx, q)
			if err != nil {
				return err
			}
		case WithdrawalPending:
			panic("审核结果不正确")
		}
		if note != "" {
			reply += "\n\n" + note
		}
		return w.tickets.Answer(ctx, q, row.TicketID, reply)
	})
}

var errWithdrawalReviewed = httpx.Conflict("该提现已审核过，请刷新后查看")

// Own 返回用户自己的提现，新的在前。
func (w *Withdrawals) Own(ctx context.Context, userID int64, page httpx.Page) ([]db.Withdrawal, int64, error) {
	total, err := w.store.CountUserWithdrawals(ctx, &userID)
	if err != nil {
		return nil, 0, err
	}
	rows, err := w.store.UserWithdrawals(ctx, db.UserWithdrawalsParams{UserID: &userID, Limit: page.Limit, Offset: page.Offset})
	return rows, total, err
}

// List 返回管理端的提现列表，query 匹配邮箱的一部分，空串表示不限。
func (w *Withdrawals) List(ctx context.Context, status WithdrawalStatus, query string, page httpx.Page) ([]db.ListWithdrawalsRow, int64, error) {
	if status != "" && !status.valid() {
		return nil, 0, httpx.Invalid("提现状态不正确")
	}
	pattern, ok := "", true
	if strings.TrimSpace(query) != "" {
		if pattern, ok = emailPattern(query); !ok {
			return nil, 0, nil
		}
	}
	total, err := w.store.CountWithdrawals(ctx, db.CountWithdrawalsParams{Status: string(status), Pattern: pattern})
	if err != nil {
		return nil, 0, err
	}
	rows, err := w.store.ListWithdrawals(ctx, db.ListWithdrawalsParams{
		Status: string(status), Pattern: pattern, Limit: page.Limit, Offset: page.Offset,
	})
	return rows, total, err
}
