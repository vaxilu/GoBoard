package service

import (
	"context"
	"database/sql"
	"maps"
	"slices"
	"sync"
	"time"

	"goboard/internal/store/db"
)

// LastOnlineInterval 是保存最后在线时间的间隔，同一用户在此期间最多写入一次。
const LastOnlineInterval = 5 * time.Minute

// lastOnline 在内存中记录尚未写入数据库的最后在线时间，键为用户 ID。
type lastOnline struct {
	mu    sync.Mutex
	users map[int64]time.Time
}

func (l *lastOnline) record[T any](items []T, id func(T) int64) {
	now := time.Now().UTC().Truncate(time.Second)
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, item := range items {
		l.users[id(item)] = now
	}
}

// take 取出全部记录。
func (l *lastOnline) take() map[int64]time.Time {
	l.mu.Lock()
	defer l.mu.Unlock()
	users := l.users
	l.users = map[int64]time.Time{}
	return users
}

// restore 放回没有写入的记录，期间又上线的以新的为准。
func (l *lastOnline) restore(users map[int64]time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	maps.Copy(users, l.users)
	l.users = users
}

// SaveLastOnline 把上次保存之后在线过的用户写入数据库，由定时任务调用，与流量入库分开执行。
// 每批一个事务，只按 ID 升序锁定用户，与上报流量的顺序一致，写完一批立即释放。
func (n *Nodes) SaveLastOnline(ctx context.Context) error {
	users := n.lastOnline.take()
	for ids := range slices.Chunk(slices.Sorted(maps.Keys(users)), batchSize) {
		rows := newBatch(len(ids), 2)
		for _, id := range ids {
			rows.add(id, users[id])
		}
		err := n.store.Tx(ctx, func(tx *sql.Tx, _ *db.Queries) error {
			return rows.updateUsers(ctx, tx, "id, at", "user.last_online_at = t.at")
		})
		if err != nil {
			n.lastOnline.restore(users)
			return err
		}
		for _, id := range ids {
			delete(users, id)
		}
	}
	return nil
}
