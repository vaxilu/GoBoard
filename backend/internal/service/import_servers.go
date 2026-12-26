package service

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"slices"
	"strconv"
	"strings"

	"goboard/internal/httpx"
	"goboard/internal/legacy"
	"goboard/internal/node"
	"goboard/internal/store/db"
)

// legacyServerTables 是 v2board 与较早的 Xboard 的节点表，每种协议一张，ID 各自从 1 开始。
// v2node 是 wyx2685 版中不分协议的表，协议在 protocol 列。较新的 Xboard 只有一张 v2_server。
var legacyServerTables = []string{"vmess", "vless", "trojan", "shadowsocks", "hysteria", "tuic", "anytls", "v2node"}

type legacyServerKey struct {
	table string
	id    int64
}

// importedServer 是从旧面板读取的一个节点。
type importedServer struct {
	key, parent legacyServerKey
	kind        string
	settings    legacySettings
	input       ServerInput
	// nodeID 是旧面板对接时使用的 ID，不同协议的可能相同
	nodeID           int64
	sort             int64
	upload, download int64
	// routes 是选择的路由规则
	routes []int64
	// ech 表示客户端使用 ECH
	ech bool
	// row 是写入后的内容，没有导入时为 nil
	row *db.Server
}

func (s *importedServer) label() string {
	return fmt.Sprintf("%s（%s %d）", s.input.Name, s.kind, s.key.id)
}

// importRejection 是节点不能导入的原因。
type importRejection string

func (e importRejection) Error() string { return string(e) }

func (r *importRun) importServers() error {
	servers, err := r.readServers()
	if err != nil {
		return err
	}
	slices.SortStableFunc(servers, func(a, b *importedServer) int { return cmp.Compare(a.sort, b.sort) })
	index := make(map[legacyServerKey]*importedServer, len(servers))
	for _, s := range servers {
		index[s.key] = s
	}
	if err := r.q.LockServerCreation(r.ctx); err != nil {
		return err
	}
	// 先写入保留节点 ID 的，再写入需要重新分配的，最后写入子节点
	var renumbered, children []*importedServer
	taken := map[int64]bool{}
	for _, s := range servers {
		if s.parent.id != 0 {
			children = append(children, s)
			continue
		}
		if s.nodeID < 1 || s.nodeID > math.MaxInt32 || taken[s.nodeID] {
			renumbered = append(renumbered, s)
			continue
		}
		s.input.NodeID = new(int32(s.nodeID))
		if err := r.importServer(s, nil); err != nil {
			return err
		}
		taken[s.nodeID] = s.row != nil
	}
	for _, s := range renumbered {
		if err := r.importServer(s, nil); err != nil {
			return err
		}
		if s.row != nil {
			r.report.note("节点 ID 与其他节点重复的节点，已重新分配", fmt.Sprintf("%s → %d", s.label(), *s.row.NodeID))
		}
	}
	for _, s := range children {
		root := s
		for range servers {
			if root == nil || root.parent.id == 0 {
				break
			}
			root = index[root.parent]
		}
		if root == nil || root.row == nil {
			r.report.note("父节点不存在或没有导入的子节点，没有导入", s.label())
			continue
		}
		if err := r.importServer(s, root.row); err != nil {
			return err
		}
	}

	count := ImportCount{Name: "节点", Read: len(servers)}
	for i, s := range servers {
		if s.row == nil {
			continue
		}
		count.Imported++
		r.servers[s.key] = s.row.ID
		// 子节点使用父节点的规则
		if s.parent.id == 0 {
			for _, route := range s.routes {
				r.routes[route] = append(r.routes[route], s.row.ID)
			}
		}
		if err := r.exec("UPDATE server SET sort = ?, upload = ?, download = ? WHERE id = ?", i+1, s.upload, s.download, s.row.ID); err != nil {
			return err
		}
	}
	r.report.Counts = append(r.report.Counts, count)
	return nil
}

func (r *importRun) readServers() ([]*importedServer, error) {
	var servers []*importedServer
	read := func(table, kind string) error {
		return r.source.Each(r.ctx, table, []string{"name", "host", "port", "server_port", "rate"}, func(row legacy.Row) error {
			servers = append(servers, r.readServer(table, kind, row))
			return nil
		})
	}
	const unified = "v2_server"
	if ok, err := r.source.Exists(r.ctx, unified); err != nil {
		return nil, err
	} else if ok {
		err := read(unified, "")
		return servers, err
	}
	for _, kind := range legacyServerTables {
		table := "v2_server_" + kind
		ok, err := r.source.Exists(r.ctx, table)
		if err == nil && ok {
			err = read(table, kind)
		}
		if err != nil {
			return nil, err
		}
	}
	return servers, nil
}

func (r *importRun) readServer(table, kind string, row legacy.Row) *importedServer {
	s := &importedServer{
		key: legacyServerKey{table, row.Int("id")}, kind: kind, nodeID: row.Int("id"), sort: row.Int("sort"),
		upload: max(row.Int("u"), 0), download: max(row.Int("d"), 0),
	}
	if parent := row.Int("parent_id"); parent != s.key.id {
		s.parent = legacyServerKey{table, parent}
	}
	groups := "group_id"
	if row.Has("protocol_settings") {
		groups = "group_ids"
		s.kind = row.Text("type")
		s.settings = row.Object("protocol_settings")
		// 有自定义 ID 时，节点用它对接
		if code := row.Optional("code"); code != nil {
			s.nodeID = *code
		}
	} else {
		s.settings = row.Values()
		if kind == "v2node" {
			s.kind = row.Text("protocol")
		} else if kind == "hysteria" && !row.Has("version") {
			s.settings["version"] = "1"
		}
	}
	s.input = ServerInput{
		Name: cmp.Or(clip(row.Text("name"), 64), fmt.Sprintf("节点 %d", s.key.id)),
		Host: strings.Trim(strings.TrimSpace(row.Text("host")), "[]"),
		// 较早的版本没有 enabled，空值也表示启用
		Visible: row.Bool("show"), Enabled: row.Optional("enabled") == nil || row.Bool("enabled"), Tags: legacyTags(row),
		TrafficLimit: legacyLimit(row.Optional("transfer_enable"), maxTotal), RateRanges: node.RateRanges{},
		Config: node.Config{Port: int(row.Int("server_port"))},
	}
	for _, text := range row.List(groups) {
		if id, err := strconv.ParseInt(text, 10, 64); err == nil && r.groups[id] {
			s.input.GroupIDs = append(s.input.GroupIDs, id)
		}
	}
	for _, column := range []string{"route_ids", "route_id"} {
		for _, text := range row.List(column) {
			if id, err := strconv.ParseInt(text, 10, 64); err == nil && !slices.Contains(s.routes, id) {
				s.routes = append(s.routes, id)
			}
		}
	}
	if cert := legacySettings(row.Object("cert_config")); !slices.Contains([]string{"", "none"}, cert.text("cert_mode", "mode", "type")) {
		r.report.note("由旧面板下发证书的节点，证书没有导入，请在节点的 soga 中设置", s.label())
	}
	s.readPorts(row.Text("port"), r.report)
	s.readRates(row, r.report)
	if len(row.List("custom_outbounds"))+len(row.List("custom_routes")) > 0 {
		r.report.note("节点的自定义出站与路由没有导入，格式不通用，请在代理出口与路由规则中重新添加", s.label())
	}
	return s
}

// readPorts 解析连接端口：单个端口、范围，或用逗号分隔的多段，如 443,20000-30000。
func (s *importedServer) readPorts(text string, report *ImportReport) {
	dropped := false
	for i, part := range strings.Split(text, ",") {
		low, high, ranged := strings.Cut(strings.TrimSpace(part), "-")
		from, _ := strconv.ParseInt(strings.TrimSpace(low), 10, 32)
		if i == 0 {
			s.input.Port = int32(from)
		}
		if ranged && s.input.Client.Ports == "" {
			s.input.Client.Ports = strings.TrimSpace(low) + "-" + strings.TrimSpace(high)
		} else if i > 0 {
			dropped = true
		}
	}
	if dropped {
		report.note("连接端口有多段的节点，只保留第一个端口和第一段范围", s.label())
	}
}

// readRates 读取倍率。格式不正确时倍率为负数，由之后的校验拒绝。
func (s *importedServer) readRates(row legacy.Row, report *ImportReport) {
	rounded := false
	percent := func(text string) int32 {
		n, exact, ok := legacyHundredths(text)
		if !ok || n < 0 || n > math.MaxInt32 {
			return -1
		}
		rounded = rounded || !exact
		return int32(n)
	}
	s.input.RatePercent = percent(row.Text("rate"))
	if row.Bool("rate_time_enable") {
		var ranges []struct {
			Start, End string
			Rate       json.Number
		}
		if err := json.Unmarshal([]byte(cmp.Or(row.Text("rate_time_ranges"), "null")), &ranges); err != nil {
			s.input.RatePercent = -1
		}
		// 旧面板的时段可以重叠，以第一个为准，因此先算出每分钟的倍率，再合并成时段
		var minutes [24 * 60]int32
		for i := range minutes {
			minutes[i] = s.input.RatePercent
			now := fmt.Sprintf("%02d:%02d", i/60, i%60)
			for _, item := range ranges {
				// 旧面板包含结束的那一分钟。只对 07:59 这样的写法保留，否则 08:00 会变成 08:01
				if now >= item.Start && (now < item.End || now == item.End && strings.HasSuffix(now, ":59")) {
					minutes[i] = percent(item.Rate.String())
					break
				}
			}
		}
		s.input.RatePercent, s.input.RateRanges = mergeRates(minutes, s.input.RatePercent)
	}
	if rounded {
		report.note("倍率超过两位小数的节点，已四舍五入", s.label())
	}
}

// mergeRates 把每分钟的倍率合并成时段，全天相同时直接作为基础倍率。
func mergeRates(minutes [24 * 60]int32, base int32) (int32, node.RateRanges) {
	ranges := node.RateRanges{}
	start := 0
	for i := 1; i <= len(minutes); i++ {
		if i < len(minutes) && minutes[i] == minutes[start] {
			continue
		}
		if start == 0 && i == len(minutes) {
			return minutes[0], ranges
		}
		if minutes[start] != base {
			ranges = append(ranges, node.RateRange{
				Start: fmt.Sprintf("%02d:%02d", start/60, start%60), End: fmt.Sprintf("%02d:%02d", i/60%24, i%60), RatePercent: minutes[start],
			})
		}
		start = i
	}
	return base, ranges
}

// importServer 写入一个节点，不符合要求时记录原因并跳过。parent 是已写入的父节点。
func (r *importRun) importServer(s *importedServer, parent *db.Server) error {
	in := &s.input
	err := s.convert(r.report)
	if err == nil && parent != nil {
		err = s.inherit(parent, r.report)
	}
	if err == nil {
		// 同一个旧 ID 可能属于不同协议的节点，因此用已写入的数量区分重名的节点
		var written int64
		if err := r.tx.QueryRowContext(r.ctx, "SELECT COUNT(*) FROM server").Scan(&written); err != nil {
			return err
		}
		regenerated := parent == nil && in.Config.TLSType == node.TLSReality && (in.Config.PrivateKey == "" || len(in.Config.ShortIDs) == 0)
		_, err = r.named(written+1, in.Name, func(name string) error {
			in.Name = name
			if err := in.normalize(); err != nil {
				return err
			}
			var row db.Server
			if err := in.apply(&row, parent); err != nil {
				return err
			}
			id, err := insertServer(r.ctx, r.q, &row, in.GroupIDs)
			if err == nil {
				row.ID = id
				s.row = &row
			}
			return err
		})
		if err == nil && regenerated {
			r.report.note("缺少 Reality 私钥或 Short ID 的节点，已重新生成，用户需要更新订阅", s.label())
		}
		if err == nil {
			config := s.row.Config
			if parent != nil {
				config = parent.Config
			}
			// 用户在这些节点上的密码或用户名与旧面板的算法不同
			if s.row.Protocol == node.Mieru || s.row.Protocol == node.Socks || config.Is2022() {
				r.report.note("使用 Shadowsocks 2022、Mieru 或 SOCKS5 的节点，用户需要更新订阅", s.label())
			}
		}
	}
	var rejection importRejection
	if _, invalid := errors.AsType[*httpx.Error](err); invalid || errors.As(err, &rejection) {
		r.report.note("没有导入的节点，"+httpx.Text(err), s.label())
		return nil
	}
	return err
}

// inherit 使子节点沿用父节点的配置，只保留自己的客户端参数。
func (s *importedServer) inherit(parent *db.Server, report *ImportReport) error {
	own, client, inherited := s.input.Config, s.input.Client, parent.Config
	if s.input.Protocol != parent.Protocol {
		return importRejection("子节点与父节点的协议不同")
	}
	entryTLS := own.TLSType == node.TLS && inherited.TLSType == node.TLSNone
	if own.TLSType == node.TLSNone && inherited.TLSType != node.TLSNone {
		return importRejection("子节点没有使用 TLS，而父节点使用")
	}
	path := func(c node.Config) string {
		if c.XHTTPSettings != nil {
			return c.XHTTPSettings.Path
		}
		return c.Path
	}
	if own.StreamType != inherited.StreamType || path(own) != path(inherited) || own.ServiceName != inherited.ServiceName || own.Flow != inherited.Flow ||
		own.Cipher != inherited.Cipher || own.Obfs != inherited.Obfs || own.TLSType != inherited.TLSType && !entryTLS {
		report.note("传输、TLS 或加密设置与父节点不同的子节点，导入后使用父节点的设置，请检查", s.label())
	}
	client.EntryTLS = entryTLS
	_, client = client.Inherit(parent.Protocol, inherited, parent.Client)
	client.EntryTLS, client.NoECH = entryTLS, !s.ech && inherited.ECHKey != ""
	client.Encryption = ""
	if client.SNI == parent.Client.SNI {
		client.SNI = ""
	}
	s.input.ParentID, s.input.Client, s.input.Config = &parent.ID, client, node.Config{}
	return nil
}

// legacySettings 是节点的协议参数：Xboard 为 protocol_settings，v2board 为整行数据。
// 两者的含义相近而位置不同，因此读取时依次给出可能的位置。
type legacySettings map[string]any

// find 返回 paths 中第一个有值的内容，路径用点分隔。
func (s legacySettings) find(paths ...string) any {
	for _, path := range paths {
		var value any = map[string]any(s)
		for key := range strings.SplitSeq(path, ".") {
			fields, _ := value.(map[string]any)
			value = fields[key]
		}
		if value != nil && value != "" {
			return value
		}
	}
	return nil
}

// list 返回数组中的各项，单个值视为只有一项。
func (s legacySettings) list(paths ...string) []string {
	var out []string
	add := func(value any) {
		switch v := value.(type) {
		case string, json.Number, bool:
			if text := strings.TrimSpace(fmt.Sprint(v)); text != "" {
				out = append(out, text)
			}
		}
	}
	if items, ok := s.find(paths...).([]any); ok {
		for _, item := range items {
			add(item)
		}
	} else {
		add(s.find(paths...))
	}
	return out
}

// text 返回文字，数组取第一项。
func (s legacySettings) text(paths ...string) string {
	if items := s.list(paths...); len(items) > 0 {
		return items[0]
	}
	return ""
}

func (s legacySettings) number(paths ...string) int {
	n, _ := strconv.ParseFloat(s.text(paths...), 64)
	return int(max(min(n, math.MaxInt32), math.MinInt32))
}

func (s legacySettings) flag(paths ...string) bool {
	on, _ := strconv.ParseBool(s.text(paths...))
	return on
}

// network 读取传输方式的参数。
func (s legacySettings) network(name string) string {
	return s.text("network_settings."+name, "networkSettings."+name)
}

// convert 把旧面板的协议参数转换为配置与客户端参数。
func (s *importedServer) convert(report *ImportReport) error {
	in, set := &s.input, s.settings
	switch s.kind {
	case "vmess", "v2ray":
		in.Protocol = node.VMess
	case "vless":
		in.Protocol = node.VLess
	case "trojan":
		in.Protocol = node.Trojan
	case "shadowsocks":
		in.Protocol = node.Shadowsocks
	case "hysteria", "hysteria2":
		in.Protocol = node.Hysteria
		if s.kind == "hysteria" && set.text("version") == "1" {
			return importRejection("soga 不支持 Hysteria 1")
		}
	case "anytls":
		in.Protocol = node.AnyTLS
	case "mieru":
		in.Protocol = node.Mieru
	case "socks":
		in.Protocol = node.Socks
	default:
		return importRejection("soga 不支持 " + s.kind + " 协议")
	}

	switch in.Protocol {
	case node.VMess, node.VLess, node.Trojan:
		if err := s.convertStream(); err != nil {
			return err
		}
		s.convertTLS(report)
		if in.Protocol == node.VLess {
			s.convertVLess()
		}
	case node.AnyTLS:
		if network := set.text("network"); network != "" && network != "tcp" {
			return importRejection("AnyTLS 不支持 " + network + " 传输")
		}
		s.convertTLS(report)
		in.Config.PaddingScheme = set.list("padding_scheme")
	case node.Shadowsocks:
		return s.convertShadowsocks()
	case node.Hysteria:
		s.convertTLS(report)
		s.convertHysteria()
	case node.Mieru:
		in.Config.Transport = strings.ToUpper(cmp.Or(set.text("transport"), node.TransportTCP))
		in.Config.TrafficPattern = set.text("traffic_pattern")
	case node.Socks:
		s.convertTLS(report)
	default:
		panic("未知节点协议：" + string(in.Protocol))
	}
	return nil
}

func (s *importedServer) convertStream() error {
	set, c, client := s.settings, &s.input.Config, &s.input.Client
	network := set.text("network")
	switch network {
	case "", "tcp":
		c.StreamType = node.StreamTCP
		if set.network("header.type") == "http" {
			c.StreamType = node.StreamHTTP
			c.Path = cmp.Or(set.network("header.request.path"), "/")
			client.Host = set.network("header.request.headers.Host")
		}
		return nil
	case "ws":
		c.StreamType, c.Path = node.StreamWS, cmp.Or(set.network("path"), "/")
		client.Host = cmp.Or(set.network("headers.Host"), set.network("host"))
		return nil
	case "grpc":
		c.StreamType, c.ServiceName = node.StreamGRPC, set.network("serviceName")
		return nil
	// v2board 把 HTTP/2 称为 http
	case "h2", "http":
		c.StreamType, c.Path = node.StreamH2, cmp.Or(set.network("path"), "/")
		client.Host = set.network("host")
		return nil
	case "xhttp":
		if s.input.Protocol == node.VLess {
			c.StreamType = node.StreamXHTTP
			c.XHTTPSettings = &node.XHTTPSettings{
				Host: set.network("host"), Path: cmp.Or(set.network("path"), "/"), Mode: cmp.Or(set.network("mode"), "auto"),
			}
			extra, _ := set.find("network_settings.extra").(map[string]any)
			if len(extra) == 0 {
				return nil
			}
			body, err := json.Marshal(extra)
			if err != nil {
				return err
			}
			c.XHTTPSettings.Extra = &node.XHTTPExtra{}
			return c.XHTTPSettings.Extra.UnmarshalJSON(body)
		}
	}
	return importRejection("不支持 " + network + " 传输")
}

func (s *importedServer) convertTLS(report *ImportReport) {
	set, p, c, client := s.settings, s.input.Protocol, &s.input.Config, &s.input.Client
	mode := set.number("tls")
	fingerprint := set.text("tls_settings.fingerprint")
	if set.flag("utls.enabled") {
		fingerprint = set.text("utls.fingerprint")
	}
	if p != node.Hysteria && p != node.Socks && node.ValidFingerprint(fingerprint) {
		client.Fingerprint = fingerprint
	}
	switch {
	case mode == 2:
		s.convertReality()
		return
	case mode == 0 && (p == node.VMess || p == node.VLess || p == node.Socks):
		c.TLSType, client.Fingerprint = node.TLSNone, ""
		return
	case p != node.Hysteria:
		c.TLSType = node.TLS
	}
	// 没有填写域名时，客户端依次使用 Host 与连接地址
	host := client.Host
	if c.XHTTPSettings != nil {
		host = c.XHTTPSettings.Host
	}
	client.SNI = cmp.Or(set.text("tls_settings.server_name", "tlsSettings.serverName", "tls.server_name", "server_name"), host, s.input.Host)
	client.AllowInsecure = set.flag("tls_settings.allow_insecure", "tlsSettings.allowInsecure", "tls.allow_insecure", "allow_insecure", "insecure")

	key := set.text("tls_settings.ech.key", "tls.ech.key", "tls_settings.ech_key")
	s.ech = set.flag("tls_settings.ech.enabled", "tls.ech.enabled") || set.text("tls_settings.ech") != ""
	if !s.ech || p == node.Socks {
		return
	}
	c.ECHKey = key
	if list, err := c.ECHConfigList(); err != nil || list == nil {
		c.ECHKey = ""
		if s.parent.id == 0 {
			report.note("ECH 密钥不在旧面板中或格式不同的节点，已关闭 ECH", s.label())
		}
	}
}

func (s *importedServer) convertReality() {
	set, c := s.settings, &s.input.Config
	c.TLSType = node.TLSReality
	c.ServerNames = set.list("reality_settings.server_name", "tls_settings.server_names", "tls_settings.server_name")
	c.Dest = set.text("reality_settings.dest", "tls_settings.dest")
	if c.Dest == "" && len(c.ServerNames) > 0 {
		c.Dest = c.ServerNames[0]
	}
	if _, _, err := net.SplitHostPort(c.Dest); err != nil {
		c.Dest = net.JoinHostPort(c.Dest, cmp.Or(set.text("reality_settings.server_port", "tls_settings.server_port"), "443"))
	}
	c.PrivateKey = strings.NewReplacer("+", "-", "/", "_", "=", "").Replace(set.text("reality_settings.private_key", "tls_settings.private_key"))
	for _, id := range set.list("reality_settings.short_id", "tls_settings.short_ids", "tls_settings.short_id") {
		c.ShortIDs = append(c.ShortIDs, strings.ToLower(id))
	}
	if s.input.Client.Fingerprint == node.FingerprintNone {
		s.input.Client.Fingerprint = ""
	}
}

func (s *importedServer) convertVLess() {
	set, c := s.settings, &s.input.Config
	join := func(parts ...string) string {
		return strings.Join(slices.DeleteFunc(parts, func(part string) bool { return part == "" }), ".")
	}
	if set.flag("encryption.enabled") {
		c.Decryption, s.input.Client.Encryption = set.text("encryption.decryption"), set.text("encryption.encryption")
	} else if method := set.text("encryption"); method != "" && method != "none" {
		option := func(name string) string { return set.text("encryption_settings." + name) }
		mode := cmp.Or(option("mode"), "native")
		c.Decryption = join(method, mode, cmp.Or(option("ticket"), "600s"), option("server_padding"), option("private_key"))
		// 没有保存公钥时留空，由私钥推导
		if public := option("password"); public != "" {
			s.input.Client.Encryption = join(method, mode, cmp.Or(option("rtt"), "1rtt"), option("client_padding"), public)
		}
	}
	// 旧面板切换传输方式后可能留下不再生效的流控
	direct := c.StreamType == node.StreamTCP && c.TLSType != node.TLSNone
	if set.text("flow") == node.FlowVision && (direct || c.Decryption != "") {
		c.Flow = node.FlowVision
	}
}

func (s *importedServer) convertShadowsocks() error {
	set, c := s.settings, &s.input.Config
	if network := set.text("network"); network != "" && network != "tcp" {
		return importRejection("Shadowsocks 不支持 " + network + " 传输")
	}
	c.Cipher = set.text("cipher")
	mode, host, path := set.text("obfs"), set.text("obfs_settings.host"), set.text("obfs_settings.path")
	switch plugin := set.text("plugin"); plugin {
	case "":
	case "obfs", "obfs-local", "simple-obfs":
		options := map[string]string{}
		for option := range strings.SplitSeq(set.text("plugin_opts"), ";") {
			name, value, _ := strings.Cut(option, "=")
			options[strings.TrimSpace(name)] = strings.TrimSpace(value)
		}
		mode = cmp.Or(options["obfs"], options["mode"], "http")
		host, path = cmp.Or(options["obfs-host"], options["host"]), cmp.Or(options["obfs-uri"], options["path"])
	default:
		return importRejection("soga 不支持 Shadowsocks 插件 " + plugin)
	}
	switch mode {
	// 部分 Xboard 节点用 0 表示没有混淆
	case "", "0", "none", "plain":
		c.Obfs = node.ObfsPlain
		return nil
	case "http":
		c.Obfs, c.Path = node.ObfsHTTP, path
	case "tls":
		c.Obfs = node.ObfsTLS
	default:
		return importRejection("soga 不支持 Shadowsocks 混淆 " + mode)
	}
	// 旧面板没有填写时，下发给客户端的也是这个域名
	c.Host = cmp.Or(host, "www.bing.com")
	return nil
}

func (s *importedServer) convertHysteria() {
	set, c, client := s.settings, &s.input.Config, &s.input.Client
	c.Obfs = node.ObfsPlain
	if set.flag("obfs.open", "is_obfs") {
		c.Obfs = cmp.Or(set.text("obfs.type"), node.ObfsSalamander)
	} else if mode := set.text("obfs"); mode != "" {
		c.Obfs = mode
	}
	if c.Obfs != node.ObfsPlain {
		c.ObfsPassword = set.text("obfs.password", "obfs_password")
	}
	c.UpMbps, c.DownMbps = set.number("bandwidth.up", "up_mbps"), set.number("bandwidth.down", "down_mbps")
	// Xboard 把同样的数值下发给客户端，v2board 则对调，即客户端的上行是节点的下行
	client.UpMbps, client.DownMbps = c.UpMbps, c.DownMbps
	if _, ok := set["bandwidth"]; !ok {
		client.UpMbps, client.DownMbps = c.DownMbps, c.UpMbps
	}
	if hop := set.number("hop_interval"); client.Ports != "" && hop >= 5 && hop <= 3600 {
		client.HopInterval = hop
	}
}
