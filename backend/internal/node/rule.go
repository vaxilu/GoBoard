package node

import (
	"net/netip"
	"regexp"
	"regexp/syntax"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"goboard/internal/httpx"
)

const maxRuleLength = 512

// Unprintable 判断字符是否不能出现在名称等单行文字中：控制字符，YAML 当作换行的 U+2028、U+2029，
// 以及 YAML 解析器拒绝的 U+FFFE、U+FFFF 等非字符。
func Unprintable(r rune) bool {
	return unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp, unicode.Noncharacter_Code_Point)
}

// NormalizeRule 校验 soga 的匹配规则并返回保存的写法，格式见 soga 文档。
// 任何一条错误规则都可能让节点的整次同步失败，所以在入库前拦截。
func NormalizeRule(rule string) (string, error) {
	if rule == "" || utf8.RuneCountInString(rule) > maxRuleLength || strings.TrimSpace(rule) != rule ||
		strings.ContainsFunc(rule, unicode.IsControl) {
		return "", httpx.Invalid("规则不能为空、过长或包含首尾空格")
	}
	if validIPRule(rule) {
		return "", httpx.Invalidf("IP 规则需要加上前缀，应写成 ip:%s", rule)
	}
	kind, value, ok := strings.Cut(rule, ":")
	if !ok {
		if domain, ok := strings.CutPrefix(rule, "*."); ok {
			return "", httpx.Invalidf("匹配域名及其子域名应写成 domain:%s", domain)
		}
		return rule, nil
	}
	valid := true
	switch kind {
	case "regexp":
		if _, err := regexp.Compile(value); err != nil {
			valid = false
		} else if !portableRegexp(value) {
			return "", httpx.Invalidf("soga 不支持这种正则写法：%s", rule)
		}
	case "domain", "full":
		// soga 匹配时区分大小写，而访问的域名都是小写
		rule = kind + ":" + strings.ToLower(value)
		valid = hostnamePattern.MatchString(value)
	case "geosite", "geoip":
		valid = tokenPattern.MatchString(value)
	case "ip":
		valid = validIPRule(value)
	case "port":
		for part := range strings.SplitSeq(value, ",") {
			from, to, isRange := strings.Cut(part, "-")
			if !isRange {
				to = from
			}
			a, err1 := strconv.ParseUint(from, 10, 16)
			b, err2 := strconv.ParseUint(to, 10, 16)
			if err1 != nil || err2 != nil || a == 0 || a > b {
				return "", httpx.Invalidf("端口应在 1 到 65535 之间，范围写成 1000-2000：%s", rule)
			}
		}
	default:
		valid = false
	}
	if !valid {
		return "", httpx.Invalidf("规则格式不正确：%s", rule)
	}
	return rule, nil
}

func validIPRule(s string) bool {
	if addr, err := netip.ParseAddr(s); err == nil {
		return addr.Zone() == ""
	}
	_, err := netip.ParsePrefix(s)
	return err == nil
}

// MatchesDomain 表示规则按域名匹配，而不是按 IP 或端口。
func MatchesDomain(rule string) bool {
	kind, _, ok := strings.Cut(rule, ":")
	return !ok || !slices.Contains([]string{"ip", "geoip", "port"}, kind)
}

// regexpSyntax 是 Go（soga 2.x）与 Rust（soga 3.x）的正则库含义相同的写法。
// 不包含的有：单独的 { 、\Q、\p、八进制转义、方括号内的集合运算、修改标志后接重复次数、重复的标志、命名分组等。
var regexpSyntax = func() *regexp.Regexp {
	const (
		escaped  = `\\(?:[!-/:;=?@\[-` + "`" + `{-~afnrtv]|x[0-9A-Fa-f]{2}|x\{[0-9A-Fa-f]{1,3}\})`
		class    = `\\[dDsSwW]`
		literal  = `(?:[^\\\[\]^&~-]|` + escaped + `)`
		brackets = `\[\^?(?:-|-?(?:\[:\^?[a-z]+:\]|` + class + `|` + literal + `(?:-` + literal + `)?)+-?)\]`
		options  = `\?(?:i|i?m|i?m?s|i?m?s?U|si)`
		group    = `\((?:\?:|` + options + `:)?`
		flags    = `\(` + options + `\)`
		atom     = `(?:[^\\\[{*+?(]|` + escaped + `|` + class + `|\\[bBAz]|` + brackets + `)`
		repeat   = `(?:[*+?]|\{[0-9]+(?:,[0-9]*)?\})\??`
	)
	return regexp.MustCompile(`^(?:` + flags + `|` + group + `|` + atom + `(?:` + repeat + `)?)*$`)
}()

// Rust 的正则库限制编译后的大小，它的 \d、\s、\w 包含全部 Unicode 字符，展开后大得多。
const maxRegexpSize, maxUnicodeRegexpSize = 1000, 100

var unicodeClass = regexp.MustCompile(`\\[dDsSwW]`)

// portableRegexp 表示 soga 2.x 和 3.x 都能使用该正则，s 应当是正确的 Go 正则。
func portableRegexp(s string) bool {
	parsed, err := syntax.Parse(s, syntax.Perl)
	if err != nil || !regexpSyntax.MatchString(s) {
		return false
	}
	limit := maxRegexpSize
	if unicodeClass.MatchString(s) {
		limit = maxUnicodeRegexpSize
	}
	return regexpSize(parsed) <= limit
}

// regexpSize 是展开重复次数后的字符数。
func regexpSize(re *syntax.Regexp) int {
	size := max(len(re.Rune), 1)
	if re.Op == syntax.OpCharClass {
		size = 1
	}
	if len(re.Sub) > 0 {
		size = 0
	}
	for _, sub := range re.Sub {
		size += regexpSize(sub)
	}
	if re.Op == syntax.OpRepeat {
		size *= max(re.Min, re.Max, 1)
	}
	return size
}
