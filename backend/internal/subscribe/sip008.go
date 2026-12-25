package subscribe

import (
	"encoding/json"

	"github.com/google/uuid"
)

// https://shadowsocks.org/doc/sip008.html
type sip008Server struct {
	ID         string `json:"id"`
	Remarks    string `json:"remarks"`
	Server     string `json:"server"`
	ServerPort int32  `json:"server_port"`
	Password   string `json:"password"`
	Method     string `json:"method"`
	Plugin     string `json:"plugin,omitempty"`
	PluginOpts string `json:"plugin_opts,omitempty"`
}

func (r *Request) sip008() ([]byte, error) {
	entries := collect(r, anyName, func(e endpoint) (sip008Server, bool, error) {
		c := e.server.Config
		out := sip008Server{
			// 名称在一份订阅内不重复，由它得出的 id 在每次更新后不变
			ID: uuid.NewSHA1(uuid.NameSpaceOID, []byte(e.name)).String(), Remarks: e.name,
			Server: e.server.Host, ServerPort: e.port(), Password: e.shadowsocksPassword(), Method: c.Cipher,
		}
		if options := simpleObfs(c); options != "" {
			out.Plugin, out.PluginOpts = "obfs-local", options
		}
		return out, true, nil
	})
	servers := make([]sip008Server, len(entries))
	for i, e := range entries {
		servers[i] = e.value
	}
	used := r.User.Upload + r.User.Download
	return json.MarshalIndent(map[string]any{
		"version": 1, "servers": servers, "bytes_used": used, "bytes_remaining": max(0, r.User.TrafficLimit-used),
	}, "", "  ")
}
