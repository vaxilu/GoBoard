package service

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"strings"

	"goboard/internal/httpx"
)

// SecretMask 是密钥已设置时接口返回的内容，提交它表示不修改。
const SecretMask = "********"

// Secret 是不回显的密钥。编码成 JSON 或格式化时输出遮盖值，真实值用 string(s) 取得。
type Secret string

func (s Secret) masked() string {
	if s == "" {
		return ""
	}
	return SecretMask
}

func (s Secret) String() string               { return s.masked() }
func (s Secret) GoString() string             { return s.masked() }
func (s Secret) MarshalJSON() ([]byte, error) { return json.Marshal(s.masked()) }

// UnmarshalJSON 遇到遮盖值或 null 时保留 s 现有的值，因此提交的内容要解码到现有配置上。
func (s *Secret) UnmarshalJSON(b []byte) error {
	v := SecretMask
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	if v != SecretMask {
		*s = Secret(v)
	}
	return nil
}

// destination 是一组参数中的目标主机，以及只应发往该主机的密钥。
type destination struct {
	label   httpx.Term
	host    string
	secrets []boundSecret
}

type boundSecret struct {
	label httpx.Term
	value *Secret
}

type destined interface{ destination() destination }

// decodeKeeping 执行 decode，把提交的内容解码到 v 上。整理 v 之后调用 check，更换主机时没有重新填写密钥则返回错误。
// 解码时现有的密钥先换成遮盖值，这样能区分沿用密钥和填写了相同的密钥。
func decodeKeeping(v destined, decode func() error) (check func() error, err error) {
	before := v.destination()
	old := make([]Secret, len(before.secrets))
	for i, s := range before.secrets {
		old[i], *s.value = *s.value, SecretMask
	}
	err = decode()
	var kept []httpx.Term
	for i, s := range before.secrets {
		if *s.value != SecretMask {
			continue
		}
		if *s.value = old[i]; old[i] != "" {
			kept = append(kept, s.label)
		}
	}
	return func() error { return checkHost(before.label, before.host, v.destination().host, kept) }, err
}

// checkHost 防止密钥随目标主机一起发往别处。kept 是沿用的密钥。只更换端口或路径时，对方仍由同一主机控制，可以沿用。
func checkHost(label httpx.Term, old, host string, kept []httpx.Term) error {
	if len(kept) == 0 || host == "" || strings.EqualFold(old, host) {
		return nil
	}
	return httpx.Invalidf("%s已更换，请重新填写%s", label, kept[0])
}

var revealSecrets = jsonv2.WithMarshalers(jsonv2.MarshalToFunc(func(enc *jsontext.Encoder, s Secret) error {
	return enc.WriteToken(jsontext.String(string(s)))
}))

// marshalStored 编码要存入数据库的内容，其中的密钥为真实值。
func marshalStored(v any) (json.RawMessage, error) { return jsonv2.Marshal(v, revealSecrets) }
