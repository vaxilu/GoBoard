package node

import (
	"crypto/ecdh"
	"crypto/mlkem"
	"encoding/base64"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"goboard/internal/httpx"
)

// VLESS 加密的两端配置都是用点分隔的字符串：
//
//	mlkem768x25519plus.<外观>.<有效期或握手方式>[.<填充>…].<密钥>…
//
// 服务端第三段为会话有效秒数，如 600s 或 100-600s；客户端为 0rtt 或 1rtt。
// 服务端密钥是 X25519 私钥或 ML-KEM-768 种子，客户端是对应的公钥，数量与顺序一致。
const vlessEncryptionPrefix = "mlkem768x25519plus"

var (
	vlessTicketPattern  = regexp.MustCompile(`^[0-9]{1,6}(-[0-9]{1,6})?s$`)
	vlessPaddingPattern = regexp.MustCompile(`^([0-9]{1,3})-([0-9]{1,5})-([0-9]{1,5})$`)
)

// vlessMinKeyText 之内的段是填充，更长的是密钥
const vlessMinKeyText = 20

type vlessEncryption struct {
	appearance string
	session    string
	keys       []string
}

func parseVLessEncryption(text string) (e vlessEncryption, ok bool) {
	parts := strings.Split(text, ".")
	if len(parts) < 4 || len(parts) > 64 || parts[0] != vlessEncryptionPrefix || !slices.Contains([]string{"native", "xorpub", "random"}, parts[1]) {
		return e, false
	}
	e = vlessEncryption{appearance: parts[1], session: parts[2]}
	total := 0
	for i, part := range parts[3:] {
		if len(part) >= vlessMinKeyText {
			e.keys = append(e.keys, part)
			continue
		}
		m := vlessPaddingPattern.FindStringSubmatch(part)
		if m == nil || len(e.keys) > 0 {
			return e, false
		}
		probability, _ := strconv.Atoi(m[1])
		from, _ := strconv.Atoi(m[2])
		to, _ := strconv.Atoi(m[3])
		if i == 0 && (probability < 100 || from < 35 || to < 35) {
			return e, false
		}
		// 填充段依次为长度、间隔、长度……
		if i%2 == 0 {
			total += max(from, to)
		}
	}
	return e, len(e.keys) > 0 && total <= 65553
}

// matchVLessKeys 校验 decryption，并返回与之匹配的 encryption：留空时由私钥推导。
func matchVLessKeys(decryption, encryption string) (string, error) {
	server, ok := parseVLessEncryption(decryption)
	if !ok || !vlessTicketPattern.MatchString(server.session) {
		return "", httpx.Invalid("Decryption 格式不正确")
	}
	public := make([]string, len(server.keys))
	for i, key := range server.keys {
		raw, err := base64.RawURLEncoding.DecodeString(key)
		if err != nil {
			return "", httpx.Invalid("Decryption 中的密钥不正确")
		}
		var pub []byte
		if len(raw) == mlkem.SeedSize {
			var k *mlkem.DecapsulationKey768
			if k, err = mlkem.NewDecapsulationKey768(raw); err == nil {
				pub = k.EncapsulationKey().Bytes()
			}
		} else {
			var k *ecdh.PrivateKey
			if k, err = ecdh.X25519().NewPrivateKey(raw); err == nil {
				pub = k.PublicKey().Bytes()
			}
		}
		if err != nil {
			return "", httpx.Invalid("Decryption 中的密钥不正确")
		}
		public[i] = base64.RawURLEncoding.EncodeToString(pub)
	}
	if encryption == "" {
		session := "0rtt"
		if server.session == "0s" {
			session = "1rtt"
		}
		return strings.Join(slices.Concat([]string{vlessEncryptionPrefix, server.appearance, session}, public), "."), nil
	}
	client, ok := parseVLessEncryption(encryption)
	if !ok || client.session != "0rtt" && client.session != "1rtt" {
		return "", httpx.Invalid("Encryption 格式不正确")
	}
	if client.appearance != server.appearance || !slices.Equal(client.keys, public) {
		return "", httpx.Invalid("Encryption 与 Decryption 不匹配")
	}
	return encryption, nil
}
