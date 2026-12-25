package node

import (
	"encoding/base64"
	"encoding/hex"
	"errors"

	"google.golang.org/protobuf/encoding/protowire"

	"goboard/internal/httpx"
)

var errPattern = errors.New("mieru 流量模式不正确")

// copyTrafficPattern 校验流量模式。它是 mieru 的 TrafficPattern 消息的 base64，
// 取值越界时 soga 与客户端都会拒绝整份配置，因此按 mieru 的规则逐项检查。
func (c *Config) copyTrafficPattern(in Config) error {
	if in.TrafficPattern == "" {
		return nil
	}
	raw, err := base64.StdEncoding.DecodeString(in.TrafficPattern)
	if err != nil || len(raw) == 0 || len(raw) > 1024 {
		return httpx.Invalid("流量模式应为 mieru 导出的 base64")
	}
	limit := func(n int32) protoField { return func(v int32, _ []byte) error { return errIf(v < 0 || v > n) } }
	var nonceMin, nonceMax int32 = 0, 12
	err = protoMessage{
		1: func(int32, []byte) error { return nil }, // seed
		2: limit(1),                                 // unlockAll
		3: protoMessage{1: limit(1), 2: limit(100)}.field,
		4: protoMessage{
			1: limit(3),
			2: limit(1),
			3: func(v int32, _ []byte) error { nonceMin = v; return errIf(v < 0 || v > 12) },
			4: func(v int32, _ []byte) error { nonceMax = v; return errIf(v < 0 || v > 12) },
			5: func(_ int32, b []byte) error {
				raw, err := hex.DecodeString(string(b))
				return errors.Join(err, errIf(len(raw) > 12))
			},
		}.field,
		5: protoMessage{1: limit(255), 2: limit(255)}.field,
		6: protoMessage{
			1: limit(4),
			// 0 到 15 为右移，16 的倍数为左移
			2: func(v int32, _ []byte) error { return errIf(v < 0 || v > 240 || v > 15 && v%16 != 0) },
		}.field,
	}.check(raw)
	if err != nil || nonceMin > nonceMax {
		return httpx.Invalid("流量模式应为 mieru 导出的 base64")
	}
	c.TrafficPattern = in.TrafficPattern
	return nil
}

func errIf(bad bool) error {
	if bad {
		return errPattern
	}
	return nil
}

// protoField 校验一个字段：varint 类型取 v，长度前缀类型取 b。
type protoField func(v int32, b []byte) error

type protoMessage map[protowire.Number]protoField

func (m protoMessage) field(_ int32, b []byte) error { return m.check(b) }

func (m protoMessage) check(b []byte) error {
	for len(b) > 0 {
		number, kind, n := protowire.ConsumeTag(b)
		if n < 0 || m[number] == nil {
			return errPattern
		}
		b = b[n:]
		var v uint64
		var text []byte
		switch kind {
		case protowire.VarintType:
			v, n = protowire.ConsumeVarint(b)
		case protowire.BytesType:
			text, n = protowire.ConsumeBytes(b)
		default:
			return errPattern
		}
		if n < 0 {
			return errPattern
		}
		if err := m[number](int32(v), text); err != nil {
			return err
		}
		b = b[n:]
	}
	return nil
}
