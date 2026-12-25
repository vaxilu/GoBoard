package subscribe

import (
	"bytes"
	"cmp"
	"embed"
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"goboard/internal/httpx"
)

// TemplateFormats 是可以由管理员编辑模板的格式。
var TemplateFormats = []Format{ClashMeta, Clash, Stash, SingBox, Surge, Surfboard}

// 模板中的变量，写作 {{name}}。nodes 只能单独作为代理组的一项
const (
	varNodes         = "nodes"
	varProxies       = "proxies"
	varSiteName      = "site_name"
	varSubscribeURL  = "subscribe_url"
	varSubscribeHost = "subscribe_host"
	varSubscribeInfo = "subscribe_info"
)

// Variables 返回该格式的模板可以使用的变量。
func (f Format) Variables() []string {
	switch f {
	case ClashMeta, Clash, Stash, SingBox:
		return []string{varNodes, varSiteName, varSubscribeHost}
	case Surge, Surfboard:
		return []string{varProxies, varNodes, varSiteName, varSubscribeHost, varSubscribeURL, varSubscribeInfo}
	case Links, Shadowrocket, QuantumultX, Loon, SIP008:
		return nil
	default:
		panic("未知订阅格式：" + string(f))
	}
}

//go:embed templates
var templateFiles embed.FS

// DefaultTemplate 返回内置模板的内容。
func (f Format) DefaultTemplate() string {
	var file string
	switch f {
	case ClashMeta:
		file = "clashmeta.yaml"
	case Clash, Stash:
		file = "clash.yaml"
	case SingBox:
		file = "singbox.json"
	case Surge:
		file = "surge.conf"
	case Surfboard:
		file = "surfboard.conf"
	case Links, Shadowrocket, QuantumultX, Loon, SIP008:
		panic("该格式没有模板：" + string(f))
	default:
		panic("未知订阅格式：" + string(f))
	}
	b, err := templateFiles.ReadFile("templates/" + file)
	if err != nil {
		panic(err)
	}
	return string(b)
}

const maxTemplateSize = 256 << 10

// Template 是解析好的模板。解析只在启动和保存时进行，渲染时只拼接文字。
type Template struct {
	format   Format
	variants []variant
	// reserved 是分组等已经使用的名称，节点不能与之相同
	reserved []string
	// direct 是直连出站的名称，没有可用节点的分组使用它
	direct string
	// unknown 是客户端版本未知时使用的 variants 下标
	unknown int
	usable  atomic.Pointer[usability]
}

// usability 是模板对某个站点名和订阅地址的检查结果。
type usability struct {
	siteName, url string
	ok            bool
}

// variant 是用于某个版本范围的内容，before 为空表示其余全部版本。
type variant struct {
	before   string
	segments []segment
}

// segment 是一段固定文字，以及紧跟其后的节点列表或分组成员。
type segment struct {
	text  string
	nodes bool
	group *group
}

// group 是引用了节点的分组。
type group struct {
	name string
	// manual 表示由用户选择，只有这种分组显示提示
	manual bool
	items  []groupItem
	// exclude 匹配的节点不加入分组
	exclude []*regexp.Regexp
	// fallback 是没有节点匹配时使用的名称
	fallback []string
}

// groupItem 是分组的一项：固定名称、全部节点或名称匹配的节点。
type groupItem struct {
	name    string
	all     bool
	pattern *regexp.Regexp
}

var placeholder = regexp.MustCompile(`\{\{\s*([^{}]*?)\s*\}\}`)

// NewTemplate 解析并检查模板，返回的错误可以直接展示给管理员。
func (f Format) NewTemplate(content string) (*Template, error) {
	if len(content) > maxTemplateSize {
		return nil, httpx.Invalid("模板不能超过 256 KB")
	}
	if strings.ContainsRune(content, 0) {
		return nil, errNullCharacter
	}
	for _, m := range placeholder.FindAllStringSubmatch(content, -1) {
		if !slices.Contains(f.Variables(), m[1]) {
			return nil, httpx.Invalidf("该模板没有变量 {{%s}}", m[1])
		}
	}
	content = placeholder.ReplaceAllString(strings.ReplaceAll(content, "\r\n", "\n"), "{{$1}}")
	t := &Template{format: f}
	var err error
	switch f {
	case ClashMeta, Clash, Stash:
		err = t.parseClash([]byte(content))
	case SingBox:
		err = t.parseSingBox([]byte(content))
	case Surge, Surfboard:
		err = t.parseSurge(content)
	case Links, Shadowrocket, QuantumultX, Loon, SIP008:
		return nil, httpx.ErrNotFound
	default:
		panic("未知订阅格式：" + string(f))
	}
	if err != nil {
		return nil, err
	}
	return t, t.Check(`示例 "站点"`, "https://www.example.com/s/0")
}

// Usable 判断代入站点名和订阅地址后能否得到正确的配置。检查较慢，两者又极少变化，因此只记住最近一次的结果。
func (t *Template) Usable(siteName, url string) bool {
	last := t.usable.Load()
	if last == nil || last.siteName != siteName || last.url != url {
		err := t.Check(siteName, url)
		if err != nil {
			slog.Error("订阅模板不能用于当前站点名称或网址，已改用内置模板", "format", t.format, "err", err)
		}
		last = &usability{siteName, url, err == nil}
		t.usable.Store(last)
	}
	return last.ok
}

const maxSiteNameTries = 100

// names 返回站点名在该格式中的写法，以及代入后的保留名称。站点名使名称重复时加上序号。
func (t *Template) names(siteName string) (site string, reserved []string) {
	switch site = printable(siteName); t.format {
	case ClashMeta, Clash, Stash:
		// 规则以逗号分隔
		site = strings.Join(strings.Fields(strings.ReplaceAll(site, ",", " ")), " ")
	case Surge, Surfboard:
		site = lineName(site)
	case SingBox:
	case Links, Shadowrocket, QuantumultX, Loon, SIP008:
		panic("该格式没有模板：" + string(t.format))
	default:
		panic("未知订阅格式：" + string(t.format))
	}
	site = cmp.Or(site, "站点")
	base := site
	for i := 2; ; i++ {
		reserved = make([]string, len(t.reserved))
		for j, name := range t.reserved {
			reserved[j] = strings.ReplaceAll(name, "{{"+varSiteName+"}}", site)
		}
		// 名称都由站点名组成时可能始终重复，由 Check 报告
		if _, ok := repeated(reserved); !ok || i > maxSiteNameTries {
			return site, reserved
		}
		site = base + " " + strconv.Itoa(i)
	}
}

// 渲染时插入内容的位置。标记含有空字符，模板中不会出现
const (
	markNodes = "\x00nodes"
	markGroup = "\x00group:"
)

var (
	jsonMark = regexp.MustCompile(`"\\u0000(nodes|group:[0-9]+)"`)
	textMark = regexp.MustCompile("\x00(nodes|group:[0-9]+)\x00")
)

// cut 在标记处把文字切成段。
func cut(text string, mark *regexp.Regexp, groups []*group) []segment {
	var out []segment
	start := 0
	for _, m := range mark.FindAllStringSubmatchIndex(text, -1) {
		s, kind := segment{text: text[start:m[0]]}, text[m[2]:m[3]]
		if index, ok := strings.CutPrefix(kind, "group:"); ok {
			i, _ := strconv.Atoi(index)
			s.group = groups[i]
		} else {
			s.nodes = true
		}
		out, start = append(out, s), m[1]
	}
	return append(out, segment{text: text[start:]})
}

const fallbackPrefix = "else:"

// newGroup 解析分组的成员：{{nodes}}、名称、/正则/、排除节点的 !/正则/，以及没有节点匹配时使用的 else:名称。
func newGroup(name string, manual bool, members []string) (*group, error) {
	g := &group{name: name, manual: manual}
	for _, s := range members {
		if name, ok := strings.CutPrefix(s, fallbackPrefix); ok {
			if name = strings.TrimSpace(name); name == "" {
				return nil, httpx.Invalid("else: 后面需要填写代理或代理组的名称")
			}
			g.fallback = append(g.fallback, name)
			continue
		}
		if rest, ok := strings.CutPrefix(s, "!"); ok {
			pattern, err := parsePattern(rest)
			if err != nil {
				return nil, err
			}
			if pattern != nil {
				g.exclude = append(g.exclude, pattern)
				continue
			}
		}
		if s != "{{"+varNodes+"}}" && strings.Contains(s, "{{"+varNodes+"}}") {
			return nil, httpx.Invalid("{{nodes}} 只能单独作为代理组的一项")
		}
		pattern, err := parsePattern(s)
		if err != nil {
			return nil, err
		}
		item := groupItem{all: s == "{{"+varNodes+"}}", pattern: pattern}
		if !item.dynamic() {
			item.name = s
		}
		g.items = append(g.items, item)
	}
	// 只有排除项时，从全部节点中排除
	if len(g.exclude) > 0 && !g.dynamic() {
		g.items = append(g.items, groupItem{all: true})
	}
	if len(g.fallback) > 0 && !g.dynamic() {
		return nil, httpx.Invalid("else: 需要和 {{nodes}} 或正则一起使用")
	}
	return g, nil
}

// parsePattern 解析以斜线包住的正则，它匹配节点名称，末尾的 i 表示不区分大小写。不是正则时返回 nil。
func parsePattern(s string) (*regexp.Regexp, error) {
	end := strings.LastIndexByte(s, '/')
	if len(s) < 3 || s[0] != '/' || end == 0 {
		return nil, nil
	}
	expression, flags := s[1:end], s[end+1:]
	if flags != "" && flags != "i" || expression == "" {
		return nil, httpx.Invalidf("正则表达式不正确：%s", s)
	}
	if flags == "i" {
		expression = "(?i)" + expression
	}
	pattern, err := regexp.Compile(expression)
	if err != nil && lookaround.MatchString(expression) {
		return nil, httpx.Invalidf("正则不支持 (?!…) 等写法，排除节点请使用 !/…/：%s", s)
	}
	if err != nil {
		return nil, httpx.Invalidf("正则表达式不正确：%s", s)
	}
	return pattern, nil
}

var lookaround = regexp.MustCompile(`\(\?<?[!=]`)

func (i groupItem) dynamic() bool { return i.all || i.pattern != nil }

func (g *group) dynamic() bool { return slices.ContainsFunc(g.items, groupItem.dynamic) }

func (g *group) excludes(name string) bool {
	return slices.ContainsFunc(g.exclude, func(p *regexp.Regexp) bool { return p.MatchString(name) })
}

// member 是可以加入分组的条目。
type member struct {
	name string
	note bool
}

func members[T any](entries []entry[T]) []member {
	out := make([]member, len(entries))
	for i, e := range entries {
		out[i] = member{e.name, e.note}
	}
	return out
}

// expand 返回分组的成员。没有匹配到节点时使用 else: 指定的项；没有指定且分组为空时，依次使用未被排除的节点、全部节点、直连，
// 因为各客户端都不允许分组为空。fill 代入固定名称中的变量。
func (g *group) expand(list []member, direct string, fill func(string) string) []string {
	var out []string
	add := func(item groupItem, exclude bool) (matched bool) {
		for _, m := range list {
			if m.note && (!g.manual || !item.all) || item.pattern != nil && !item.pattern.MatchString(m.name) ||
				exclude && !m.note && g.excludes(m.name) {
				continue
			}
			out = append(out, m.name)
			matched = matched || !m.note
		}
		return matched
	}
	dynamic, matched := 0, false
	for _, item := range g.items {
		if !item.dynamic() {
			out = append(out, fill(item.name))
			continue
		}
		dynamic++
		matched = add(item, true) || matched
	}
	if !matched {
		for _, name := range g.fallback {
			out = append(out, fill(name))
		}
	}
	if len(out) == 0 {
		add(groupItem{all: true}, true)
	}
	if len(out) == 0 {
		add(groupItem{all: true}, false)
	}
	if len(out) == 0 {
		return []string{fill(direct)}
	}
	if dynamic > 1 || len(g.fallback) > 0 {
		seen := nameSet{}
		out = slices.DeleteFunc(out, func(name string) bool {
			repeated := seen[name]
			seen[name] = true
			return repeated
		})
	}
	return out
}

// render 用节点填充模板。nodes 是写好的节点列表，encode 编码分组的成员，escape 编码变量的值。
func (t *Template) render(r *Request, nodes string, list []member, encode func([]string) string, escape func(string) string) []byte {
	v := t.variants[t.unknown]
	if version := r.Client.version; version != nil {
		v = t.variants[slices.IndexFunc(t.variants, func(v variant) bool { return v.before == "" || version.before(v.before) })]
	}
	site, _ := t.names(r.SiteName)
	vars := strings.NewReplacer(
		"{{"+varSiteName+"}}", escape(site),
		"{{"+varSubscribeHost+"}}", escape(r.host()),
		"{{"+varSubscribeURL+"}}", r.URL,
		"{{"+varSubscribeInfo+"}}", r.panel(site),
	)
	names := strings.NewReplacer("{{"+varSiteName+"}}", site, "{{"+varSubscribeHost+"}}", r.host())
	var b bytes.Buffer
	for _, s := range v.segments {
		text := s.text
		if r.URL == "" {
			text = subscribeURLLine.ReplaceAllString(text, "")
		}
		_, _ = vars.WriteString(&b, text)
		if s.nodes {
			b.WriteString(nodes)
		}
		if s.group != nil {
			b.WriteString(encode(s.group.expand(list, t.direct, names.Replace)))
		}
	}
	return b.Bytes()
}

var subscribeURLLine = regexp.MustCompile(`(?m)^.*\{\{subscribe_url\}\}.*\n?`)

// encodeJSON 不转义 HTML 字符，使管理员看到的内容与填写的一致。
func encodeJSON(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic(fmt.Sprintf("无法编码为 JSON：%v", err))
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// escapeJSON 返回可以放进 JSON 字符串内部的内容。
func escapeJSON(s string) string {
	b := encodeJSON(s)
	return b[1 : len(b)-1]
}

func encodeNames(names []string) string { return encodeJSON(names) }

// references 是可以被引用的名称。
type references map[string]bool

func newReferences(lists ...[]string) references {
	out := references{}
	for _, list := range lists {
		for _, name := range list {
			out[name] = true
		}
	}
	return out
}

func (r references) check(name string) error {
	if !r[name] {
		return httpx.Invalidf("模板引用了不存在的代理或代理组：%s", name)
	}
	return nil
}

// maxDynamicItems 限制 {{nodes}} 与正则的总数：每一项都会展开成大量节点。
const maxDynamicItems = 1000

// checkGroups 检查各分组引用的名称存在、没有循环，且引入节点的项不过多。
func (r references) checkGroups(groups []*group) error {
	next, dynamic := map[string][]string{}, 0
	for _, g := range groups {
		dynamic += len(g.exclude)
		for _, name := range g.fallback {
			if err := r.check(name); err != nil {
				return err
			}
			next[g.name] = append(next[g.name], name)
		}
		for _, item := range g.items {
			if item.dynamic() {
				dynamic++
				continue
			}
			if err := r.check(item.name); err != nil {
				return err
			}
			next[g.name] = append(next[g.name], item.name)
		}
	}
	if dynamic > maxDynamicItems {
		return httpx.Invalidf("{{nodes}} 与正则最多使用 %d 次", maxDynamicItems)
	}
	done, path := nameSet{}, nameSet{}
	var visit func(string) error
	visit = func(name string) error {
		if path[name] {
			return httpx.Invalidf("代理组之间存在循环引用：%s", name)
		}
		if done[name] {
			return nil
		}
		done[name], path[name] = true, true
		for _, member := range next[name] {
			if err := visit(member); err != nil {
				return err
			}
		}
		delete(path, name)
		return nil
	}
	for _, g := range groups {
		if err := visit(g.name); err != nil {
			return err
		}
	}
	return nil
}

// repeated 返回第一个重复的名称。
func repeated(names []string) (string, bool) {
	seen := nameSet{}
	for _, name := range names {
		if seen[name] {
			return name, true
		}
		seen[name] = true
	}
	return "", false
}

var (
	errNullCharacter = httpx.Invalid("模板不能包含空字符")
	errRuleSet       = func(name string) error { return httpx.Invalidf("模板引用了不存在的规则集：%s", name) }
	errNoNodes       = httpx.Invalid("至少有一个代理组需要包含 {{nodes}}")
	errNoGroups      = httpx.Invalid("模板没有代理组")
	errUnnamedGroup  = httpx.Invalid("代理组需要填写名称和类型")
	errGroupMembers  = httpx.Invalid("代理组的成员应为名称列表")
	errRepeatedGroup = func(name string) error { return httpx.Invalidf("模板中有重复的名称：%s", name) }
)
