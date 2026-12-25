package service

import (
	"context"
	"sync"
	"time"

	"goboard/internal/httpx"
	"goboard/internal/online"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// loadRetention 是负载记录的保留时间。
const loadRetention = 24 * time.Hour

// Loads 保存节点上报的负载。上报时只写内存，由周期任务批量写入数据库。
type Loads struct {
	store *store.Store

	mu      sync.Mutex
	pending map[loadKey]loadSample
}

// loadKey 使同一节点每分钟只有一条记录，后上报的覆盖先上报的。
type loadKey struct {
	minute   time.Time
	serverID int64
}

type loadSample struct {
	machineID *int64
	status    online.Status
}

func NewLoads(s *store.Store) *Loads { return &Loads{store: s, pending: map[loadKey]loadSample{}} }

// Record 记录一次上报，不访问数据库。
func (l *Loads) Record(server *db.Server, status online.Status) {
	key := loadKey{time.Now().UTC().Truncate(time.Minute), server.ID}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pending[key] = loadSample{server.MachineID, status}
}

// Flush 写入内存中的记录。写入失败时丢弃，避免数据库故障期间占用的内存持续增长。
func (l *Loads) Flush(ctx context.Context) error {
	l.mu.Lock()
	pending := l.pending
	l.pending = map[loadKey]loadSample{}
	l.mu.Unlock()

	b := newBatch(batchSize, 7)
	insert := func() error {
		if b.n == 0 {
			return nil
		}
		_, err := l.store.DB.ExecContext(ctx, `INSERT INTO server_load (minute, server_id, machine_id, cpu, mem, swap, disk)
			SELECT * FROM (VALUES `+b.rows()+`) AS new (minute, server_id, machine_id, cpu, mem, swap, disk)
			ON DUPLICATE KEY UPDATE machine_id = new.machine_id, cpu = new.cpu, mem = new.mem, swap = new.swap, disk = new.disk`, b.args...)
		b = newBatch(batchSize, 7)
		return err
	}
	for key, sample := range pending {
		s := sample.status
		b.add(key.minute, key.serverID, sample.machineID, s.CPU, percent(s.MemUsed, s.MemTotal), percent(s.SwapUsed, s.SwapTotal),
			percent(s.DiskUsed, s.DiskTotal))
		if b.n == batchSize {
			if err := insert(); err != nil {
				return err
			}
		}
	}
	return insert()
}

// percent 返回使用率，总量为 0 时为 nil。
func percent(used, total uint64) *float64 {
	if total == 0 {
		return nil
	}
	v := min(float64(used)/float64(total)*100, 100)
	return &v
}

func (l *Loads) Purge(ctx context.Context) error {
	before := time.Now().UTC().Add(-loadRetention)
	return deleteInBatches(func() (int64, error) { return l.store.PurgeServerLoads(ctx, before) })
}

// LoadPoint 是一段时间内的平均使用率，单位为百分比，没有上报时各项为 nil。
type LoadPoint struct {
	At   time.Time `json:"at"`
	CPU  *float64  `json:"cpu"`
	Mem  *float64  `json:"mem"`
	Swap *float64  `json:"swap"`
	Disk *float64  `json:"disk"`
}

// loadSteps 是可以查询的小时数及对应的取样间隔。
var loadSteps = map[int]time.Duration{1: time.Minute, 6: 5 * time.Minute, 24: 15 * time.Minute}

// Server 返回节点最近 hours 小时的负载，时间连续。
func (l *Loads) Server(ctx context.Context, id int64, hours int) ([]LoadPoint, error) {
	return l.points(ctx, "server_id", id, hours)
}

// Machine 返回机器最近 hours 小时的负载，同一时间有多个节点上报时取平均值。
func (l *Loads) Machine(ctx context.Context, id int64, hours int) ([]LoadPoint, error) {
	return l.points(ctx, "machine_id", id, hours)
}

func (l *Loads) points(ctx context.Context, column string, id int64, hours int) ([]LoadPoint, error) {
	step, ok := loadSteps[hours]
	if !ok {
		return nil, httpx.Invalid("时间范围不正确")
	}
	points := make([]LoadPoint, time.Duration(hours)*time.Hour/step)
	start := time.Now().UTC().Truncate(step).Add(-time.Duration(len(points)-1) * step)
	for i := range points {
		points[i].At = start.Add(time.Duration(i) * step)
	}
	rows, err := l.store.DB.QueryContext(ctx, `SELECT TIMESTAMPDIFF(MINUTE, ?, minute) DIV ? AS i, AVG(cpu), AVG(mem), AVG(swap), AVG(disk)
		FROM server_load WHERE `+column+` = ? AND minute >= ? GROUP BY i`, start, int(step.Minutes()), id, start)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var i int
		var p LoadPoint
		if err := rows.Scan(&i, &p.CPU, &p.Mem, &p.Swap, &p.Disk); err != nil {
			return nil, err
		}
		if i < len(points) {
			p.At = points[i].At
			points[i] = p
		}
	}
	return points, rows.Err()
}
