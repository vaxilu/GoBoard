package service

import (
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"strconv"

	"goboard/internal/httpx"
)

// RequestID 标识管理员的一次提交，由页面在打开弹窗时生成。响应丢失后以相同的值再次提交时，不会重复执行。
type RequestID string

func (r RequestID) validate() error {
	if r == "" || len(r) > 64 || !isVisibleASCII(string(r)) {
		return httpx.Invalid("请求 ID 不正确")
	}
	return nil
}

// fingerprint 是操作人和请求内容的摘要，与请求 ID 一起保存。
func (r RequestID) fingerprint(operator int64, content any) (string, error) {
	if err := r.validate(); err != nil {
		return "", err
	}
	raw, err := marshalStored(content)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(append(strconv.AppendInt(nil, operator, 10), raw...))
	return hex.EncodeToString(sum[:]), nil
}

// suffix 返回第 i 个随机字符后缀，由请求 ID 决定，因此重复提交时与上次相同。
func (r RequestID) suffix(i int) string {
	sum := sha256.Sum256([]byte(string(r) + "|" + strconv.Itoa(i)))
	return base32.StdEncoding.EncodeToString(sum[:])[:12]
}

var errRequestReused = httpx.Conflict("该操作已经提交过，请关闭后重新操作")
