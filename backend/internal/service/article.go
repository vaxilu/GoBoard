package service

import (
	"encoding/base64"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"goboard/internal/httpx"
)

const (
	maxTitle = 120
	maxBody  = 256 << 10
	// 判断是否在网址中时最多向前查看的长度
	maxURL = 2048
)

// normalizeArticle 整理并校验公告和知识库共有的标题与正文。
func normalizeArticle(title, body *string) error {
	if err := requireText("标题", title, maxTitle); err != nil {
		return err
	}
	if strings.TrimSpace(*body) == "" {
		return httpx.Invalidf("%s不能为空", httpx.Term("内容"))
	}
	if len(*body) > maxBody {
		return httpx.Invalidf("内容不能超过 %d KB", maxBody>>10)
	}
	return nil
}

func requireText(label httpx.Term, s *string, maxLength int) error {
	if err := normalizeText(label, s, maxLength); err != nil {
		return err
	}
	if *s == "" {
		return httpx.Invalidf("%s不能为空", label)
	}
	return nil
}

// articleBody 是知识库正文，可以包含变量和受限段落：
//
//	{{subscribeUrl}}
//	<!--access start-->只有订阅有效的用户能看到<!--access end-->
type articleBody string

// RestrictedMark 是受限段落对无权用户的占位内容，由前端换成提示文字。
const RestrictedMark = "<!--access denied-->"

const (
	accessStart = `<!--\s*access\s+start\s*-->`
	accessEnd   = `<!--\s*access\s+end\s*-->`
)

var (
	accessMarkPattern = regexp.MustCompile(`(?i)` + accessStart + `|` + accessEnd)
	// 缺少结束标记时一直限制到文末
	restrictedPattern = regexp.MustCompile(`(?is)` + accessStart + `.*?(?:` + accessEnd + `|\z)`)
	// 疑似受限标记：注释开头之后，隔着任意空白或符号出现 access。用于规范化后的正文
	accessLikePattern = regexp.MustCompile(`(?i)<[^\p{L}\p{N}<>]*![^\p{L}\p{N}<>]*access`)
	variablePattern   = regexp.MustCompile(`\{\{\s*(siteName|subscribeUrl|urlEncodeSubscribeUrl|safeBase64SubscribeUrl)\s*\}\}`)
	// Markdown 的围栏代码块与行内代码
	codePattern = regexp.MustCompile("(?ms)^[ \t]*```.*?(?:^[ \t]*```|\\z)|^[ \t]*~~~.*?(?:^[ \t]*~~~|\\z)|`[^`\n]+`")
)

// validate 要求受限标记成对且不嵌套。写错的标记不会生效，本应受限的内容会公开，因此疑似标记的数量必须与
// 有效标记相同；比较前统一全角字符并去掉不可见字符，使看起来像标记的写法都能被发现。
func (b articleBody) validate() error {
	visible := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, norm.NFKC.String(string(b)))
	marks := accessMarkPattern.FindAllString(string(b), -1)
	valid := len(marks)%2 == 0 && len(marks) == len(accessLikePattern.FindAllStringIndex(visible, -1))
	for i, mark := range marks {
		isStart := strings.Contains(strings.ToLower(mark), "start")
		valid = valid && isStart == (i%2 == 0)
	}
	if !valid {
		return httpx.Invalid("受限内容的标记不正确，开始和结束标记必须成对出现，且不能嵌套")
	}
	return nil
}

// public 返回去掉受限段落的正文，mark 写在每个段落原来的位置。
func (b articleBody) public(mark string) articleBody {
	return articleBody(restrictedPattern.ReplaceAllLiteralString(string(b), mark))
}

// needsSubscribeURL 判断是否使用了订阅地址变量。
func (b articleBody) needsSubscribeURL() bool {
	for _, m := range variablePattern.FindAllStringSubmatch(string(b), -1) {
		if m[1] != "siteName" {
			return true
		}
	}
	return false
}

// render 返回用户能看到的正文。替换值不会再次被当作变量处理。
func (b articleBody) render(siteName, subscribeURL string, subscribed bool) string {
	if !subscribed {
		b = b.public(RestrictedMark)
	}
	body := string(b)
	if subscribed {
		body = accessMarkPattern.ReplaceAllLiteralString(body, "")
	}
	codes := codePattern.FindAllStringIndex(body, -1)
	var out strings.Builder
	end := 0
	for _, m := range variablePattern.FindAllStringSubmatchIndex(body, -1) {
		for len(codes) > 0 && codes[0][1] <= m[0] {
			codes = codes[1:]
		}
		out.WriteString(body[end:m[0]])
		switch name := body[m[2]:m[3]]; name {
		case "siteName":
			switch {
			case insideURL(body[:m[0]]):
				out.WriteString(escapeURL(siteName))
			case len(codes) > 0 && codes[0][0] < m[0]:
				out.WriteString(siteName)
			default:
				out.WriteString(escapeMarkup(siteName))
			}
		case "subscribeUrl":
			out.WriteString(subscribeURL)
		case "urlEncodeSubscribeUrl":
			out.WriteString(escapeURL(subscribeURL))
		case "safeBase64SubscribeUrl":
			out.WriteString(base64.RawURLEncoding.EncodeToString([]byte(subscribeURL)))
		default:
			panic("未知的正文变量：" + name)
		}
		end = m[1]
	}
	out.WriteString(body[end:])
	return out.String()
}

// insideURL 判断紧接在 before 之后的内容是否属于一个网址，例如 clash://install-config?name=。
func insideURL(before string) bool {
	before = before[max(0, len(before)-maxURL):]
	start := strings.LastIndexFunc(before, func(r rune) bool {
		return r <= ' ' || r > '~' || strings.ContainsRune("\"'`()<>", r)
	})
	return strings.Contains(before[start+1:], "://")
}

// escapeURL 把空格编码为 %20：客户端的导入链接大多不把 + 当作空格。
func escapeURL(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "+", "%20") }

// escapeMarkup 用字符引用表示有特殊含义的符号，在 Markdown 正文和 HTML 中都按原样显示。Markdown 代码不解析字符引用，不能使用。
func escapeMarkup(s string) string {
	var out strings.Builder
	for _, r := range s {
		if strings.ContainsRune("\\`*_{}[]<>()#+!|~&\"'$", r) {
			out.WriteString("&#" + strconv.Itoa(int(r)) + ";")
		} else {
			out.WriteRune(r)
		}
	}
	return out.String()
}
