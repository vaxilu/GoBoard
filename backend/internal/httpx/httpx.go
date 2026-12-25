// Package httpx 定义用户端和管理端统一的响应格式：成功为 {"data": ...}，失败为 {"error": {"code", "message"}}。
package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
)

const maxBodyBytes = 1 << 20

// Error 是可以直接返回给客户端的错误，其他类型的错误一律按 500 处理，细节只进日志。
type Error struct {
	Status int
	Code   string
	// 中文原文或格式串，同时是翻译的键
	format string
	args   []any
}

// New 创建错误，message 必须是字面量，译文写在 locales 下。
func New(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, format: message}
}

func (e *Error) Error() string { return e.Code + ": " + e.message(sourceLanguage) }

// Message 返回中文说明，用于接口响应以外的地方。
func (e *Error) Message() string { return e.message(sourceLanguage) }

// Text 返回 err 的中文说明，不含错误码，用于命令行和周期任务。
func Text(err error) string {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Message()
	}
	return err.Error()
}

func (e *Error) message(lang string) string { return locales.format(lang, e.format, e.args) }

var (
	ErrBadRequest         = New(http.StatusBadRequest, "bad_request", "请求格式不正确")
	ErrUnauthorized       = New(http.StatusUnauthorized, "unauthorized", "请先登录")
	ErrInvalidCredentials = New(http.StatusUnauthorized, "invalid_credentials", "邮箱或密码错误")
	ErrAccountBanned      = New(http.StatusForbidden, "account_banned", "账号已被封禁")
	ErrRegistrationClosed = New(http.StatusForbidden, "registration_closed", "暂未开放注册")
	ErrNotFound           = New(http.StatusNotFound, "not_found", "内容不存在")
	ErrRateLimited        = New(http.StatusTooManyRequests, "rate_limited", "尝试过于频繁，请稍后再试")
	ErrBusy               = New(http.StatusServiceUnavailable, "busy", "系统繁忙，请稍后再试")
	ErrInternal           = New(http.StatusInternalServerError, "internal", "服务器内部错误")
)

// RateLimited 告知还要等待多久，不足一分钟按一分钟计。
func RateLimited(wait time.Duration) *Error {
	minutes := int64((wait + time.Minute - 1) / time.Minute)
	if minutes <= 1 {
		return New(http.StatusTooManyRequests, "rate_limited", "尝试过于频繁，请 1 分钟后再试")
	}
	e := New(http.StatusTooManyRequests, "rate_limited", "尝试过于频繁，请 %d 分钟后再试")
	e.args = []any{minutes}
	return e
}

func Invalid(message string) *Error {
	return New(http.StatusBadRequest, "invalid_input", message)
}

// Invalidf 的动态内容放在 args 里，不要拼进 format，否则无法翻译。
func Invalidf(format string, args ...any) *Error {
	return &Error{http.StatusBadRequest, "invalid_input", format, args}
}

func Conflict(message string) *Error {
	return New(http.StatusConflict, "conflict", message)
}

func Conflictf(format string, args ...any) *Error {
	return &Error{http.StatusConflict, "conflict", format, args}
}

// Handler 返回响应数据或错误，由 Gin 方法统一编码。返回 File 时作为附件下载。
type Handler func(c *gin.Context) (any, error)

// File 是边生成边发送的附件。Write 在响应头发出后执行，出错时断开连接，使客户端得到失败而不是残缺的文件。
type File struct {
	Name  string
	Write func(w io.Writer, translate Translate) error
}

// Translate 把文字翻译成请求的语言。
type Translate func(Term) string

// Translator 返回把文字翻译成 c 所用语言的函数，用于响应数据中的文字。
func Translator(c *gin.Context) Translate {
	lang := locales.match(c.GetHeader("Accept-Language"))
	return func(t Term) string { return locales.text(lang, string(t)) }
}

func (f File) send(c *gin.Context) {
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.Name}))
	err := f.Write(c.Writer, Translator(c))
	if err != nil {
		slog.WarnContext(c.Request.Context(), "下载中断", "route", c.FullPath(), "err", err)
		panic(http.ErrAbortHandler)
	}
}

// AllowSlow 把本次请求的读写时限延长到 d 之后，用于超过服务器默认时限的请求。
func AllowSlow(c *gin.Context, d time.Duration) {
	conn := http.NewResponseController(c.Writer)
	// 测试用的 ResponseRecorder 不支持设置时限
	_ = conn.SetReadDeadline(time.Now().Add(d))
	_ = conn.SetWriteDeadline(time.Now().Add(d))
}

func (h Handler) Gin(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	data, err := h(c)
	if err != nil {
		Abort(c, err)
		return
	}
	if file, ok := data.(File); ok {
		file.send(c)
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": data})
}

// Abort 终止请求并返回错误。
func Abort(c *gin.Context, err error) {
	var e *Error
	if !errors.As(err, &e) {
		ctx := c.Request.Context()
		// 客户端离开页面会取消请求，不是故障；请求未断开时出现的取消仍要记录
		if ctx.Err() == nil || !errors.Is(err, context.Canceled) {
			slog.ErrorContext(ctx, "请求处理失败", "method", c.Request.Method, "route", c.FullPath(), "err", err)
		}
		e = ErrInternal
	}
	message := e.message(locales.match(c.GetHeader("Accept-Language")))
	c.AbortWithStatusJSON(e.Status, gin.H{"error": gin.H{"code": e.Code, "message": message}})
}

// ReadBody 把请求体读入内存，之后的处理不再等待客户端。超过上限、超时或没有发完时返回 ErrBadRequest。
func ReadBody(c *gin.Context) error {
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes))
	if err != nil {
		return ErrBadRequest
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(body))
	// 分块传输时该值为 -1，处理函数用它判断有没有请求体
	c.Request.ContentLength = int64(len(body))
	return nil
}

// Bind 解析 JSON 请求体，拒绝未定义的字段和多余内容。
func Bind[T any](c *gin.Context) (T, error) {
	var v T
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		// 类型自身的 UnmarshalJSON 可以给出具体的原因
		if e, ok := errors.AsType[*Error](err); ok {
			return v, e
		}
		return v, ErrBadRequest
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return v, ErrBadRequest
	}
	return v, nil
}

// ID 读取路径中的 :id。
func ID(c *gin.Context) (int64, error) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, ErrNotFound
	}
	return id, nil
}

// After 读取查询参数 after：只返回 ID 比它大的记录，默认为 0，即全部。
func After(c *gin.Context) (int64, error) {
	after, err := strconv.ParseInt(c.DefaultQuery("after", "0"), 10, 64)
	if err != nil || after < 0 {
		return 0, ErrBadRequest
	}
	return after, nil
}

// Page 是分页参数。
type Page struct {
	Limit, Offset int32
}

// maxPage 限制翻页深度，避免 OFFSET 过大拖慢数据库。
const maxPage = 10_000

func NewPage(c *gin.Context) (Page, error) {
	page, err1 := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, err2 := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if err1 != nil || err2 != nil || page < 1 || page > maxPage || size < 1 || size > 100 {
		return Page{}, Invalid("分页参数不正确")
	}
	return Page{Limit: int32(size), Offset: int32((page - 1) * size)}, nil
}

// List 是分页结果。
type List[T any] struct {
	Items []T   `json:"items"`
	Total int64 `json:"total"`
}
