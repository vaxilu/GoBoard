package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"goboard/internal/httpx"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// AdminLogs 记录和查询管理员的修改操作。
type AdminLogs struct {
	store *store.Store
}

func NewAdminLogs(s *store.Store) *AdminLogs { return &AdminLogs{store: s} }

// AdminAction 是一次管理操作。
type AdminAction struct {
	Admin *db.User
	IP    string
	// Route 是路由模板，Path 是实际路径
	Method, Route, Path string
	Status              int
	// Body 是原始请求体，不需要记录时为空
	Body []byte
}

const maxLoggedBody = 4 << 10

func (l *AdminLogs) Record(ctx context.Context, a AdminAction) error {
	return l.store.CreateAdminLog(ctx, db.CreateAdminLogParams{
		AdminID: a.Admin.ID, AdminEmail: a.Admin.Email, Ip: a.IP, Method: a.Method, Route: a.Route,
		Path: truncateRunes(a.Path, 512), Status: int32(a.Status), RequestBody: redactBody(a.Body),
	})
}

// redactBody 遮盖请求体中的密钥并限制长度。不是 JSON 时无法遮盖，不记录内容。
func redactBody(body []byte) string {
	v, ok := parseJSON(string(body))
	if !ok {
		return ""
	}
	b := encodeJSON(redact(v))
	return strings.ToValidUTF8(b[:min(len(b), maxLoggedBody)], "")
}

func parseJSON(s string) (v any, ok bool) {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return nil, false
	}
	_, err := dec.Token()
	return v, errors.Is(err, io.EOF)
}

// encodeJSON 编码 parseJSON 得到的值，不会出错。
func encodeJSON(v any) string {
	var out strings.Builder
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimSpace(out.String())
}

// sensitiveKeys 出现在键名中时遮盖对应的值。headers 是自定义请求头，其中的名称由管理员填写，无法判断是否为密钥。
var sensitiveKeys = []string{"password", "passwd", "secret", "token", "key", "private", "credential", "decryption", "headers"}

// foldKey 使 encoding/json 解码时视为相同的键名得到相同的结果，包括 ſ 与 s、开尔文符号与 k。
func foldKey(name string) string { return strings.ToLower(strings.ToUpper(name)) }

// redact 按键名遮盖，字符串内嵌的 JSON 对象和数组也会处理。
func redact(v any) any {
	switch v := v.(type) {
	case map[string]any:
		// 用户筛选条件形如 {"field": "uuid", "value": "…"}，只保留已知不是密钥的字段的值
		secretValue := false
		for name, value := range v {
			if foldKey(name) == "field" {
				field, _ := value.(string)
				known, ok := userFields[field]
				secretValue = secretValue || !ok || known.kind == fieldSecret
			}
		}
		for name, value := range v {
			key := foldKey(name)
			if secretValue && key == "value" || slices.ContainsFunc(sensitiveKeys, func(s string) bool { return strings.Contains(key, s) }) {
				v[name] = SecretMask
			} else {
				v[name] = redact(value)
			}
		}
	case []any:
		for i := range v {
			v[i] = redact(v[i])
		}
	case string:
		if embedded, ok := parseJSON(v); ok {
			switch embedded.(type) {
			case map[string]any, []any:
				return encodeJSON(redact(embedded))
			}
		}
	}
	return v
}

type AdminLogFilter struct {
	AdminID *int64
	Method  string
	// Query 匹配路径和请求体
	Query string
	// From、To 为 nil 表示不限，To 不含在内
	From, To *time.Time
}

var loggedMethods = []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}

func (l *AdminLogs) List(ctx context.Context, f AdminLogFilter, page httpx.Page) ([]db.AdminLog, int64, error) {
	if f.Method != "" && !slices.Contains(loggedMethods, f.Method) {
		return nil, 0, httpx.Invalid("请求方法不正确")
	}
	from, to := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)
	if f.From != nil {
		from = f.From.UTC()
	}
	if f.To != nil {
		to = f.To.UTC()
	}
	pattern := "%" + likeEscaper.Replace(strings.TrimSpace(f.Query)) + "%"
	total, err := l.store.CountAdminLogs(ctx, db.CountAdminLogsParams{
		AdminID: f.AdminID, Method: f.Method, Pattern: pattern, Since: from, Before: to,
	})
	if err != nil {
		return nil, 0, err
	}
	rows, err := l.store.ListAdminLogs(ctx, db.ListAdminLogsParams{
		AdminID: f.AdminID, Method: f.Method, Pattern: pattern, Since: from, Before: to, Limit: page.Limit, Offset: page.Offset,
	})
	return rows, total, err
}

// Purge 删除 90 天前的日志。
func (l *AdminLogs) Purge(ctx context.Context) error {
	before := time.Now().UTC().AddDate(0, 0, -90)
	return deleteInBatches(func() (int64, error) { return l.store.PurgeAdminLogs(ctx, before) })
}
