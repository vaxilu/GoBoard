package service

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"

	"goboard/internal/httpx"
	"goboard/internal/node"
	"goboard/internal/store/db"
)

// OutboundType 是 soga 代理出口的类型。
type OutboundType string

const (
	OutboundSocks       OutboundType = "socks"
	OutboundHTTP        OutboundType = "http"
	OutboundShadowsocks OutboundType = "ss"
	OutboundTrojan      OutboundType = "trojan"
	OutboundVMess       OutboundType = "vmess"
	OutboundVLess       OutboundType = "vless"
	OutboundAnyTLS      OutboundType = "anytls"
	OutboundHysteria2   OutboundType = "hysteria2"
)

// OutboundSettings 是代理出口的参数，字段名与 soga 路由配置一致，各类型只使用其中一部分。
type OutboundSettings struct {
	Server   string `json:"server" toml:"server"`
	Port     int32  `json:"port" toml:"port"`
	Username string `json:"username,omitempty" toml:"username,omitempty"`
	Password Secret `json:"password,omitempty" toml:"password,omitempty"`
	UUID     Secret `json:"uuid,omitempty" toml:"uuid,omitempty"`
	Cipher   string `json:"cipher,omitempty" toml:"cipher,omitempty"`
	Flow     string `json:"flow,omitempty" toml:"flow,omitempty"`

	// Network 是 vmess、vless 的传输方式：tcp、ws、grpc
	Network     string `json:"network,omitempty" toml:"network,omitempty"`
	WSPath      string `json:"ws_path,omitempty" toml:"ws_path,omitempty"`
	ServiceName string `json:"service_name,omitempty" toml:"service_name,omitempty"`

	TLS              bool   `json:"tls,omitempty" toml:"tls,omitempty"`
	SNI              string `json:"sni,omitempty" toml:"sni,omitempty"`
	SkipCertVerify   bool   `json:"skip_cert_verify,omitempty" toml:"skip_cert_verify,omitempty"`
	RealityPublicKey string `json:"reality_public_key,omitempty" toml:"reality_public_key,omitempty"`
	RealityShortID   string `json:"reality_short_id,omitempty" toml:"reality_short_id,omitempty"`

	// Obfs 在设置了 ObfsParam 时为 salamander，由 normalize 填写
	Obfs string `json:"obfs,omitempty" toml:"obfs,omitempty"`
	// ObfsParam 是 hysteria2 的混淆密码，空表示不混淆
	ObfsParam Secret `json:"obfs_param,omitempty" toml:"obfs_param,omitempty"`
}

func (s *OutboundSettings) destination() destination {
	return destination{httpx.Term("服务器地址"), s.Server, []boundSecret{
		{httpx.Term("密码"), &s.Password}, {"UUID", &s.UUID}, {httpx.Term("混淆密码"), &s.ObfsParam},
	}}
}

const flowVision = "xtls-rprx-vision"

var (
	outboundCiphers = []string{"aes-128-gcm", "aes-256-gcm", "chacha20-ietf-poly1305",
		"2022-blake3-aes-128-gcm", "2022-blake3-aes-256-gcm"}
	outboundTextPattern = regexp.MustCompile(`^[\x21-\x7e]{1,256}$`)
	outboundPathPattern = regexp.MustCompile(`^/[\x21-\x7e]{0,255}$`)
	shortIDPattern      = regexp.MustCompile(`^([0-9a-f]{2}){0,8}$`)
)

// normalize 校验参数并去掉该类型不使用的字段。
func (s OutboundSettings) normalize(t OutboundType) (out OutboundSettings, err error) {
	if !node.ValidHost(s.Server) {
		return out, httpx.Invalid("服务器地址应为域名或 IP")
	}
	if s.Port < 1 || s.Port > 65535 {
		return out, httpx.Invalid("服务器端口应在 1 到 65535 之间")
	}
	out.Server, out.Port = s.Server, s.Port
	switch t {
	case OutboundSocks, OutboundHTTP:
		if s.Username == "" && s.Password == "" {
			return out, nil
		}
		out.Username, out.Password = s.Username, s.Password
		if !outboundTextPattern.MatchString(s.Username) || !outboundTextPattern.MatchString(string(s.Password)) {
			return out, httpx.Invalid("用户名和密码应同时填写或同时留空，且只能包含可见的英文字符")
		}
	case OutboundShadowsocks:
		out.Cipher = s.Cipher
		if !slices.Contains(outboundCiphers, s.Cipher) {
			return out, httpx.Invalid("加密方式不正确")
		}
		if err := out.copyPassword(s); err != nil {
			return out, err
		}
		return out, out.validateKey2022()
	case OutboundTrojan, OutboundAnyTLS:
		return out, firstError(out.copyPassword(s), out.copyTLS(s))
	case OutboundHysteria2:
		if s.ObfsParam != "" {
			out.Obfs, out.ObfsParam = "salamander", s.ObfsParam
			if len(s.ObfsParam) < 4 || !outboundTextPattern.MatchString(string(s.ObfsParam)) {
				return out, httpx.Invalid("混淆密码至少 4 个字符，且只能包含可见的英文字符")
			}
		}
		return out, firstError(out.copyPassword(s), out.copyTLS(s))
	case OutboundVMess:
		out.TLS = s.TLS
		err = firstError(out.copyUUID(s), out.copyTransport(s))
		if err == nil && s.TLS {
			err = out.copyTLS(s)
		}
		return out, err
	case OutboundVLess:
		out.TLS = s.TLS || s.RealityPublicKey != ""
		return out, firstError(out.copyUUID(s), out.copyTransport(s), out.copyVLess(s))
	default:
		return out, httpx.Invalid("出站类型不正确")
	}
	return out, nil
}

func (s *OutboundSettings) copyPassword(in OutboundSettings) error {
	s.Password = in.Password
	if !outboundTextPattern.MatchString(string(in.Password)) {
		return httpx.Invalid("密码不能为空，且只能包含可见的英文字符")
	}
	return nil
}

// validateKey2022 检查 Shadowsocks 2022 的密码：一个或多个用冒号分隔的 Base64 密钥，长度由加密方式决定。
func (s *OutboundSettings) validateKey2022() error {
	if !strings.HasPrefix(s.Cipher, "2022-") {
		return nil
	}
	size := 32
	if strings.Contains(s.Cipher, "aes-128") {
		size = 16
	}
	for part := range strings.SplitSeq(string(s.Password), ":") {
		if key, err := base64.StdEncoding.DecodeString(part); err != nil || len(key) != size {
			return httpx.Invalidf("该加密方式的密码应为 Base64 编码的 %d 字节密钥", size)
		}
	}
	return nil
}

func (s *OutboundSettings) copyUUID(in OutboundSettings) error {
	id, err := uuid.Parse(string(in.UUID))
	if err != nil {
		return httpx.Invalid("UUID 格式不正确")
	}
	s.UUID = Secret(id.String())
	return nil
}

func (s *OutboundSettings) copyTLS(in OutboundSettings) error {
	s.SNI, s.SkipCertVerify = in.SNI, in.SkipCertVerify
	if in.SNI != "" && !node.ValidHost(in.SNI) {
		return httpx.Invalid("SNI 应为域名或 IP")
	}
	return nil
}

// copyTransport 需要先设置 s.TLS。
func (s *OutboundSettings) copyTransport(in OutboundSettings) error {
	s.Network = in.Network
	switch in.Network {
	case "tcp":
	case "ws":
		s.WSPath = in.WSPath
		if !outboundPathPattern.MatchString(in.WSPath) {
			return httpx.Invalid("路径应以 / 开头，且只能包含可见的英文字符")
		}
	case "grpc":
		s.ServiceName = in.ServiceName
		if !outboundTextPattern.MatchString(in.ServiceName) {
			return httpx.Invalid("gRPC 服务名不能为空，且只能包含可见的英文字符")
		}
		if !s.TLS {
			return httpx.Invalid("gRPC 传输需要开启 TLS")
		}
	default:
		return httpx.Invalid("传输方式不正确")
	}
	return nil
}

func (s *OutboundSettings) copyVLess(in OutboundSettings) error {
	if in.RealityPublicKey != "" {
		key, err := base64.RawURLEncoding.DecodeString(in.RealityPublicKey)
		if err != nil || len(key) != 32 || !shortIDPattern.MatchString(in.RealityShortID) {
			return httpx.Invalid("Reality 公钥或 Short ID 格式不正确")
		}
		if s.Network == "ws" {
			return httpx.Invalid("Reality 不支持 WebSocket 传输")
		}
		s.RealityPublicKey, s.RealityShortID = in.RealityPublicKey, in.RealityShortID
	}
	if in.Flow != "" {
		if in.Flow != flowVision || !s.TLS || s.Network != "tcp" {
			return httpx.Invalidf("流控只能为 %s，且需要 TCP 传输并开启 TLS 或 Reality", flowVision)
		}
		s.Flow = in.Flow
	}
	if !s.TLS {
		return nil
	}
	if err := s.copyTLS(in); err != nil {
		return err
	}
	if s.RealityPublicKey != "" && s.SNI == "" {
		return httpx.Invalid("使用 Reality 时需要填写 SNI")
	}
	return nil
}

// OutboundInput 的 Settings 解码到已有参数上，因此其中的遮盖值表示保留现有的密钥。
type OutboundInput struct {
	Name     string          `json:"name"`
	Type     OutboundType    `json:"type"`
	Settings json.RawMessage `json:"settings"`
}

// normalize 返回要存入数据库的参数。old 是已有的参数，新建或更换类型时为零值。
func (in *OutboundInput) normalize(old OutboundSettings) (stored json.RawMessage, err error) {
	if in.Name, err = normalizeName(in.Name); err != nil {
		return nil, err
	}
	checkHost, err := decodeKeeping(&old, func() error { return json.Unmarshal(in.Settings, &old) })
	if err != nil {
		return nil, httpx.ErrBadRequest
	}
	settings, err := old.normalize(in.Type)
	if err := firstError(err, checkHost()); err != nil {
		return nil, err
	}
	return marshalStored(settings)
}

// Outbound 是代理出口及引用它的规则数。
type Outbound struct {
	ID        int64            `json:"id"`
	Name      string           `json:"name"`
	Type      OutboundType     `json:"type"`
	Settings  OutboundSettings `json:"settings"`
	RuleCount int64            `json:"rule_count"`
}

func (r *Routes) Outbounds(ctx context.Context) ([]Outbound, error) {
	rows, err := r.store.ListOutbounds(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Outbound, len(rows))
	for i, row := range rows {
		out[i] = Outbound{ID: row.ID, Name: row.Name, Type: OutboundType(row.Type), RuleCount: row.RuleCount}
		if err := json.Unmarshal(row.Settings, &out[i].Settings); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (r *Routes) CreateOutbound(ctx context.Context, in OutboundInput) (int64, error) {
	settings, err := in.normalize(OutboundSettings{})
	if err != nil {
		return 0, err
	}
	id, err := r.store.CreateOutbound(ctx, db.CreateOutboundParams{Name: in.Name, Type: string(in.Type), Settings: settings})
	return id, translate(err)
}

func (r *Routes) UpdateOutbound(ctx context.Context, id int64, in OutboundInput) error {
	return translate(r.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		row, err := q.LockOutbound(ctx, id)
		if err != nil {
			return notFound(err)
		}
		var old OutboundSettings
		if OutboundType(row.Type) == in.Type {
			if err := json.Unmarshal(row.Settings, &old); err != nil {
				return err
			}
		}
		settings, err := in.normalize(old)
		if err != nil {
			return err
		}
		return q.UpdateOutbound(ctx, db.UpdateOutboundParams{Name: in.Name, Type: string(in.Type), Settings: settings, ID: id})
	}))
}

func (r *Routes) DeleteOutbound(ctx context.Context, id int64) error {
	return translate(r.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		// 外键检查会锁定引用它的规则，先锁规则再锁出站，与修改规则的顺序一致
		if _, err := q.LockRouteRules(ctx); err != nil {
			return err
		}
		return affected(q.DeleteOutbound(ctx, id))
	}))
}
