package subscribe

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"goboard/internal/httpx"
	"goboard/internal/node"
)

var surgeBuiltin = []string{"DIRECT", "REJECT", "REJECT-DROP", "REJECT-NO-DROP", "REJECT-TINYGIF", "CELLULAR", "CELLULAR-ONLY", "HYBRID", "NO-HYBRID"}

// surgeField 是一行中以逗号分隔的一项，引号中的逗号不分隔。
var surgeField = regexp.MustCompile(`(?:"[^"]*"|[^,])+`)

func surgeFields(s string) []string {
	fields := surgeField.FindAllString(s, -1)
	for i := range fields {
		fields[i] = strings.TrimSpace(fields[i])
	}
	return fields
}

// parseSurge 解析 Surge 与 Surfboard 的模板。
func (t *Template) parseSurge(content string) error {
	const proxies, nodes, info = "{{" + varProxies + "}}", "{{" + varNodes + "}}", "{{" + varSubscribeInfo + "}}"
	// links 是按网络选择的分组对其他分组的引用，它们写在参数里
	var groups, links []*group
	var rules, out []string
	section, hasProxies, usesNodes := "", false, false
	for i, raw := range strings.Split(content, "\n") {
		s := strings.TrimSpace(raw)
		if s == "" || s[0] == '#' || s[0] == ';' || strings.HasPrefix(s, "//") {
			if strings.Contains(s, proxies) || strings.Contains(s, nodes) {
				return httpx.Invalidf("第 %d 行：节点变量不能写在注释里", i+1)
			}
			out = append(out, raw)
			continue
		}
		if s[0] == '[' && strings.HasSuffix(s, "]") {
			section = s
			out = append(out, raw)
			continue
		}
		if section == "[Proxy]" || section == "[Proxy Group]" || section == "[Rule]" {
			// 部分旧版不认行尾注释，因此不输出
			if at := inlineComment.FindStringIndex(s); at != nil {
				s = s[:at[0]]
			}
			raw = s
		}
		switch section {
		case "[Proxy]":
			if s == proxies {
				if hasProxies {
					return httpx.Invalid("{{proxies}} 只能出现一次")
				}
				hasProxies = true
				out = append(out, "\x00nodes\x00")
				continue
			}
			name, _, ok := strings.Cut(s, "=")
			if !ok {
				return httpx.Invalidf("第 %d 行的格式应为 名称 = 内容", i+1)
			}
			t.reserved = append(t.reserved, strings.TrimSpace(name))
		case "[Proxy Group]":
			name, value, ok := strings.Cut(s, "=")
			name, value = strings.TrimSpace(name), strings.TrimSpace(value)
			if !ok || name == "" || value == "" {
				return httpx.Invalidf("第 %d 行的格式应为 名称 = 内容", i+1)
			}
			g, err := t.parseSurgeGroup(name, value)
			if err != nil {
				return err
			}
			t.reserved = append(t.reserved, name)
			usesNodes = usesNodes || g.dynamic() || strings.Contains(value, "include-all-proxies")
			raw = name + " = " + g.surgeLine(value, len(groups))
			groups = append(groups, g)
			links = append(links, subnetLinks(name, value))
		case "[Rule]":
			rules = append(rules, s)
		}
		if strings.Contains(raw, info) && (section != "[Panel]" || !panelLine.MatchString(raw)) {
			return httpx.Invalidf("第 %d 行：{{subscribe_info}} 只能在 [Panel] 中使用，写作 名称 = {{subscribe_info}}", i+1)
		}
		if strings.Contains(raw, proxies) || strings.Contains(raw, nodes) {
			return httpx.Invalid("{{proxies}} 应在 [Proxy] 中单独一行，{{nodes}} 应在 [Proxy Group] 中")
		}
		out = append(out, raw)
	}
	switch {
	case !hasProxies:
		return httpx.Invalid("[Proxy] 中需要有单独一行 {{proxies}}")
	case len(groups) == 0:
		return errNoGroups
	case !usesNodes:
		return errNoNodes
	}
	t.reserved, t.direct = append(t.reserved, surgeBuiltin...), "DIRECT"
	if name, ok := repeated(t.reserved); ok {
		return errRepeatedGroup(name)
	}
	known := newReferences(t.reserved)
	if err := known.checkGroups(append(links, groups...)); err != nil {
		return err
	}
	for _, rule := range rules {
		if err := t.format.checkSurgeRule(rule, known); err != nil {
			return err
		}
	}
	t.variants = []variant{{segments: cut(strings.Join(out, "\n"), textMark, groups)}}
	return nil
}

// panelLine 是引用流量信息的面板，变量已包含标题和内容，后面只能是其他参数。
var panelLine = regexp.MustCompile(`^[^="]+=\s*\{\{subscribe_info\}\}\s*(,[^{}]*)?$`)

// panel 返回 Surge 与 Surfboard 信息面板的标题和内容，site 是已按逐行格式清洗的站点名称。
func (r *Request) panel(site string) string {
	u := r.User
	return fmt.Sprintf(`title="%s订阅信息", content="上传流量：%s\n下载流量：%s\n剩余流量：%s\n套餐流量：%s\n到期时间：%s"`, site,
		gigabytes(u.Upload), gigabytes(u.Download), gigabytes(max(0, u.TrafficLimit-u.Upload-u.Download)), gigabytes(u.TrafficLimit), r.expiry())
}

// isSurgePattern 判断分组中的一项是正则，可能写得不完整。
func isSurgePattern(field string) bool { return strings.HasPrefix(strings.TrimPrefix(field, "!"), "/") }

// isSurgeOption 判断分组中的一项是参数而不是成员。正则中可以有等号，else: 后面总是名称。
func isSurgeOption(field string) bool {
	return !isSurgePattern(field) && !strings.HasPrefix(field, fallbackPrefix) && strings.Contains(field, "=")
}

var completePattern = regexp.MustCompile(`^!?/.+/i?$`)

func (t *Template) parseSurgeGroup(name, value string) (*group, error) {
	fields := surgeFields(value)
	if len(fields) == 0 || !slices.Contains(t.format.groupTypes(), fields[0]) {
		return nil, errGroupType(value)
	}
	var members []string
	for _, field := range fields[1:] {
		if field == "" || isSurgeOption(field) {
			continue
		}
		if isSurgePattern(field) && !completePattern.MatchString(field) {
			return nil, httpx.Invalidf("正则表达式需要以 / 或 /i 结尾，且不能包含逗号：%s", field)
		}
		members = append(members, field)
	}
	return newGroup(name, fields[0] == "select", members)
}

// subnetLinks 返回按网络选择的分组中，写成 default=名称 或 "SSID:x"=名称 的引用。
func subnetLinks(name, value string) *group {
	g := &group{name: name}
	fields := surgeFields(value)
	if fields[0] != "subnet" && fields[0] != "ssid" {
		return g
	}
	for _, field := range fields[1:] {
		key, policy, ok := strings.Cut(field, "=")
		if key = strings.TrimSpace(key); ok && (key == "default" || strings.Contains(key, ":")) {
			g.items = append(g.items, groupItem{name: strings.TrimSpace(policy)})
		}
	}
	return g
}

// surgeLine 返回分组等号后的内容，成员写在参数之前，由标记代替。没有成员的分组保持原样。
func (g *group) surgeLine(value string, index int) string {
	if len(g.items) == 0 {
		return value
	}
	fields := surgeFields(value)
	out := []string{fields[0], fmt.Sprintf("%s%d\x00", markGroup, index)}
	for _, field := range fields[1:] {
		if field != "" && isSurgeOption(field) {
			out = append(out, field)
		}
	}
	return strings.Join(out, ", ")
}

func (r *Request) surge() ([]byte, error) {
	entries := collect(r, lineName, func(e endpoint) (string, bool, error) { return surgeProxy(e, r.Client.Format) })
	nodes := strings.TrimSuffix(joinLines(entries), "\n")
	join := func(names []string) string { return strings.Join(names, ", ") }
	return r.Template.render(r, nodes, members(entries), join, lineName), nil
}

// surgeProxy 返回 Surge 与 Surfboard 的一行代理。
func surgeProxy(e endpoint, f Format) (string, bool, error) {
	s := e.server
	c, client := s.Config, s.Client
	l := &lineBuilder{quotes: true}
	header := func(kind string) { l.add(kind, s.Host, strconv.Itoa(int(e.port()))) }
	switch s.Protocol {
	case node.Shadowsocks:
		header("ss")
		l.set("encrypt-method", c.Cipher, "password", e.shadowsocksPassword())
		switch c.Obfs {
		case node.ObfsPlain:
		case node.ObfsHTTP:
			l.set("obfs", "http", "obfs-host", c.Host)
			if c.Path != "" {
				l.set("obfs-uri", c.Path)
			}
		case node.ObfsTLS:
			l.set("obfs", "tls", "obfs-host", c.Host)
		default:
			return "", false, fmt.Errorf("未知混淆方式：%s", c.Obfs)
		}
		l.set("udp-relay", "true")
	case node.VMess:
		header("vmess")
		l.set("username", e.user.Uuid, "vmess-aead", "true")
		if c.TLSType == node.TLS {
			l.set("tls", "true")
		}
	case node.Trojan:
		header("trojan")
		l.set("password", e.user.Uuid)
	case node.Hysteria:
		header("hysteria2")
		l.set("password", e.user.Uuid)
		if c.Obfs == node.ObfsSalamander {
			l.set("salamander-password", c.ObfsPassword)
		}
		if client.DownMbps > 0 {
			l.set("download-bandwidth", strconv.Itoa(client.DownMbps))
		}
		if client.Ports != "" {
			l.set("port-hopping", client.Ports)
			if client.HopInterval > 0 {
				l.set("port-hopping-interval", strconv.Itoa(client.HopInterval))
			}
		}
	case node.AnyTLS:
		header("anytls")
		l.set("password", e.user.Uuid)
	case node.Socks:
		kind := "socks5"
		if c.TLSType == node.TLS {
			kind = "socks5-tls"
		}
		header(kind)
		l.add(e.username(), e.user.Uuid)
		l.set("udp-relay", "true")
	case node.VLess, node.Mieru:
		return "", false, nil
	default:
		return "", false, fmt.Errorf("未知节点协议：%s", s.Protocol)
	}
	if c.StreamType == node.StreamWS {
		l.set("ws", "true", "ws-path", c.Path, "ws-headers", "Host:"+e.host())
	}
	if c.UsesTLS(s.Protocol) {
		l.set("sni", client.SNI)
		if client.AllowInsecure {
			l.set("skip-cert-verify", "true")
		}
	}
	// Surge 对这两种协议总是转发 UDP，没有这个参数；Surfboard 默认不转发
	if f == Surfboard && (s.Protocol == node.VMess || s.Protocol == node.Trojan) {
		l.set("udp-relay", "true")
	}
	line, ok, err := l.join(", ")
	return e.name + " = " + line, ok, err
}
