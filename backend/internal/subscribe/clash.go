package subscribe

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/goccy/go-yaml"

	"goboard/internal/httpx"
	"goboard/internal/node"
)

// flow 把 YAML 的值写成保持键顺序的 JSON。JSON 是 YAML 的子集，字符串始终带引号：各客户端的解析器规则不同，
// 不带引号的 12345678901234e5 会被读成数字，使整份配置无法导入。
func flow(v any) (string, error) {
	var parts []string
	switch v := v.(type) {
	case yaml.MapSlice:
		for _, item := range v {
			value, err := flow(item.Value)
			if err != nil {
				return "", err
			}
			parts = append(parts, encodeJSON(fmt.Sprint(item.Key))+": "+value)
		}
		return "{" + strings.Join(parts, ", ") + "}", nil
	case []any:
		for _, item := range v {
			value, err := flow(item)
			if err != nil {
				return "", err
			}
			parts = append(parts, value)
		}
		return "[" + strings.Join(parts, ", ") + "]", nil
	case float64:
		if math.IsInf(v, 0) || math.IsNaN(v) {
			return "", httpx.Invalid("模板中的数字不正确")
		}
	}
	return encodeJSON(v), nil
}

// flowSection 返回一个顶层配置项，列表每项一行。
func flowSection(key string, value any) (string, error) {
	list, ok := value.([]any)
	if !ok || len(list) == 0 {
		text, err := flow(value)
		return key + ": " + text + "\n", err
	}
	out := key + ":\n"
	for _, item := range list {
		text, err := flow(item)
		if err != nil {
			return "", err
		}
		out += "- " + text + "\n"
	}
	return out, nil
}

var clashKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

var clashPorts = []string{"port", "socks-port", "mixed-port", "redir-port", "tproxy-port"}

var clashBuiltin = []string{"DIRECT", "REJECT", "REJECT-DROP", "PASS", "COMPATIBLE", "GLOBAL"}

// parseClash 解析 Clash 系列的模板。
func (t *Template) parseClash(content []byte) error {
	if err := checkYAML(content); err != nil {
		return err
	}
	var sections yaml.MapSlice
	if err := yaml.UnmarshalWithOptions(content, &sections, yaml.UseOrderedMap()); err != nil {
		return yamlError(err)
	}
	if err := inspect(sections, 0); err != nil {
		return err
	}
	var in struct {
		Proxies   []map[string]any    `yaml:"proxies"`
		Groups    []map[string]any    `yaml:"proxy-groups"`
		Rules     []string            `yaml:"rules"`
		Providers map[string]any      `yaml:"rule-providers"`
		SubRules  map[string][]string `yaml:"sub-rules"`
	}
	if err := yaml.Unmarshal(content, &in); err != nil {
		return yamlError(err)
	}

	proxies := "proxies:\n"
	for _, p := range in.Proxies {
		name, ok := p["name"].(string)
		if !ok || name == "" {
			return errUnnamedGroup
		}
		t.reserved = append(t.reserved, name)
		proxies += "- " + encodeJSON(p) + "\n"
	}
	proxies += encodeJSON(markNodes)

	var groups []*group
	groupText, usesNodes := "proxy-groups:\n", false
	for _, g := range in.Groups {
		name, _ := g["name"].(string)
		kind, _ := g["type"].(string)
		if name == "" || kind == "" {
			return errUnnamedGroup
		}
		if !slices.Contains(t.format.groupTypes(), kind) {
			return errGroupType(kind)
		}
		t.reserved = append(t.reserved, name)
		// mihomo 可以自行收集全部节点或使用代理集合
		usesNodes = usesNodes || g["include-all"] == true || g["include-all-proxies"] == true
		out, _ := g["proxies"].([]any)
		if g["proxies"] != nil && out == nil {
			return errGroupMembers
		}
		if len(out) == 0 {
			groupText += "- " + encodeJSON(g) + "\n"
			continue
		}
		members, ok := stringsOf(out)
		if !ok {
			return errGroupMembers
		}
		parsed, err := newGroup(name, kind == "select", members)
		if err != nil {
			return err
		}
		usesNodes = usesNodes || parsed.dynamic()
		g["proxies"] = fmt.Sprint(markGroup, len(groups))
		groups = append(groups, parsed)
		groupText += "- " + encodeJSON(g) + "\n"
	}
	if len(in.Groups) == 0 {
		return errNoGroups
	}
	if !usesNodes {
		return errNoNodes
	}
	t.reserved, t.direct = append(t.reserved, clashBuiltin...), "DIRECT"
	if name, ok := repeated(t.reserved); ok {
		return errRepeatedGroup(name)
	}
	known := newReferences(t.reserved)
	if err := known.checkGroups(groups); err != nil {
		return err
	}
	rules := in.Rules
	for _, list := range in.SubRules {
		rules = append(rules, list...)
	}
	for _, rule := range rules {
		if err := t.format.checkClashRule(rule, known, in.Providers, in.SubRules); err != nil {
			return err
		}
	}

	var text strings.Builder
	if !slices.ContainsFunc(sections, func(s yaml.MapItem) bool { return s.Key == "proxies" }) {
		text.WriteString(proxies)
	}
	for _, s := range sections {
		switch s.Key {
		case "proxies":
			text.WriteString(proxies)
		case "proxy-groups":
			text.WriteString(groupText)
		default:
			key, ok := s.Key.(string)
			if !ok || !clashKey.MatchString(key) {
				return httpx.Invalidf("模板的配置项名称不正确：%v", s.Key)
			}
			if slices.Contains(clashPorts, key) && !validPort(s.Value) {
				return errPort(key)
			}
			section, err := flowSection(key, s.Value)
			if err != nil {
				return err
			}
			text.WriteString(section)
		}
	}
	t.variants = []variant{{segments: cut(text.String(), jsonMark, groups)}}
	return nil
}

// stringsOf 在每一项都是字符串时返回它们。
func stringsOf(list []any) ([]string, bool) {
	out := make([]string, len(list))
	for i, item := range list {
		var ok bool
		if out[i], ok = item.(string); !ok {
			return nil, false
		}
	}
	return out, true
}

// yamlError 只取第一行，其中有出错的行列位置，后面是带颜色的原文摘录。
func yamlError(err error) error {
	message, _, _ := strings.Cut(yaml.FormatError(err, false, false), "\n")
	return httpx.Invalidf("模板格式不正确：%s", message)
}

// clash 返回 Clash、Clash Meta 或 Stash 的配置。
func (r *Request) clash() ([]byte, error) {
	entries := collect(r, anyName, func(e endpoint) (string, bool, error) {
		p, err := clashProxy(e, r.Client.Format)
		if err != nil {
			return "", false, err
		}
		b, err := json.Marshal(p)
		return "- " + string(b), true, err
	})
	return r.Template.render(r, joinLines(entries), members(entries), encodeNames, escapeJSON), nil
}

func clashProxy(e endpoint, f Format) (map[string]any, error) {
	user, s := e.user, e.server
	c, client := s.Config, s.Client
	p := map[string]any{"name": e.name, "server": s.Host, "port": e.port(), "udp": true}
	switch s.Protocol {
	case node.VMess:
		p["type"], p["uuid"], p["alterId"], p["cipher"] = "vmess", user.Uuid, 0, "auto"
		clashStream(p, e)
		return p, clashTLS(p, e, f, "servername")
	case node.VLess:
		p["type"], p["uuid"] = "vless", user.Uuid
		if c.Flow != "" {
			p["flow"] = c.Flow
		}
		if client.Encryption != "" {
			p["encryption"] = client.Encryption
		}
		clashStream(p, e)
		// mihomo 的 VLESS 在 HTTP/2 传输上转发 UDP 会出错
		p["udp"] = c.StreamType != node.StreamH2
		if f == Stash {
			return p, clashTLS(p, e, f, "sni")
		}
		return p, clashTLS(p, e, f, "servername")
	case node.Trojan:
		p["type"], p["password"] = "trojan", user.Uuid
		clashStream(p, e)
		return p, clashTLS(p, e, f, "sni")
	case node.Shadowsocks:
		p["type"], p["cipher"], p["password"] = "ss", c.Cipher, e.shadowsocksPassword()
		switch c.Obfs {
		case node.ObfsPlain:
		case node.ObfsHTTP:
			p["plugin"], p["plugin-opts"] = "obfs", map[string]any{"mode": "http", "host": c.Host}
		case node.ObfsTLS:
			p["plugin"], p["plugin-opts"] = "obfs", map[string]any{"mode": "tls", "host": c.Host}
		default:
			return nil, fmt.Errorf("未知混淆方式：%s", c.Obfs)
		}
	case node.Hysteria:
		p["type"] = "hysteria2"
		// Stash 的键名与 mihomo 不同，带宽只写数字
		password, up, down, unit := "password", "up", "down", " Mbps"
		if f == Stash {
			password, up, down, unit = "auth", "up-speed", "down-speed", ""
		}
		p[password] = user.Uuid
		if c.Obfs == node.ObfsSalamander {
			p["obfs"], p["obfs-password"] = c.Obfs, c.ObfsPassword
		}
		if client.Ports != "" {
			p["ports"] = client.Ports
		}
		if client.HopInterval > 0 {
			p["hop-interval"] = client.HopInterval
		}
		if client.UpMbps > 0 {
			p[up] = fmt.Sprint(client.UpMbps, unit)
		}
		if client.DownMbps > 0 {
			p[down] = fmt.Sprint(client.DownMbps, unit)
		}
		return p, clashTLS(p, e, f, "sni")
	case node.AnyTLS:
		p["type"], p["password"] = "anytls", user.Uuid
		return p, clashTLS(p, e, f, "sni")
	case node.Mieru:
		p["type"], p["transport"], p["username"], p["password"] = "mieru", c.Transport, e.username(), user.Uuid
		if f == Stash {
			p["transport"] = strings.ToLower(c.Transport)
		}
		if client.Ports != "" {
			delete(p, "port")
			p["port-range"] = client.Ports
		}
		if client.Multiplexing != "" {
			p["multiplexing"] = client.Multiplexing
		}
		if c.TrafficPattern != "" {
			p["traffic-pattern"] = c.TrafficPattern
		}
	case node.Socks:
		p["type"], p["username"], p["password"] = "socks5", e.username(), user.Uuid
		if c.TLSType == node.TLS {
			p["tls"], p["skip-cert-verify"] = true, client.AllowInsecure
		}
	default:
		return nil, fmt.Errorf("未知节点协议：%s", s.Protocol)
	}
	return p, nil
}

// clashTLS 填写 TLS 参数，nameKey 是该协议存放 SNI 的字段。
func clashTLS(p map[string]any, e endpoint, f Format, nameKey string) error {
	s := e.server
	c, client := s.Config, s.Client
	reality := c.TLSType == node.TLSReality
	if !reality && !c.UsesTLS(s.Protocol) {
		return nil
	}
	p["tls"], p[nameKey] = true, client.ServerName(c)
	if len(client.ALPN) > 0 {
		p["alpn"] = client.ALPN
	}
	if client.AllowInsecure {
		p["skip-cert-verify"] = true
	}
	if f == Clash {
		return nil
	}
	if fingerprint := client.UTLS(); s.Protocol != node.Hysteria && fingerprint != "" {
		p["client-fingerprint"] = fingerprint
	}
	ech, err := c.ECHConfigList()
	if err != nil {
		return err
	}
	if ech != nil {
		p["ech-opts"] = map[string]any{"enable": true, "config": base64.StdEncoding.EncodeToString(ech)}
	}
	if reality {
		key, shortID, err := e.reality()
		if err != nil {
			return err
		}
		p["reality-opts"] = map[string]any{"public-key": key, "short-id": shortID}
	}
	return nil
}

func clashStream(p map[string]any, e endpoint) {
	c, host := e.server.Config, e.host()
	p["network"] = c.StreamType
	switch c.StreamType {
	case node.StreamTCP:
	case node.StreamHTTP:
		p["http-opts"] = map[string]any{"path": []string{c.Path}, "headers": map[string]any{"Host": []string{host}}}
	case node.StreamWS:
		p["ws-opts"] = map[string]any{"path": c.Path, "headers": map[string]any{"Host": host}}
	case node.StreamH2:
		p["h2-opts"] = map[string]any{"path": c.Path, "host": []string{host}}
	case node.StreamGRPC:
		p["grpc-opts"] = map[string]any{"grpc-service-name": c.ServiceName}
	case node.StreamXHTTP:
		p["xhttp-opts"] = clashXHTTP(c.XHTTPSettings)
	default:
		panic("未知传输方式：" + c.StreamType)
	}
}

func clashXHTTP(x *node.XHTTPSettings) map[string]any {
	opts := map[string]any{"path": x.Path}
	set := func(m map[string]any, key string, value any) {
		if !reflect.ValueOf(value).IsZero() {
			m[key] = value
		}
	}
	set(opts, "host", x.Host)
	// mihomo 没有 auto，不写 mode 时由它自行选择
	if x.Mode != "auto" {
		opts["mode"] = x.Mode
	}
	e := x.Extra
	if e == nil {
		return opts
	}
	if len(e.Headers) > 0 {
		headers := map[string]any{}
		for name, value := range e.Headers {
			headers[name] = value
		}
		opts["headers"] = headers
	}
	set(opts, "no-grpc-header", e.NoGRPCHeader)
	set(opts, "x-padding-bytes", string(e.XPaddingBytes))
	set(opts, "x-padding-obfs-mode", e.XPaddingObfsMode)
	set(opts, "x-padding-key", e.XPaddingKey)
	set(opts, "x-padding-header", e.XPaddingHeader)
	set(opts, "x-padding-placement", e.XPaddingPlacement)
	set(opts, "x-padding-method", e.XPaddingMethod)
	set(opts, "uplink-http-method", e.UplinkHTTPMethod)
	set(opts, "session-placement", e.SessionPlacement)
	set(opts, "session-key", e.SessionKey)
	set(opts, "seq-placement", e.SeqPlacement)
	set(opts, "seq-key", e.SeqKey)
	set(opts, "uplink-data-placement", e.UplinkDataPlacement)
	set(opts, "uplink-data-key", e.UplinkDataKey)
	set(opts, "uplink-chunk-size", string(e.UplinkChunkSize))
	set(opts, "sc-max-each-post-bytes", string(e.ScMaxEachPostBytes))
	set(opts, "sc-min-posts-interval-ms", string(e.ScMinPostsIntervalMs))
	if e.Xmux != nil {
		reuse := map[string]any{}
		set(reuse, "max-concurrency", string(e.Xmux.MaxConcurrency))
		set(reuse, "max-connections", string(e.Xmux.MaxConnections))
		set(reuse, "c-max-reuse-times", string(e.Xmux.CMaxReuseTimes))
		set(reuse, "h-max-request-times", string(e.Xmux.HMaxRequestTimes))
		set(reuse, "h-max-reusable-secs", string(e.Xmux.HMaxReusableSecs))
		set(reuse, "h-keep-alive-period", e.Xmux.HKeepAlivePeriod)
		opts["reuse-settings"] = reuse
	}
	return opts
}
