package subscribe

import (
	"encoding/json"
	"time"

	"github.com/goccy/go-yaml"

	"goboard/internal/httpx"
	"goboard/internal/node"
	"goboard/internal/store/db"
)

// SampleUser 返回用于校验和预览模板的示例用户，不对应任何真实用户。
func SampleUser() *db.User {
	expiredAt := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	return &db.User{ID: 1, Uuid: "00000000-0000-4000-8000-000000000000", TrafficLimit: 100 << 30, Upload: 1 << 30, Download: 9 << 30, ExpiredAt: &expiredAt}
}

// SampleNotes 是示例的提示。
func SampleNotes() []string { return []string{"剩余流量：90.00 GB", "套餐到期：2030-01-01"} }

// SampleServers 返回示例节点，各格式都至少支持其中一个。
func SampleServers() []db.Server {
	tls := node.Client{SNI: "node.example.com"}
	servers := []db.Server{
		{Name: "香港 01", Protocol: node.Shadowsocks, Config: node.Config{Cipher: "aes-128-gcm", Obfs: node.ObfsPlain}},
		{Name: "日本 01", Protocol: node.VMess, Client: tls, Config: node.Config{StreamType: node.StreamWS, TLSType: node.TLS, Path: "/ws"}},
		{Name: "新加坡 01", Protocol: node.Trojan, Client: tls, Config: node.Config{StreamType: node.StreamTCP, TLSType: node.TLS}},
		{Name: "美国 01", Protocol: node.Hysteria, Client: tls, Config: node.Config{Obfs: node.ObfsPlain}},
		{Name: "台湾 01", Protocol: node.VLess, Config: node.Config{
			StreamType: node.StreamTCP, TLSType: node.TLSReality, Flow: node.FlowVision, ServerNames: []string{"www.example.com"},
			PrivateKey: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", ShortIDs: []string{"0123456789abcdef"},
		}},
	}
	for i := range servers {
		servers[i].ID, servers[i].Host, servers[i].Port, servers[i].Config.Port = int64(i+1), "node.example.com", 443, 443
	}
	return servers
}

// Check 用示例节点渲染模板并重新解析结果，有节点和没有节点时都要得到正确的内容。
func (t *Template) Check(siteName, url string) error {
	_, reserved := t.names(siteName)
	if name, ok := repeated(reserved); ok {
		return errRepeatedGroup(name)
	}
	for _, v := range t.variants {
		for _, servers := range [][]db.Server{SampleServers(), nil} {
			client := Client{Format: t.format, version: parseVersion("999")}
			if v.before != "" {
				client.version = parseVersion(v.before)
				client.version[len(client.version)-1]--
			}
			r := &Request{
				User: SampleUser(), Servers: servers, Client: client, Template: t, Notes: SampleNotes(),
				SiteName: siteName, URL: url,
			}
			body, _, err := r.Render()
			if err != nil {
				return err
			}
			var out any
			switch t.format {
			case ClashMeta, Clash, Stash:
				err = yaml.Unmarshal(body, &out)
			case SingBox:
				err = json.Unmarshal(body, &out)
			case Surge, Surfboard:
			case Links, Shadowrocket, QuantumultX, Loon, SIP008:
				panic("该格式没有模板：" + string(t.format))
			default:
				panic("未知订阅格式：" + string(t.format))
			}
			if err != nil {
				return httpx.Invalid("使用该模板生成的订阅格式不正确")
			}
		}
	}
	return nil
}
