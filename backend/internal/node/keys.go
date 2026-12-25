package node

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/pem"
	"errors"

	"goboard/internal/httpx"
)

// KeyKind 是可以单独生成的密钥种类。
type KeyKind string

const (
	KeyReality      KeyKind = "reality"
	KeyShortID      KeyKind = "short_id"
	KeyECH          KeyKind = "ech"
	KeyShadowsocks  KeyKind = "shadowsocks"
	KeyObfsPassword KeyKind = "obfs_password"
	KeyVLess        KeyKind = "vless"
)

// Keys 是生成的密钥，字段名与节点配置中的一致，只填写该种类用到的字段。
type Keys struct {
	PrivateKey   string `json:"private_key,omitempty"`
	PublicKey    string `json:"public_key,omitempty"`
	ShortID      string `json:"short_id,omitempty"`
	ECHKey       string `json:"ech_key,omitempty"`
	Password     string `json:"password,omitempty"`
	ObfsPassword string `json:"obfs_password,omitempty"`
	Decryption   string `json:"decryption,omitempty"`
	Encryption   string `json:"encryption,omitempty"`
}

// Generate 生成一组密钥。param 对 ech 是外层握手的域名，对 shadowsocks 是加密方式。
func (k KeyKind) Generate(param string) (keys Keys, err error) {
	switch k {
	case KeyReality:
		if keys.PrivateKey, err = newX25519Key(); err == nil {
			keys.PublicKey, err = Config{PrivateKey: keys.PrivateKey}.RealityPublicKey()
		}
	case KeyShortID:
		keys.ShortID = newShortID()
	case KeyECH:
		if !hostnamePattern.MatchString(param) {
			return keys, httpx.Invalid("请填写 ECH 外层域名")
		}
		keys.ECHKey, err = newECHKey(param)
	case KeyShadowsocks:
		size := Config{Cipher: param}.key2022Size()
		if size == 0 {
			return keys, httpx.Invalid("只有 Shadowsocks 2022 需要节点密码")
		}
		keys.Password = newPassword2022(size)
	case KeyObfsPassword:
		keys.ObfsPassword = newObfsPassword()
	case KeyVLess:
		var key string
		if key, err = newX25519Key(); err == nil {
			keys.Decryption = vlessEncryptionPrefix + ".native.600s." + key
			keys.Encryption, err = matchVLessKeys(keys.Decryption, "")
		}
	default:
		err = httpx.Invalid("不支持的密钥种类")
	}
	return keys, err
}

// Regenerate 换掉配置中的全部密钥，用于复制节点，使两个节点互不相通。
func (c Config) Regenerate(p Protocol, client Client) (Config, Client, error) {
	c.PrivateKey, c.ShortIDs, c.ObfsPassword = "", nil, ""
	if c.Is2022() {
		c.Password = ""
	}
	if c.Decryption != "" {
		keys, err := KeyVLess.Generate("")
		if err != nil {
			return c, client, err
		}
		c.Decryption, client.Encryption = keys.Decryption, keys.Encryption
	}
	if c.ECHKey != "" {
		name, err := c.echPublicName()
		if err != nil {
			return c, client, err
		}
		if c.ECHKey, err = newECHKey(name); err != nil {
			return c, client, err
		}
	}
	return c.Normalize(p, client)
}

func newX25519Key() (string, error) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(key.Bytes()), nil
}

func newShortID() string              { return hex.EncodeToString(randomBytes(8)) }
func newObfsPassword() string         { return hex.EncodeToString(randomBytes(16)) }
func newPassword2022(size int) string { return base64.StdEncoding.EncodeToString(randomBytes(size)) }

func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

const echPEMType = "ECH KEYS"

var errECHKey = errors.New("ECH 密钥格式不正确")

// newECHKey 生成 ECH 密钥，格式与 sing-box、Xray 相同：
// PEM 内为若干组「两字节长度 + X25519 私钥」「两字节长度 + ECHConfig」。
func newECHKey(publicName string) (string, error) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	be := binary.BigEndian
	public := key.PublicKey().Bytes()
	contents := randomBytes(1)                                // config_id
	contents = be.AppendUint16(contents, 0x0020)              // DHKEM(X25519, HKDF-SHA256)
	contents = be.AppendUint16(contents, uint16(len(public))) //
	contents = append(contents, public...)                    //
	contents = be.AppendUint16(contents, 8)                   // cipher_suites 的长度
	contents = append(contents, 0, 1, 0, 1, 0, 1, 0, 3)       // HKDF-SHA256 配 AES-128-GCM、ChaCha20-Poly1305
	contents = append(contents, 0, byte(len(publicName)))     // maximum_name_length、public_name
	contents = append(contents, publicName...)                //
	contents = be.AppendUint16(contents, 0)                   // extensions
	config := be.AppendUint16(nil, 0xfe0d)
	config = append(be.AppendUint16(config, uint16(len(contents))), contents...)

	raw := append(be.AppendUint16(nil, 32), key.Bytes()...)
	raw = append(be.AppendUint16(raw, uint16(len(config))), config...)
	return string(pem.EncodeToMemory(&pem.Block{Type: echPEMType, Bytes: raw})), nil
}

// echConfigs 从 ECH 密钥中取出各个 ECHConfig，并确认它们与私钥对应。
func (c Config) echConfigs() (configs [][]byte, err error) {
	block, rest := pem.Decode([]byte(c.ECHKey))
	if block == nil || block.Type != echPEMType || len(rest) > 0 || len(block.Bytes) > 4096 {
		return nil, errECHKey
	}
	next := func(b []byte) (field, rest []byte, ok bool) {
		if len(b) < 2 || len(b)-2 < int(binary.BigEndian.Uint16(b)) {
			return nil, nil, false
		}
		n := 2 + int(binary.BigEndian.Uint16(b))
		return b[2:n], b[n:], true
	}
	for b := block.Bytes; len(b) > 0; {
		private, afterKey, ok := next(b)
		if !ok {
			return nil, errECHKey
		}
		config, afterConfig, ok := next(afterKey)
		// 版本、长度、config_id、kem_id、公钥长度共 9 字节，之后是 32 字节公钥
		if !ok || len(config) < 43 || binary.BigEndian.Uint16(config) != 0xfe0d {
			return nil, errECHKey
		}
		key, err := ecdh.X25519().NewPrivateKey(private)
		if err != nil || string(key.PublicKey().Bytes()) != string(config[9:41]) {
			return nil, errECHKey
		}
		configs, b = append(configs, config), afterConfig
	}
	if len(configs) == 0 {
		return nil, errECHKey
	}
	return configs, nil
}

// ECHConfigList 是客户端使用的 ECH 配置，由服务端密钥得出，没有启用 ECH 时为空。
func (c Config) ECHConfigList() ([]byte, error) {
	if c.ECHKey == "" {
		return nil, nil
	}
	configs, err := c.echConfigs()
	if err != nil {
		return nil, err
	}
	var list []byte
	for _, config := range configs {
		list = append(list, config...)
	}
	return append(binary.BigEndian.AppendUint16(nil, uint16(len(list))), list...), nil
}

// echPublicName 返回第一个 ECHConfig 的外层域名。
func (c Config) echPublicName() (string, error) {
	configs, err := c.echConfigs()
	if err != nil {
		return "", err
	}
	b := configs[0][41:]
	b = b[min(len(b), 2+int(binary.BigEndian.Uint16(b))):] // cipher_suites
	if len(b) < 2 || len(b)-2 < int(b[1]) {
		return "", errECHKey
	}
	return string(b[2 : 2+int(b[1])]), nil
}
