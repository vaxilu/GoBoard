package service

import (
	"context"
	"database/sql"
	"strings"
)

// batchSize 是单条批量语句的行数，兼顾往返次数与单个数据包的大小。
const batchSize = 1000

// batch 拼装 VALUES ROW(?, ?), ROW(?, ?) 形式的批量数据，值全部走参数。
type batch struct {
	row  string
	n    int
	args []any
}

func newBatch(rows, columns int) *batch {
	return &batch{row: "ROW(" + strings.Repeat("?,", columns-1) + "?)", args: make([]any, 0, rows*columns)}
}

func (b *batch) add(values ...any) {
	b.n++
	b.args = append(b.args, values...)
}

func (b *batch) rows() string {
	return strings.Repeat(b.row+",", b.n-1) + b.row
}

// updateUsers 按 ID 批量更新用户。columns 是各列的名称，第一列为 id；set 中用 t 引用它们，参数为 args。
//
// 必须指定主键：统计信息过时或用户较少时，优化器会改为扫描整张表，锁住所有用户直到事务结束。
func (b *batch) updateUsers(ctx context.Context, tx *sql.Tx, columns, set string, args ...any) error {
	_, err := tx.ExecContext(ctx, "UPDATE (VALUES "+b.rows()+") AS t ("+columns+`)
		STRAIGHT_JOIN user FORCE INDEX (PRIMARY) ON user.id = t.id SET `+set, append(b.args, args...)...)
	return err
}
