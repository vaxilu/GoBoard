package httpx

import (
	"embed"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/gin-gonic/gin"
	"golang.org/x/text/language"
)

//go:embed locales/*.json
var localeFiles embed.FS

const (
	sourceLanguage   = "zh-CN"
	fallbackLanguage = "en-US"
)

// languages 是支持的语言，第一个是无法匹配时使用的语言。
var languages = []string{sourceLanguage, "zh-TW", fallbackLanguage, "ja-JP", "ko-KR", "vi-VN", "ru-RU", "fa-IR"}

// SupportedLanguage 判断是否为支持的语言，名称区分大小写。
func SupportedLanguage(name string) bool { return slices.Contains(languages, name) }

type localeSet struct {
	matcher language.Matcher
	// 语言 → 中文原文或格式串 → 译文
	messages map[string]map[string]string
}

var locales = loadLocales()

func loadLocales() *localeSet {
	tags := make([]language.Tag, len(languages))
	messages := make(map[string]map[string]string, len(languages))
	for i, name := range languages {
		tags[i] = language.MustParse(name)
		b, err := localeFiles.ReadFile("locales/" + name + ".json")
		if err != nil {
			continue
		}
		var m map[string]string
		if err := json.Unmarshal(b, &m); err != nil {
			panic(fmt.Sprintf("语言文件 %s 格式不正确：%v", name, err))
		}
		messages[name] = m
	}
	return &localeSet{matcher: language.NewMatcher(tags), messages: messages}
}

// match 按 Accept-Language 选择语言。
func (l *localeSet) match(acceptLanguage string) string {
	_, i := language.MatchStrings(l.matcher, acceptLanguage)
	return languages[i]
}

// text 依次尝试目标语言、英文和中文原文。
func (l *localeSet) text(lang, source string) string {
	if lang == sourceLanguage {
		return source
	}
	if s, ok := l.messages[lang][source]; ok {
		return s
	}
	if s, ok := l.messages[fallbackLanguage][source]; ok {
		return s
	}
	return source
}

// Language 是用户的语言，用于翻译写入数据库的文字。
type Language string

// RequestLanguage 返回请求的语言。
func RequestLanguage(c *gin.Context) Language {
	return Language(locales.match(c.GetHeader("Accept-Language")))
}

// Text 翻译 format 并填入参数，format 必须是字面量。
func (l Language) Text(format string, args ...any) string {
	return locales.format(string(l), format, args)
}

// Term 是错误信息中需要一并翻译的参数，如字段名。
type Term string

func (l *localeSet) format(lang, format string, args []any) string {
	if len(args) == 0 {
		return l.text(lang, format)
	}
	translated := make([]any, len(args))
	for i, arg := range args {
		if term, ok := arg.(Term); ok {
			arg = l.text(lang, string(term))
		}
		translated[i] = arg
	}
	return fmt.Sprintf(l.text(lang, format), translated...)
}
