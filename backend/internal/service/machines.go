package service

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"goboard/internal/httpx"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// Machines 管理机器。一台机器用一个 soga 进程对接属于它的全部节点。
type Machines struct {
	store  *store.Store
	routes *Routes
}

func NewMachines(s *store.Store, routes *Routes) *Machines {
	return &Machines{store: s, routes: routes}
}

type MachineInput struct {
	Name    string `json:"name"`
	Notes   string `json:"notes"`
	Enabled bool   `json:"enabled"`
	// ServerIDs 是属于机器的全部节点，修改时不提交表示保持不变
	ServerIDs []int64 `json:"server_ids,omitempty"`
}

const maxMachineNotes = 500

func (in *MachineInput) normalize() (err error) {
	if in.Name, err = normalizeName(in.Name); err != nil {
		return err
	}
	in.Notes = strings.TrimSpace(in.Notes)
	invalid := func(r rune) bool { return r != '\n' && unicode.IsControl(r) }
	if utf8.RuneCountInString(in.Notes) > maxMachineNotes || strings.ContainsFunc(in.Notes, invalid) {
		return httpx.Invalidf("备注最多 %d 个字符", maxMachineNotes)
	}
	if len(in.ServerIDs) > maxServerBatch {
		return httpx.Invalidf("每次最多操作 %d 个节点", maxServerBatch)
	}
	return nil
}

// lockServers 锁定选择的节点。先锁节点再锁机器，与修改节点、删除机器的顺序一致。
func (in *MachineInput) lockServers(ctx context.Context, q *db.Queries) error {
	if len(in.ServerIDs) == 0 {
		return nil
	}
	rows, err := q.LockServers(ctx, in.ServerIDs)
	if err != nil {
		return err
	}
	isChild := func(s db.Server) bool { return s.ParentID != nil }
	if len(rows) != len(in.ServerIDs) || slices.ContainsFunc(rows, isChild) {
		return errServersChanged
	}
	return nil
}

func (in *MachineInput) attachServers(ctx context.Context, q *db.Queries, id int64) error {
	if len(in.ServerIDs) == 0 {
		return nil
	}
	return q.AttachMachineServers(ctx, db.AttachMachineServersParams{MachineID: &id, Ids: in.ServerIDs})
}

func (m *Machines) Create(ctx context.Context, operator Actor, in MachineInput) (id int64, err error) {
	if err := in.normalize(); err != nil {
		return 0, err
	}
	err = m.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if err := in.lockServers(ctx, q); err != nil {
			return err
		}
		id, err = q.CreateMachine(ctx, db.CreateMachineParams{
			Name: in.Name, Notes: in.Notes, Enabled: in.Enabled, Token: newAPIKey(), ConfigToken: newConfigToken(),
		})
		if err != nil {
			return err
		}
		if err := in.attachServers(ctx, q, id); err != nil {
			return err
		}
		return operator.confirm(ctx, q)
	})
	return id, translate(err)
}

func (m *Machines) Update(ctx context.Context, id int64, in MachineInput) error {
	if err := in.normalize(); err != nil {
		return err
	}
	return translate(m.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if err := in.lockServers(ctx, q); err != nil {
			return err
		}
		if in.ServerIDs != nil {
			if err := q.DetachMachineServers(ctx, &id); err != nil {
				return err
			}
		}
		err := affected(q.UpdateMachine(ctx, db.UpdateMachineParams{Name: in.Name, Notes: in.Notes, Enabled: in.Enabled, ID: id}))
		if err != nil {
			return err
		}
		return in.attachServers(ctx, q, id)
	}))
}

// Delete 先解除节点的归属再删除机器，节点本身保留。
func (m *Machines) Delete(ctx context.Context, id int64) error {
	return translate(m.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if err := q.DetachMachineServers(ctx, &id); err != nil {
			return err
		}
		return affected(q.DeleteMachine(ctx, id))
	}))
}

func (m *Machines) ResetToken(ctx context.Context, operator Actor, id int64) (string, error) {
	token := newAPIKey()
	return token, m.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if err := affected(q.UpdateMachineToken(ctx, db.UpdateMachineTokenParams{Token: token, ID: id})); err != nil {
			return err
		}
		return operator.confirm(ctx, q)
	})
}

func (m *Machines) ResetConfigToken(ctx context.Context, operator Actor, id int64) (string, error) {
	token := newConfigToken()
	return token, m.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if err := affected(q.UpdateMachineConfigToken(ctx, db.UpdateMachineConfigTokenParams{ConfigToken: token, ID: id})); err != nil {
			return err
		}
		return operator.confirm(ctx, q)
	})
}

// MachineDetail 是机器及属于它的节点。
type MachineDetail struct {
	db.Machine
	Servers []db.Server
	// SkippedRules 是无法在这台机器上生效的路由规则名称
	SkippedRules []string
}

func (m *Machines) Get(ctx context.Context, id int64) (*MachineDetail, error) {
	machine, err := m.store.MachineByID(ctx, id)
	if err != nil {
		return nil, notFound(err)
	}
	servers, err := m.store.MachineServers(ctx, &id)
	if err != nil {
		return nil, err
	}
	config, err := m.routes.config(ctx, enabledServers(servers))
	if err != nil {
		return nil, err
	}
	return &MachineDetail{Machine: machine, Servers: servers, SkippedRules: orEmpty(config.skipped)}, nil
}

func enabledServers(servers []db.Server) []db.Server {
	var out []db.Server
	for _, s := range servers {
		if s.Enabled {
			out = append(out, s)
		}
	}
	return out
}
