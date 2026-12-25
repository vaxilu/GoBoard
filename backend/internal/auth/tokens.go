// Package auth 签发和校验登录令牌。
package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Audience 标明令牌归属哪一端，写入 JWT 的 aud 字段，两端令牌不能互用。
type Audience string

const (
	AudienceUser  Audience = "user"
	AudienceAdmin Audience = "admin"
)

type Tokens struct {
	secret []byte
}

// Claims 中的 Version 与账号的 token_version 不一致时令牌失效，防止改密码的同时用旧密码建立会话。
type Claims struct {
	AccountID int64
	SessionID int64
	Version   int32
	ExpiresAt time.Time
}

type jwtClaims struct {
	jwt.RegisteredClaims
	SessionID int64 `json:"sid"`
	Version   int32 `json:"ver"`
}

func NewTokens(secret []byte) *Tokens {
	return &Tokens{secret: secret}
}

func (t *Tokens) Issue(aud Audience, c Claims) (string, error) {
	return jwt.NewWithClaims(jwt.SigningMethodHS256, jwtClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   strconv.FormatInt(c.AccountID, 10),
			Audience:  jwt.ClaimStrings{string(aud)},
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(c.ExpiresAt),
		},
		SessionID: c.SessionID,
		Version:   c.Version,
	}).SignedString(t.secret)
}

// Hash 计算验证码、一次性令牌等短期凭据的存储值。带密钥，数据库泄露时不能通过枚举还原验证码。
func (t *Tokens) Hash(parts ...string) []byte {
	mac := hmac.New(sha256.New, t.secret)
	mac.Write([]byte(strings.Join(parts, "\x00")))
	return mac.Sum(nil)
}

func (t *Tokens) Verify(aud Audience, token string) (Claims, error) {
	var claims jwtClaims
	_, err := jwt.ParseWithClaims(token, &claims,
		func(*jwt.Token) (any, error) { return t.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithAudience(string(aud)),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		return Claims{}, err
	}
	id, err := strconv.ParseInt(claims.Subject, 10, 64)
	return Claims{AccountID: id, SessionID: claims.SessionID, Version: claims.Version, ExpiresAt: claims.ExpiresAt.Time}, err
}
