// Package legacy 读取 Xboard 与 v2board 的数据库，只读，不解释各字段的业务含义。
package legacy

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"

	"goboard/internal/config"
)

// Source 是旧面板的数据库。全部读取在同一个只读事务中，读到的是同一时刻的数据。
type Source struct {
	db *sql.DB
	tx *sql.Tx
}

// Open 打开旧面板的数据库，from 是 SQLite 文件的路径或 MySQL 连接串。
func Open(ctx context.Context, from string) (*Source, error) {
	db, err := connect(from)
	if err != nil {
		return nil, err
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("无法打开旧面板的数据库：%w", err)
	}
	return &Source{db, tx}, nil
}

func connect(from string) (*sql.DB, error) {
	if file, err := os.Stat(from); err == nil && !file.IsDir() {
		path, err := filepath.Abs(from)
		if err != nil {
			return nil, err
		}
		return sql.Open("sqlite", (&url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro"}).String())
	}
	// /old.sqlite 这样的路径也是合法的连接串，表示本机的数据库
	if !strings.Contains(from, "@") {
		return nil, errors.New("没有找到旧面板的 SQLite 文件")
	}
	cfg, err := config.ParseDSN(from)
	if err != nil {
		// 解析错误中可能含有密码，不返回
		return nil, errors.New("旧面板的数据库应为已有的 SQLite 文件，或“用户名:密码@tcp(地址:端口)/数据库名”格式的 MySQL 连接串")
	}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, err
	}
	return sql.OpenDB(connector), nil
}

// Close 结束读取。
func (s *Source) Close() error {
	return errors.Join(s.tx.Rollback(), s.db.Close())
}

// Each 按 ID 顺序逐行读取一张表。各版本的列不同，因此读取全部列，缺少 required 中的列时报错。
func (s *Source) Each(ctx context.Context, table string, required []string, fn func(Row) error) error {
	rows, err := s.tx.QueryContext(ctx, "SELECT * FROM "+table+" ORDER BY id")
	if err != nil {
		return fmt.Errorf("读取旧面板的 %s 失败：%w", table, err)
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return err
	}
	columns := make(map[string]int, len(names))
	for i, name := range names {
		columns[name] = i
	}
	for _, name := range required {
		if _, ok := columns[name]; !ok {
			return fmt.Errorf("旧面板的 %s 缺少字段 %s，版本过旧，请先升级到 v2board 1.7.4 或最新的 Xboard", table, name)
		}
	}
	for rows.Next() {
		row := Row{columns, make([]any, len(names))}
		targets := make([]any, len(names))
		for i := range targets {
			targets[i] = &row.values[i]
		}
		if err := rows.Scan(targets...); err != nil {
			return err
		}
		if err := fn(row); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("读取旧面板的 %s 失败：%w", table, err)
	}
	return nil
}

// Exists 判断旧面板有没有这张表，各版本的节点表不同。
func (s *Source) Exists(ctx context.Context, table string) (bool, error) {
	rows, err := s.tx.QueryContext(ctx, "SELECT 1 FROM "+table+" WHERE 1 = 0")
	if err == nil {
		return true, rows.Close()
	}
	const mysqlNoSuchTable = 1146
	if e, ok := errors.AsType[*mysql.MySQLError](err); ok && e.Number == mysqlNoSuchTable || strings.Contains(err.Error(), "no such table") {
		return false, nil
	}
	return false, fmt.Errorf("读取旧面板的 %s 失败：%w", table, err)
}

// Row 是一行数据。该版本没有的列视为空值。
type Row struct {
	columns map[string]int
	values  []any
}

func (r Row) Has(column string) bool {
	_, ok := r.columns[column]
	return ok
}

func (r Row) value(column string) any {
	if i, ok := r.columns[column]; ok {
		return r.values[i]
	}
	return nil
}

// Optional 返回整数，空值或不是整数时为 nil。
func (r Row) Optional(column string) *int64 {
	var n int64
	switch v := r.value(column).(type) {
	case int64:
		n = v
	case bool:
		if v {
			n = 1
		}
	default:
		var err error
		if n, err = strconv.ParseInt(r.Text(column), 10, 64); err != nil {
			return nil
		}
	}
	return &n
}

// Int 与 Optional 相同，空值为 0。
func (r Row) Int(column string) int64 {
	if n := r.Optional(column); n != nil {
		return *n
	}
	return 0
}

func (r Row) Bool(column string) bool { return r.Int(column) != 0 }

// Text 返回文字，空值为空串。
func (r Row) Text(column string) string {
	switch v := r.value(column).(type) {
	case nil:
		return ""
	case string:
		return v
	case []byte:
		return string(v)
	default:
		return fmt.Sprint(v)
	}
}

// Time 返回以秒保存的时间，空值、0 和超出范围的值为 nil。
func (r Row) Time(column string) *time.Time {
	t := time.Unix(r.Int(column), 0).UTC()
	if t.Unix() <= 0 || t.Year() > 9998 {
		return nil
	}
	return &t
}

// WallTime 返回以日期时间保存的时间，其中没有时区，按 loc 解释。空值或格式不正确时为 nil。
func (r Row) WallTime(column string, loc *time.Location) *time.Time {
	v, ok := r.value(column).(time.Time)
	if !ok {
		var err error
		if v, err = time.Parse(time.DateTime, r.Text(column)); err != nil {
			return nil
		}
	}
	t := time.Date(v.Year(), v.Month(), v.Day(), v.Hour(), v.Minute(), v.Second(), 0, loc).UTC()
	return &t
}

// List 返回 JSON 数组中的各项，数字转为文字。空值或格式不正确时为 nil。
func (r Row) List(column string) []string {
	var items []any
	if r.decode(column, &items) != nil {
		return nil
	}
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = fmt.Sprint(item)
	}
	return out
}

// Fields 返回 JSON 对象中不为空的各项，数字转为文字，保留原有的小数。
func (r Row) Fields(column string) map[string]string {
	fields := r.Object(column)
	out := make(map[string]string, len(fields))
	for name, value := range fields {
		if value != nil {
			out[name] = fmt.Sprint(value)
		}
	}
	return out
}

// Object 返回 JSON 对象，其中的数字为 json.Number。空值或格式不正确时为 nil。
func (r Row) Object(column string) map[string]any {
	var fields map[string]any
	if r.decode(column, &fields) != nil {
		return nil
	}
	return fields
}

// Values 返回全部的列，内容为 JSON 对象或数组的列已解码，其余为文字。
func (r Row) Values() map[string]any {
	out := make(map[string]any, len(r.columns))
	for column := range r.columns {
		text := r.Text(column)
		out[column] = text
		if strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[") {
			var value any
			if r.decode(column, &value) == nil {
				out[column] = value
			}
		}
	}
	return out
}

func (r Row) decode(column string, out any) error {
	d := json.NewDecoder(strings.NewReader(r.Text(column)))
	d.UseNumber()
	return d.Decode(out)
}
