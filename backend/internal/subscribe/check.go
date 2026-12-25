package subscribe

import (
	"errors"
	"math"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/lexer"
	"github.com/goccy/go-yaml/parser"
	"github.com/goccy/go-yaml/token"

	"goboard/internal/httpx"
)

// 模板的嵌套与大小上限。YAML 解析器的内存随嵌套深度平方增长，因此在解析前先按记号限制；靠缩进的嵌套受模板大小限制，不会太深
const (
	maxDepth       = 32
	maxYAMLSize    = 1 << 20
	yamlNodeWeight = 16
)

var (
	errTooDeep   = httpx.Invalid("模板的嵌套层级过多")
	errGroupType = func(kind string) error { return httpx.Invalidf("不支持的代理组类型：%s", kind) }
	errRuleType  = func(kind string) error { return httpx.Invalidf("不支持的规则类型：%s", kind) }
	errRule      = func(rule string) error { return httpx.Invalidf("规则格式不正确：%s", rule) }
	errPort      = func(key string) error { return httpx.Invalidf("%s 应为 0 到 65535 的整数", key) }
)

// checkYAML 在解析前拒绝会耗尽内存的内容：过深的嵌套，以及展开后过大的别名。
func checkYAML(content []byte) error {
	depth, line, starts := 0, 0, 0
	for _, t := range lexer.Tokenize(string(content)) {
		if t.Position.Line != line {
			line, starts = t.Position.Line, 0
		}
		switch t.Type {
		case token.SequenceStartType, token.MappingStartType:
			depth++
		case token.SequenceEndType, token.MappingEndType:
			depth--
		case token.SequenceEntryType, token.MappingKeyType, token.AnchorType, token.TagType:
			// 这几种记号可以在同一行中连续嵌套
			starts++
		}
		if depth > maxDepth || starts > maxDepth {
			return errTooDeep
		}
	}
	file, err := parser.ParseBytes(content, 0)
	if err != nil {
		return yamlError(err)
	}
	size := yamlSize{}
	for _, doc := range file.Docs {
		if _, err := size.of(doc.Body); err != nil {
			return err
		}
	}
	return nil
}

// yamlSize 记录每个锚点展开后的大小。
type yamlSize map[string]int

// of 返回节点展开全部别名后的大小，不实际展开。
func (s yamlSize) of(node ast.Node) (int, error) {
	total := yamlNodeWeight
	add := func(nodes ...ast.Node) error {
		for _, n := range nodes {
			size, err := s.of(n)
			if err != nil {
				return err
			}
			if total += size; total > maxYAMLSize {
				return httpx.Invalid("模板展开别名后的内容过多")
			}
		}
		return nil
	}
	var err error
	switch n := node.(type) {
	case nil:
	case *ast.MappingNode:
		for _, v := range n.Values {
			if err := add(v); err != nil {
				return 0, err
			}
		}
	case *ast.MappingValueNode:
		err = add(n.Key, n.Value)
	case *ast.MappingKeyNode:
		err = add(n.Value)
	case *ast.SequenceNode:
		err = add(n.Values...)
	case *ast.TagNode:
		err = add(n.Value)
	case *ast.AnchorNode:
		name := n.Name.String()
		if _, ok := s[name]; ok {
			return 0, httpx.Invalidf("模板中有重复的锚点：%s", name)
		}
		if err = add(n.Value); err == nil {
			s[name] = total
		}
	case *ast.AliasNode:
		name := n.Value.String()
		size, ok := s[name]
		if !ok {
			return 0, httpx.Invalidf("模板引用了不存在的锚点：%s", name)
		}
		total += size
	default:
		total += len(n.GetToken().Value)
	}
	return total, err
}

// inspect 拒绝嵌套过深的内容和含空字符的文字。空字符用于标出插入节点的位置，见 markNodes。
func inspect(v any, depth int) error {
	if depth > maxDepth {
		return errTooDeep
	}
	switch v := v.(type) {
	case string:
		if strings.ContainsRune(v, 0) {
			return errNullCharacter
		}
	case []any:
		for _, item := range v {
			if err := inspect(item, depth+1); err != nil {
				return err
			}
		}
	case object:
		for key, value := range v {
			if err := errors.Join(inspect(key, depth), inspect(value, depth+1)); err != nil {
				return err
			}
		}
	case yaml.MapSlice:
		for _, item := range v {
			if err := errors.Join(inspect(item.Key, depth+1), inspect(item.Value, depth+1)); err != nil {
				return err
			}
		}
	}
	return nil
}

func validPort(v any) bool {
	switch v := v.(type) {
	case uint64:
		return v <= math.MaxUint16
	case float64:
		return v >= 0 && v <= math.MaxUint16 && v == math.Trunc(v)
	default:
		return false
	}
}

// groupTypes 返回该格式的代理组类型，sing-box 中是出站类型。
func (f Format) groupTypes() []string {
	switch f {
	case ClashMeta:
		return []string{"select", "url-test", "fallback", "load-balance"}
	case Clash:
		return []string{"select", "url-test", "fallback", "load-balance", "relay"}
	case Stash:
		return []string{"select", "url-test", "fallback", "load-balance", "relay", "smart"}
	case Surge:
		return []string{"select", "url-test", "fallback", "load-balance", "smart", "subnet", "ssid"}
	case Surfboard:
		return []string{"select", "url-test", "fallback", "load-balance", "subnet"}
	case SingBox:
		return []string{
			"direct", "selector", "urltest", "socks", "http", "shadowsocks", "vmess", "trojan", "naive", "hysteria", "shadowtls",
			"vless", "tuic", "hysteria2", "anytls", "tor", "ssh",
		}
	case Links, Shadowrocket, QuantumultX, Loon, SIP008:
		panic("该格式没有模板：" + string(f))
	default:
		panic("未知订阅格式：" + string(f))
	}
}

var (
	mihomoRules = strings.Fields(`DOMAIN DOMAIN-SUFFIX DOMAIN-KEYWORD DOMAIN-REGEX DOMAIN-WILDCARD GEOSITE GEOIP SRC-GEOIP IP-ASN SRC-IP-ASN
		IP-CIDR IP-CIDR6 SRC-IP-CIDR IP-SUFFIX SRC-IP-SUFFIX SRC-PORT DST-PORT IN-PORT DSCP PROCESS-NAME PROCESS-PATH PROCESS-NAME-REGEX
		PROCESS-PATH-REGEX PROCESS-NAME-WILDCARD PROCESS-PATH-WILDCARD NETWORK UID IN-TYPE IN-USER IN-NAME REMATCH-NAME SUB-RULE AND OR NOT
		RULE-SET MATCH`)
	clashRules = strings.Fields(`DOMAIN DOMAIN-SUFFIX DOMAIN-KEYWORD GEOIP IP-CIDR IP-CIDR6 SRC-IP-CIDR SRC-PORT DST-PORT PROCESS-NAME
		PROCESS-PATH IPSET RULE-SET SCRIPT MATCH`)
	stashRules = strings.Fields(`DOMAIN DOMAIN-SUFFIX DOMAIN-KEYWORD DOMAIN-REGEX DOMAIN-WILDCARD GEOSITE GEOIP IP-ASN IP-CIDR IP-CIDR6 SRC-IP
		SRC-PORT DST-PORT PROCESS-NAME PROCESS-PATH NETWORK PROTOCOL URL-REGEX USER-AGENT AND OR NOT RULE-SET SCRIPT MATCH`)
	surgeRules = strings.Fields(`DOMAIN DOMAIN-SUFFIX DOMAIN-KEYWORD DOMAIN-SET DOMAIN-WILDCARD RULE-SET URL-REGEX USER-AGENT GEOIP IP-ASN
		IP-CIDR IP-CIDR6 AND OR NOT SUBNET PROCESS-NAME CELLULAR-CARRIER CELLULAR-RADIO HOSTNAME-TYPE PROTOCOL SCRIPT DEST-PORT DEVICE-NAME
		IN-PORT MAC-ADDRESS SRC-IP SRC-PORT FINAL`)
	surfboardRules = strings.Fields(`DOMAIN DOMAIN-SUFFIX DOMAIN-KEYWORD DOMAIN-SET DOMAIN-WILDCARD RULE-SET GEOIP IP-CIDR IP-CIDR6
		PROCESS-NAME PROTOCOL USER-AGENT SUBNET DEST-PORT IN-PORT SRC-PORT SRC-IP AND OR NOT FINAL`)
)

// ruleTypes 返回每行一条规则的格式支持的规则类型。
func (f Format) ruleTypes() []string {
	switch f {
	case ClashMeta:
		return mihomoRules
	case Clash:
		return clashRules
	case Stash:
		return stashRules
	case Surge:
		return surgeRules
	case Surfboard:
		return surfboardRules
	case SingBox, Links, Shadowrocket, QuantumultX, Loon, SIP008:
		panic("该格式没有逐行的规则：" + string(f))
	default:
		panic("未知订阅格式：" + string(f))
	}
}

var (
	// innerRule 是逻辑规则括号中的一条规则，如 AND,((DOMAIN,a.com),(DST-PORT,443)),DIRECT
	innerRule  = regexp.MustCompile(`\(\s*([^(),]+?)\s*,([^(),]*)`)
	portRanges = regexp.MustCompile(`^(?:[<>]=?)?[0-9]+(?:[-/][0-9]+)*$`)
	digits     = regexp.MustCompile(`[0-9]+`)
)

// checkCondition 检查规则的类型和匹配内容。
func (f Format) checkCondition(kind, value string) error {
	if !slices.Contains(f.ruleTypes(), kind) {
		return errRuleType(kind)
	}
	valid := true
	switch kind {
	case "IP-CIDR", "IP-CIDR6", "SRC-IP-CIDR", "IP-SUFFIX", "SRC-IP-SUFFIX":
		_, err := netip.ParsePrefix(value)
		valid = err == nil
	case "SRC-IP":
		valid = isAddress(value)
	case "SRC-PORT", "DST-PORT", "DEST-PORT", "IN-PORT":
		valid = portRanges.MatchString(value)
		for _, port := range digits.FindAllString(value, -1) {
			_, err := strconv.ParseUint(port, 10, 16)
			valid = valid && err == nil
		}
	}
	if !valid {
		return errRule(kind + "," + value)
	}
	return nil
}

// isAddress 判断是否为 IP 或 CIDR。
func isAddress(s string) bool {
	_, err := netip.ParsePrefix(s)
	if err != nil {
		_, err = netip.ParseAddr(s)
	}
	return err == nil
}

// checkRule 检查拆分好的一条规则，返回它使用的代理或代理组。final 是匹配其余全部连接的规则类型。
func (f Format) checkRule(rule string, parts []string, final string) (target string, err error) {
	kind := parts[0]
	index := 2
	switch kind {
	case final:
		index = 1
	case "AND", "OR", "NOT", "SUB-RULE":
		for _, m := range innerRule.FindAllStringSubmatch(rule, -1) {
			if err := f.checkCondition(m[1], strings.TrimSpace(m[2])); err != nil {
				return "", err
			}
		}
		// 括号中有逗号，目标是括号之后的第一项
		_, rest, ok := cutLast(rule, ")")
		if parts = strings.Split(rest, ","); !ok || len(parts) < 2 {
			return "", errRule(rule)
		}
		return strings.TrimSpace(parts[1]), f.checkCondition(kind, "")
	case "DOMAIN-REGEX", "PROCESS-NAME-REGEX", "PROCESS-PATH-REGEX":
		// 正则中可以有逗号，目标是最后一项
		index = max(2, len(parts)-1)
	}
	if !slices.Contains(f.ruleTypes(), kind) {
		return "", errRuleType(kind)
	}
	if len(parts) <= index || parts[index] == "" {
		return "", errRule(rule)
	}
	if kind == final {
		return parts[index], nil
	}
	return parts[index], f.checkCondition(kind, parts[1])
}

func cutLast(s, separator string) (before, after string, found bool) {
	if i := strings.LastIndex(s, separator); i >= 0 {
		return s[:i], s[i+len(separator):], true
	}
	return s, "", false
}

func (f Format) checkClashRule(rule string, known references, providers map[string]any, subRules map[string][]string) error {
	parts := strings.Split(rule, ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	target, err := f.checkRule(rule, parts, "MATCH")
	if err != nil {
		return err
	}
	if parts[0] == "RULE-SET" && providers[parts[1]] == nil {
		return errRuleSet(parts[1])
	}
	if parts[0] == "SUB-RULE" {
		if subRules[target] == nil {
			return errRuleSet(target)
		}
		return nil
	}
	return known.check(target)
}

func (f Format) checkSurgeRule(rule string, known references) error {
	parts := surgeFields(rule)
	if len(parts) == 0 {
		return errRule(rule)
	}
	target, err := f.checkRule(rule, parts, "FINAL")
	if err != nil {
		return err
	}
	return known.check(target)
}

// singBoxRuleKeys 是 sing-box 1.12 的路由规则、DNS 规则及其动作的字段，不含已废弃的。遇到未知字段时 sing-box 拒绝整份配置。
var singBoxRuleKeys = newReferences(strings.Fields(`action answer auth_user clash_mode client client_subnet disable_cache domain domain_keyword
	domain_regex domain_suffix extra fallback_delay inbound invert ip_accept_any ip_cidr ip_is_private ip_version method mode network
	network_is_constrained network_is_expensive network_strategy network_type no_drop ns outbound override_address override_port package_name
	port port_range process_name process_path process_path_regex protocol query_type rcode rewrite_ttl rule_set rule_set_ip_cidr_accept_empty
	rule_set_ip_cidr_match_source rules server sniffer source_ip_cidr source_ip_is_private source_port source_port_range strategy timeout
	tls_fragment tls_fragment_fallback_delay tls_record_fragment type udp_connect udp_disable_domain_unmapping udp_timeout user user_id
	wifi_bssid wifi_ssid`))

var singBoxActions = []string{"", "route", "route-options", "reject", "hijack-dns", "sniff", "resolve", "predefined"}

// checkSingBoxRule 检查路由规则或 DNS 规则，sets 是已有的规则集。
func checkSingBoxRule(rule object, sets references) error {
	for key, value := range rule {
		if !singBoxRuleKeys[key] {
			return errRuleType(key)
		}
		values, ok := value.([]any)
		if !ok {
			values = []any{value}
		}
		for _, v := range values {
			s, _ := v.(string)
			valid := true
			switch key {
			case "ip_cidr", "source_ip_cidr":
				valid = isAddress(s)
			case "port", "source_port":
				valid = validPort(v)
			case "rule_set":
				if !sets[s] {
					return errRuleSet(s)
				}
			case "action":
				valid = slices.Contains(singBoxActions, s)
			}
			if !valid {
				return errRule(key + ": " + encodeJSON(v))
			}
		}
	}
	inner, ok := objects(rule, "rules")
	if !ok {
		return errRule(encodeJSON(rule))
	}
	for _, r := range inner {
		if err := checkSingBoxRule(r, sets); err != nil {
			return err
		}
	}
	return nil
}
