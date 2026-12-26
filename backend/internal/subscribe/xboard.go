package subscribe

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/goccy/go-yaml"
)

// xboardVariables 把 Xboard 的模板变量换成本程序的写法。
var xboardVariables = strings.NewReplacer(
	"$app_name", "{{"+varSiteName+"}}", "$subs_link", "{{"+varSubscribeURL+"}}", "$subs_domain", "{{"+varSubscribeHost+"}}",
	"$proxy_group", "{{"+varNodes+"}}", "$proxies", "{{"+varProxies+"}}", "$subscribe_info", "{{"+varSubscribeInfo+"}}",
)

// FromXboard 把 Xboard 的订阅模板转换为本程序的格式。Xboard 会自动把节点加入分组，这里要写明。
// 转换后的内容仍需用 NewTemplate 检查。
func (f Format) FromXboard(content string) (string, error) {
	content = xboardVariables.Replace(strings.ReplaceAll(content, "\r\n", "\n"))
	switch f {
	case ClashMeta, Clash, Stash:
		return clashFromXboard([]byte(content))
	case SingBox:
		return singBoxFromXboard([]byte(content))
	case Surge, Surfboard:
		return content, nil
	case Links, Shadowrocket, QuantumultX, Loon, SIP008:
		panic("该格式没有模板：" + string(f))
	default:
		panic("未知订阅格式：" + string(f))
	}
}

const nodesItem = "{{" + varNodes + "}}"

func clashFromXboard(content []byte) (string, error) {
	if err := checkYAML(content); err != nil {
		return "", err
	}
	var root yaml.MapSlice
	if err := yaml.UnmarshalWithOptions(content, &root, yaml.UseOrderedMap()); err != nil {
		return "", yamlError(err)
	}
	for i, section := range root {
		switch section.Key {
		case "proxy-groups":
			groups, _ := section.Value.([]any)
			for j := range groups {
				group, ok := groups[j].(yaml.MapSlice)
				if !ok {
					return "", errGroupMembers
				}
				groups[j] = withXboardNodes(group)
			}
		case "rules":
			// Xboard 使订阅域名总是直连
			rules, _ := section.Value.([]any)
			root[i].Value = append([]any{"DOMAIN,{{" + varSubscribeHost + "}},DIRECT"}, rules...)
		}
	}
	b, err := yaml.MarshalWithOptions(root, yaml.UseLiteralStyleIfMultiline(true))
	return string(b), err
}

// withXboardNodes 在没有正则的分组末尾加上全部节点，有正则的分组只包含匹配的节点。
func withXboardNodes(group yaml.MapSlice) yaml.MapSlice {
	at := slices.IndexFunc(group, func(item yaml.MapItem) bool { return item.Key == "proxies" })
	if at < 0 {
		return append(group, yaml.MapItem{Key: "proxies", Value: []any{nodesItem}})
	}
	members, _ := group[at].Value.([]any)
	filtered := slices.ContainsFunc(members, func(v any) bool {
		name, _ := v.(string)
		return len(name) > 2 && name[0] == '/' && strings.LastIndexByte(name, '/') > 0
	})
	if !filtered {
		group[at].Value = append(members, nodesItem)
	}
	return group
}

func singBoxFromXboard(content []byte) (string, error) {
	var root object
	if err := json.Unmarshal(content, &root); err != nil {
		return "", jsonError(content, err)
	}
	outbounds, _ := objects(root, "outbounds")
	for _, o := range outbounds {
		if kind := text(o, "type"); kind != "selector" && kind != "urltest" {
			continue
		}
		members, _ := o["outbounds"].([]any)
		include, exclude := text(o, "include"), text(o, "exclude")
		if include != "" {
			members = append(members, xboardPattern(include))
		} else {
			members = append(members, nodesItem)
		}
		if exclude != "" {
			members = append(members, "!"+xboardPattern(exclude))
		}
		switch fallback := o["fallback"].(type) {
		case nil:
		case string:
			members = append(members, fallbackPrefix+fallback)
		case []any:
			// Xboard 使用其中第一个存在的
			if len(fallback) > 0 {
				name, ok := fallback[0].(string)
				if !ok {
					return "", errGroupMembers
				}
				members = append(members, fallbackPrefix+name)
			}
		default:
			return "", errGroupMembers
		}
		delete(o, "include")
		delete(o, "exclude")
		delete(o, "fallback")
		o["outbounds"] = members
	}
	b, err := json.MarshalIndent(root, "", "  ")
	return string(b), err
}

// xboardPattern 返回以斜线包住的正则。Xboard 允许省略分隔符，此时不区分大小写。
func xboardPattern(pattern string) string {
	if len(pattern) > 2 && pattern[0] == '/' && strings.LastIndexByte(pattern, '/') > 0 {
		return strings.TrimSuffix(pattern, "u")
	}
	return "/" + pattern + "/i"
}
