package subscribe

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"goboard/internal/httpx"
	"goboard/internal/node"
)

type object = map[string]any

// objects 返回 parent[key] 中的对象，类型不符时返回 false。单个对象等同于只有一项的列表。
func objects(parent object, key string) ([]object, bool) {
	switch v := parent[key].(type) {
	case nil:
		return nil, true
	case object:
		return []object{v}, true
	case []any:
		out := make([]object, len(v))
		for i, item := range v {
			var ok bool
			if out[i], ok = item.(object); !ok {
				return nil, false
			}
		}
		return out, true
	default:
		return nil, false
	}
}

func text(o object, key string) string {
	s, _ := o[key].(string)
	return s
}

func section(o object, key string) object {
	v, _ := o[key].(object)
	return v
}

// parseSingBox 解析 sing-box 的模板，模板使用 1.12 的写法，旧版和 1.14 以上的版本由此转换。
func (t *Template) parseSingBox(content []byte) error {
	for _, v := range []struct {
		before  string
		convert func(object)
	}{
		{"1.11", func(o object) { singBox{o}.toLegacyDNS(); singBox{o}.toLegacyActions() }},
		{"1.12", func(o object) { singBox{o}.toLegacyDNS() }},
		{"1.14", func(object) {}},
		{"", func(o object) { singBox{o}.toHTTPClient() }},
	} {
		var root object
		if err := json.Unmarshal(content, &root); err != nil {
			return jsonError(content, err)
		}
		if root == nil {
			return httpx.Invalid("模板应为 JSON 对象")
		}
		if err := inspect(root, 0); err != nil {
			return err
		}
		groups, err := t.singBoxGroups(root)
		if err != nil {
			return err
		}
		v.convert(root)
		// 版本未知时使用模板原本的写法，1.12 到 1.15 都接受
		if v.before == "1.14" {
			t.unknown = len(t.variants)
		}
		var b strings.Builder
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(root); err != nil {
			return err
		}
		t.variants = append(t.variants, variant{v.before, cut(b.String(), jsonMark, groups)})
	}
	return nil
}

func jsonError(content []byte, err error) error {
	if e, ok := errors.AsType[*json.SyntaxError](err); ok {
		line := strings.Count(string(content[:min(int(e.Offset), len(content))]), "\n") + 1
		return httpx.Invalidf("第 %d 行的 JSON 格式不正确", line)
	}
	return httpx.Invalid("模板应为 JSON 对象")
}

// singBoxGroups 检查出站及对它们的引用，并在 root 中标出插入节点的位置。
func (t *Template) singBoxGroups(root object) ([]*group, error) {
	outbounds, ok := objects(root, "outbounds")
	if !ok || len(outbounds) == 0 {
		return nil, errNoGroups
	}
	t.reserved, t.direct = nil, ""
	// detours 是出站之间的 detour 引用，与分组一起检查循环
	var groups, detours []*group
	usesNodes := false
	list := make([]any, 0, len(outbounds)+1)
	for _, o := range outbounds {
		tag, kind := text(o, "tag"), text(o, "type")
		if tag == "" || kind == "" {
			return nil, errUnnamedGroup
		}
		t.reserved = append(t.reserved, tag)
		list = append(list, o)
		if detour := text(o, "detour"); detour != "" {
			detours = append(detours, &group{name: tag, items: []groupItem{{name: detour}}})
		}
		if !slices.Contains(t.format.groupTypes(), kind) && kind != "block" && kind != "dns" {
			return nil, errGroupType(kind)
		}
		switch kind {
		case "direct":
			t.direct = tag
		case "block", "dns":
			return nil, httpx.Invalidf("sing-box 模板应使用 1.12 的写法，不支持 %s 出站", kind)
		case "selector", "urltest":
			items, ok := o["outbounds"].([]any)
			if !ok {
				return nil, errGroupMembers
			}
			members, ok := stringsOf(items)
			if !ok {
				return nil, errGroupMembers
			}
			g, err := newGroup(tag, kind == "selector", members)
			if err != nil {
				return nil, err
			}
			usesNodes = usesNodes || g.dynamic()
			o["outbounds"] = fmt.Sprint(markGroup, len(groups))
			groups = append(groups, g)
		}
	}
	root["outbounds"] = append(list, markNodes)
	if len(groups) == 0 {
		return nil, errNoGroups
	}
	if !usesNodes {
		return nil, errNoNodes
	}
	if t.direct == "" {
		return nil, httpx.Invalid("模板需要包含 type 为 direct 的出站")
	}
	if name, ok := repeated(t.reserved); ok {
		return nil, errRepeatedGroup(name)
	}
	return groups, t.checkSingBox(root, append(detours, groups...))
}

func (t *Template) checkSingBox(root object, groups []*group) error {
	known := newReferences(t.reserved)
	if err := known.checkGroups(groups); err != nil {
		return err
	}
	dns, route := section(root, "dns"), section(root, "route")
	servers, ok1 := objects(dns, "servers")
	dnsRules, ok2 := objects(dns, "rules")
	rules, ok3 := objects(route, "rules")
	sets, ok4 := objects(route, "rule_set")
	inbounds, ok5 := objects(root, "inbounds")
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 {
		return httpx.Invalid("模板的 inbounds、dns 或 route 格式不正确")
	}
	if text(route, "default_domain_resolver") == "" && section(route, "default_domain_resolver") == nil {
		return httpx.Invalid("sing-box 模板需要设置 route.default_domain_resolver")
	}
	for _, in := range inbounds {
		if port, ok := in["listen_port"]; ok && !validPort(port) {
			return errPort("listen_port")
		}
	}
	var used []string
	for _, s := range servers {
		if text(s, "type") == "" {
			return httpx.Invalid("sing-box 模板应使用 1.12 的写法，DNS 服务器需要设置 type")
		}
		used = append(used, text(s, "detour"))
	}
	setTags := references{}
	for _, s := range sets {
		setTags[text(s, "tag")] = true
		used = append(used, text(s, "download_detour"))
	}
	for _, r := range append(rules, dnsRules...) {
		used = append(used, text(r, "outbound"))
		if err := checkSingBoxRule(r, setTags); err != nil {
			return err
		}
	}
	for _, name := range append(used, text(route, "final")) {
		if name != "" {
			if err := known.check(name); err != nil {
				return err
			}
		}
	}
	return nil
}

// singBox 把 1.12 写法的配置转换成其他版本的写法。
type singBox struct{ root object }

func (s singBox) directTag() string {
	outbounds, _ := objects(s.root, "outbounds")
	for _, o := range outbounds {
		if text(o, "type") == "direct" {
			return text(o, "tag")
		}
	}
	return ""
}

// toHTTPClient 用于 1.14 以上：下载规则集的出站写在 http_client 里，旧写法在 1.16 移除。
func (s singBox) toHTTPClient() {
	sets, _ := objects(section(s.root, "route"), "rule_set")
	for _, set := range sets {
		if detour := text(set, "download_detour"); detour != "" && set["http_client"] == nil {
			delete(set, "download_detour")
			set["http_client"] = object{"detour": detour}
		}
	}
}

// toLegacyDNS 用于 1.12 以前：DNS 服务器写成网址，节点域名的解析由 DNS 规则指定。
func (s singBox) toLegacyDNS() {
	dns, route := section(s.root, "dns"), section(s.root, "route")
	resolver := text(route, "default_domain_resolver")
	if o := section(route, "default_domain_resolver"); o != nil {
		resolver = text(o, "server")
	}
	delete(route, "default_domain_resolver")
	if dns == nil {
		return
	}
	servers, _ := objects(dns, "servers")
	list := []any{}
	for _, server := range servers {
		kind := text(server, "type")
		old := object{"tag": server["tag"]}
		address := text(server, "server")
		if port, ok := server["server_port"]; ok {
			address += fmt.Sprint(":", port)
		}
		switch kind {
		case "local":
			old["address"] = "local"
		case "fakeip":
			old["address"] = "fakeip"
			fakeip := object{"enabled": true}
			for _, key := range []string{"inet4_range", "inet6_range"} {
				if server[key] != nil {
					fakeip[key] = server[key]
				}
			}
			dns["fakeip"] = fakeip
		case "https", "h3":
			path := text(server, "path")
			if path == "" {
				path = "/dns-query"
			}
			old["address"] = kind + "://" + address + path
		case "udp", "tcp", "tls", "quic":
			old["address"] = kind + "://" + address
		default:
			// 旧版没有对应的类型，如 hosts、dhcp，退回系统解析
			old["address"] = "local"
		}
		if resolver := text(server, "domain_resolver"); resolver != "" {
			old["address_resolver"] = resolver
		}
		if kind != "fakeip" {
			// 旧写法省略 detour 时使用默认出站，新写法省略时直连
			old["detour"] = text(server, "detour")
			if old["detour"] == "" {
				old["detour"] = s.directTag()
			}
		}
		list = append(list, old)
	}
	dns["servers"] = list
	if resolver != "" {
		rules, _ := objects(dns, "rules")
		out := []any{object{"outbound": "any", "server": resolver}}
		for _, r := range rules {
			out = append(out, r)
		}
		dns["rules"] = out
	}
}

// toLegacyActions 用于 1.11 以前：没有规则动作，嗅探是入站的参数，拒绝和 DNS 是特殊的出站。
func (s singBox) toLegacyActions() {
	const block, dns = "block-out", "dns-out"
	route := section(s.root, "route")
	rules, _ := objects(route, "rules")
	special := map[string]string{}
	list := []any{}
	for _, r := range rules {
		action := text(r, "action")
		delete(r, "action")
		switch action {
		case "", "route":
			list = append(list, r)
		case "reject":
			delete(r, "method")
			delete(r, "no_drop")
			r["outbound"], special[block] = block, "block"
			list = append(list, r)
		case "hijack-dns":
			r["outbound"], special[dns] = dns, "dns"
			list = append(list, r)
		case "sniff":
			inbounds, _ := objects(s.root, "inbounds")
			for _, in := range inbounds {
				in["sniff"] = true
			}
		default:
			// 其余动作只影响连接细节，旧版没有对应的写法
		}
	}
	if route != nil {
		route["rules"] = list
	}
	outbounds, _ := s.root["outbounds"].([]any)
	// 固定顺序，使同一模板的输出不变
	for _, tag := range []string{block, dns} {
		if kind := special[tag]; kind != "" {
			outbounds = append([]any{object{"type": kind, "tag": tag}}, outbounds...)
		}
	}
	s.root["outbounds"] = outbounds
	if dnsSection := section(s.root, "dns"); dnsSection != nil {
		dnsRules, _ := objects(dnsSection, "rules")
		for _, r := range dnsRules {
			delete(r, "action")
		}
	}
}

func (r *Request) singBox() ([]byte, error) {
	entries := collect(r, anyName, func(e endpoint) (string, bool, error) {
		o, err := singBoxOutbound(e, r.Client.version)
		if err != nil {
			return "", false, err
		}
		b, err := json.Marshal(o)
		return string(b), true, err
	})
	lines := make([]string, len(entries))
	for i, e := range entries {
		lines[i] = e.value
	}
	return r.Template.render(r, strings.Join(lines, ",\n    "), members(entries), encodeNames, escapeJSON), nil
}

func singBoxOutbound(e endpoint, v version) (object, error) {
	s := e.server
	c, client := s.Config, s.Client
	o := object{"tag": e.name, "server": s.Host, "server_port": e.port()}
	switch s.Protocol {
	case node.VMess:
		o["type"], o["uuid"], o["security"], o["alter_id"] = "vmess", e.user.Uuid, "auto", 0
	case node.VLess:
		o["type"], o["uuid"] = "vless", e.user.Uuid
		if c.Flow != "" {
			o["flow"] = c.Flow
		}
	case node.Trojan:
		o["type"], o["password"] = "trojan", e.user.Uuid
	case node.Shadowsocks:
		o["type"], o["method"], o["password"] = "shadowsocks", c.Cipher, e.shadowsocksPassword()
		if options := simpleObfs(c); options != "" {
			o["plugin"], o["plugin_opts"] = "obfs-local", options
		}
	case node.Hysteria:
		o["type"], o["password"] = "hysteria2", e.user.Uuid
		if c.Obfs == node.ObfsSalamander {
			o["obfs"] = object{"type": c.Obfs, "password": c.ObfsPassword}
		}
		if client.UpMbps > 0 {
			o["up_mbps"] = client.UpMbps
		}
		if client.DownMbps > 0 {
			o["down_mbps"] = client.DownMbps
		}
		// 端口跳跃从 1.11 开始支持，更早的版本使用固定端口
		if client.Ports != "" && !v.before("1.11") {
			delete(o, "server_port")
			o["server_ports"] = []string{strings.Replace(client.Ports, "-", ":", 1)}
			if client.HopInterval > 0 {
				o["hop_interval"] = fmt.Sprintf("%ds", client.HopInterval)
			}
		}
	case node.AnyTLS:
		o["type"], o["password"] = "anytls", e.user.Uuid
	case node.Socks:
		o["type"], o["version"], o["username"], o["password"] = "socks", "5", e.username(), e.user.Uuid
	case node.Mieru:
		return nil, errors.New("sing-box 不支持 mieru")
	default:
		return nil, fmt.Errorf("未知节点协议：%s", s.Protocol)
	}
	if transport := singBoxTransport(e); transport != nil {
		o["transport"] = transport
	}
	tls, err := singBoxTLS(e)
	if tls != nil {
		o["tls"] = tls
	}
	return o, err
}

func singBoxTransport(e endpoint) object {
	c := e.server.Config
	switch c.StreamType {
	case "", node.StreamTCP:
		return nil
	case node.StreamWS:
		return object{"type": "ws", "path": c.Path, "headers": object{"Host": e.host()}}
	case node.StreamGRPC:
		return object{"type": "grpc", "service_name": c.ServiceName}
	case node.StreamHTTP:
		return object{"type": "http", "host": []string{e.host()}, "path": c.Path, "method": "GET"}
	case node.StreamH2:
		return object{"type": "http", "host": []string{e.host()}, "path": c.Path}
	case node.StreamXHTTP:
		panic("sing-box 不支持 XHTTP")
	default:
		panic("未知传输方式：" + c.StreamType)
	}
}

func singBoxTLS(e endpoint) (object, error) {
	s := e.server
	c, client := s.Config, s.Client
	reality := c.TLSType == node.TLSReality
	if !reality && !c.UsesTLS(s.Protocol) {
		return nil, nil
	}
	tls := object{"enabled": true, "server_name": client.ServerName(c)}
	if len(client.ALPN) > 0 {
		tls["alpn"] = client.ALPN
	}
	if client.AllowInsecure {
		tls["insecure"] = true
	}
	if fingerprint := client.UTLS(); s.Protocol != node.Hysteria && fingerprint != "" {
		tls["utls"] = object{"enabled": true, "fingerprint": fingerprint}
	}
	ech, err := c.ECHConfigList()
	if err != nil {
		return nil, err
	}
	if ech != nil {
		tls["ech"] = object{"enabled": true, "config": []string{
			"-----BEGIN ECH CONFIGS-----", base64.StdEncoding.EncodeToString(ech), "-----END ECH CONFIGS-----",
		}}
	}
	if reality {
		key, shortID, err := e.reality()
		if err != nil {
			return nil, err
		}
		tls["reality"] = object{"enabled": true, "public_key": key, "short_id": shortID}
	}
	return tls, nil
}

// simpleObfs 返回 obfs-local 插件的参数，没有混淆时为空。
func simpleObfs(c node.Config) string {
	switch c.Obfs {
	case node.ObfsPlain:
		return ""
	case node.ObfsHTTP:
		return "obfs=http;obfs-host=" + c.Host
	case node.ObfsTLS:
		return "obfs=tls;obfs-host=" + c.Host
	default:
		panic("未知混淆方式：" + c.Obfs)
	}
}
