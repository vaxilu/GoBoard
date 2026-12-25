// Package subscribe 把节点渲染成各种客户端可以导入的订阅内容。
package subscribe

import (
	"cmp"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	lru "github.com/hashicorp/golang-lru/v2"

	"goboard/internal/node"
	"goboard/internal/store/db"
)

// Request 是一次订阅请求的全部输入，其中的内容只读。
type Request struct {
	User    *db.User
	Servers []db.Server
	Client  Client
	// Template 是 Client.Format 对应的模板，不使用模板的格式为 nil
	Template *Template
	SiteName string
	// URL 是本订阅的完整地址，没有设置网址时为空
	URL string
	// Notes 是显示在节点列表最前面的提示，以节点的形式出现，不进入自动选择的分组
	Notes        []string
	ShowProtocol bool
	ShowTags     bool
}

const (
	noServers       = "暂无可用节点"
	outdatedVersion = "当前客户端版本不支持部分节点，请更新"
)

// Render 返回订阅内容。单个节点出错时略过该节点，不影响其余节点。
func (r *Request) Render() (body []byte, contentType string, err error) {
	switch r.Client.Format {
	case Links:
		body = r.links()
	case ClashMeta, Clash, Stash:
		body, err = r.clash()
	case SingBox:
		body, err = r.singBox()
	case Shadowrocket:
		body = r.shadowrocket()
	case QuantumultX:
		body = r.quantumultX()
	case Loon:
		body = r.loon()
	case Surge, Surfboard:
		body, err = r.surge()
	case SIP008:
		body, err = r.sip008()
	default:
		panic("未知订阅格式：" + string(r.Client.Format))
	}
	return body, r.Client.Format.contentType(), err
}

// endpoint 是订阅中的一个条目。
type endpoint struct {
	user   *db.User
	server *db.Server
	// name 是显示的名称，已按格式清洗并去重
	name string
}

// port 返回连接端口。设置了端口范围时按用户 ID 固定选用其中一个，使同一用户每次更新订阅得到的端口不变。
func (e endpoint) port() int32 {
	from, to := e.server.Client.PortRange()
	if from == 0 {
		return e.server.Port
	}
	return int32(from) + int32(e.user.ID%int64(to-from+1))
}

// host 是 ws、http、h2 传输的 Host 请求头。
func (e endpoint) host() string {
	return cmp.Or(e.server.Client.Host, e.server.Client.SNI, e.server.Host)
}

// username 是 mieru 与 socks 的用户名。
func (e endpoint) username() string { return strconv.FormatInt(e.user.ID, 10) }

func (e endpoint) shadowsocksPassword() string {
	password := e.server.Config.UserPassword(e.user.Uuid)
	if e.server.Config.Is2022() {
		return e.server.Config.Password + ":" + password
	}
	return password
}

// publicKeys 缓存由 Reality 私钥得出的公钥。推导是渲染中最耗时的一步，而密钥极少变化。
var publicKeys, _ = lru.New[string, string](1024)

// reality 返回客户端使用的公钥与 short-id。
func (e endpoint) reality() (key, shortID string, err error) {
	c := e.server.Config
	key, ok := publicKeys.Get(c.PrivateKey)
	if !ok {
		if key, err = c.RealityPublicKey(); err != nil {
			return "", "", err
		}
		publicKeys.Add(c.PrivateKey, key)
	}
	return key, c.ShortIDs[0], nil
}

// entry 是渲染好的一个条目，note 表示它是提示而不是真正的节点。
type entry[T any] struct {
	name  string
	note  bool
	value T
}

// collect 渲染客户端支持的全部节点，提示排在最前。提示沿用第一个节点的参数，误选后仍能上网；没有节点时使用一个连不上的地址。
// clean 去掉格式不允许出现在名称中的字符；render 返回 false 表示该格式无法表达这个节点。
func collect[T any](r *Request, clean func(string) string, render func(endpoint) (T, bool, error)) []entry[T] {
	names := nameSet{}
	if r.Template != nil {
		_, reserved := r.Template.names(r.SiteName)
		for _, name := range reserved {
			names[name] = true
		}
	}
	entries := make([]entry[T], 0, len(r.Notes)+len(r.Servers))
	add := func(e endpoint, name string, note bool) bool {
		e.name = names.unique(cmp.Or(clean(printable(name)), "节点"))
		value, ok, err := render(e)
		if err != nil {
			slog.Error("节点无法写入订阅", "server", e.server.ID, "format", r.Client.Format, "err", err)
		}
		if err != nil || !ok {
			return false
		}
		names[e.name] = true
		entries = append(entries, entry[T]{e.name, note, value})
		return true
	}
	notes := r.Notes
	var carrier *db.Server
	outdated := false
	for i := range r.Servers {
		s := &r.Servers[i]
		if !r.Client.supports(s) {
			continue
		}
		if r.Client.outdated(s) {
			outdated = true
			continue
		}
		if add(endpoint{user: r.User, server: s}, r.displayName(s), false) && carrier == nil {
			carrier = s
		}
	}
	if outdated {
		notes = append(slices.Clone(notes), outdatedVersion)
	}
	if carrier == nil {
		carrier = &db.Server{Protocol: node.Shadowsocks, Host: "127.0.0.1", Port: 1, Config: node.Config{Cipher: "aes-128-gcm", Obfs: node.ObfsPlain}}
		if len(notes) == 0 {
			notes = []string{noServers}
		}
	}
	servers := len(entries)
	for _, note := range notes {
		add(endpoint{user: r.User, server: carrier}, note, true)
	}
	return append(entries[servers:len(entries):len(entries)], entries[:servers]...)
}

// nameSet 是已经使用的名称。
type nameSet map[string]bool

// unique 在名称重复时加上序号。
func (s nameSet) unique(name string) string {
	out := name
	for i := 2; s[out]; i++ {
		out = name + " " + strconv.Itoa(i)
	}
	return out
}

func (r *Request) displayName(s *db.Server) string {
	name := s.Name
	if r.ShowProtocol {
		name = "[" + protocolLabel(s.Protocol) + "] " + name
	}
	if r.ShowTags && len(s.Tags) > 0 {
		name += " · " + strings.Join(s.Tags, " ")
	}
	return name
}

func protocolLabel(p node.Protocol) string {
	switch p {
	case node.VMess:
		return "VMess"
	case node.VLess:
		return "VLESS"
	case node.Trojan:
		return "Trojan"
	case node.Shadowsocks:
		return "SS"
	case node.Hysteria:
		return "Hy2"
	case node.AnyTLS:
		return "AnyTLS"
	case node.Mieru:
		return "Mieru"
	case node.Socks:
		return "SOCKS"
	default:
		panic("未知节点协议：" + string(p))
	}
}

// printable 去掉各格式的解析器都可能拒绝或当作换行的字符。
func printable(name string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if node.Unprintable(r) {
			return ' '
		}
		return r
	}, name))
}

// anyName 用于名称经过编码的格式。
func anyName(name string) string { return name }

var lineNameCleaner = strings.NewReplacer(",", " ", "=", " ", `"`, " ", "'", " ", `\`, " ", "[", "(", "]", ")", "#", "＃", ";", "；", "//", "／／")

// lineName 用于每行一个节点的格式。逗号和等号是分隔符，行首的方括号是分节，行首或空格后的 #、;、// 是注释。
func lineName(name string) string {
	name = strings.Join(strings.Fields(lineNameCleaner.Replace(name)), " ")
	return strings.TrimSpace(strings.TrimLeft(name, "/ "))
}

// lineBuilder 拼接以逗号分隔的一行节点参数。
type lineBuilder struct {
	parts []string
	// quotes 表示该格式允许用双引号包住含有逗号的值
	quotes bool
	// invalid 表示出现了无法写进一行的值
	invalid bool
}

// inlineComment 是行内注释的开头，在双引号内同样有效。
var inlineComment = regexp.MustCompile(`\s+(#|;|//)`)

func (l *lineBuilder) check(v string) {
	l.invalid = l.invalid || strings.ContainsAny(v, "\"\r\n") || inlineComment.MatchString(v)
}

func (l *lineBuilder) value(v string) string {
	l.check(v)
	comma := strings.Contains(v, ",")
	l.invalid = l.invalid || comma && !l.quotes
	if comma {
		return `"` + v + `"`
	}
	return v
}

func (l *lineBuilder) add(values ...string) {
	for _, v := range values {
		// 前面是分隔用的空格，开头的 # 也是注释
		l.check(" " + v)
		l.parts = append(l.parts, l.value(v))
	}
}

// quoted 加入始终带引号的值。
func (l *lineBuilder) quoted(v string) {
	l.check(v)
	l.parts = append(l.parts, `"`+v+`"`)
}

// set 加入 key=value，成对传入。
func (l *lineBuilder) set(pairs ...string) {
	for i := 0; i < len(pairs); i += 2 {
		l.parts = append(l.parts, pairs[i]+"="+l.value(pairs[i+1]))
	}
}

// quotedPair 加入值带引号的 key="value"，用于值以等号结尾等情况。
func (l *lineBuilder) quotedPair(key, v string) {
	l.quoted(v)
	last := len(l.parts) - 1
	l.parts[last] = key + "=" + l.parts[last]
}

func (l *lineBuilder) join(separator string) (string, bool, error) {
	return strings.Join(l.parts, separator), !l.invalid, nil
}

func joinLines(entries []entry[string]) string {
	var b strings.Builder
	for _, e := range entries {
		b.WriteString(e.value)
		b.WriteByte('\n')
	}
	return b.String()
}

// host 返回订阅地址的域名。没有设置网址时返回不存在的域名，使引用它的规则仍然有效。
func (r *Request) host() string {
	if u, err := url.Parse(r.URL); err == nil && u.Hostname() != "" {
		return u.Hostname()
	}
	return "subscribe.invalid"
}

// expiry 是显示给用户的到期日期。
func (r *Request) expiry() string {
	if r.User.ExpiredAt == nil {
		return "长期有效"
	}
	return r.User.ExpiredAt.Local().Format(time.DateOnly)
}

func gigabytes(n int64) string { return fmt.Sprintf("%.2f GB", float64(n)/(1<<30)) }
