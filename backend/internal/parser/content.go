package parser

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// 订阅 / 导入内容的格式
const (
	FormatURI     = "uri"      // 一行一条分享链接
	FormatBase64  = "base64"   // base64 编码的链接列表
	FormatClash   = "clash"    // Clash YAML
	FormatSingBox = "sing-box" // sing-box JSON
)

// Item 一条导入条目的解析结果；Proxy 与 Err 二选一
type Item struct {
	Raw   string `json:"raw"` // 原始链接，或配置条目的名称
	Proxy *Proxy `json:"proxy,omitempty"`
	Err   string `json:"error,omitempty"`
}

type Result struct {
	Format string `json:"format"`
	Items  []Item `json:"items"`
}

// ParseContent 自动识别内容格式并逐条解析；单条失败不影响其他条目
func ParseContent(data []byte) (*Result, error) {
	return parseContent(data, 0)
}

// base64 最多嵌套解码的层数，防止恶意内容无限递归
const maxBase64Depth = 3

func parseContent(data []byte, depth int) (*Result, error) {
	data = bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if len(data) == 0 {
		return nil, errors.New("内容为空")
	}

	if data[0] == '{' {
		items, err := parseSingBox(data)
		if err == nil {
			return &Result{Format: FormatSingBox, Items: items}, nil
		}
		// 不是 sing-box 结构时，继续按 YAML 尝试（YAML 兼容 JSON）
	}
	if items, ok := parseClash(data); ok {
		return &Result{Format: FormatClash, Items: items}, nil
	}
	if bytes.Contains(data, []byte("://")) {
		// 明文链接中也可能夹带 base64 行，逐行展开
		items, _ := parseLines(string(data), depth)
		return &Result{Format: FormatURI, Items: items}, nil
	}
	if depth >= maxBase64Depth {
		return nil, errors.New("base64 嵌套层数过多")
	}

	// 两种理解方式都尝试，取解析成功更多的一种：
	//   整段解码：一份订阅被折成多行（如每 76 字符换行），内容可能是链接、Clash YAML 或再一层 base64
	//   逐行解码：每行是一段独立的 base64（多个节点 / 多份订阅分别编码后粘贴在一起）
	var best *Result
	if dec, err := decodeBase64(string(data)); err == nil {
		if r, err := parseContent(dec, depth+1); err == nil {
			best = r
		}
	}
	if items, decoded := parseLines(string(data), depth); decoded && validCount(items) > validCount(best.items()) {
		best = &Result{Format: FormatBase64, Items: items}
	}
	if best == nil || validCount(best.Items) == 0 {
		return nil, errors.New("无法识别的内容格式：支持分享链接、base64 订阅、Clash YAML、sing-box JSON")
	}
	if best.Format == FormatURI {
		best.Format = FormatBase64
	}
	return best, nil
}

func (r *Result) items() []Item {
	if r == nil {
		return nil
	}
	return r.Items
}

func validCount(items []Item) int {
	n := 0
	for _, it := range items {
		if it.Proxy != nil {
			n++
		}
	}
	return n
}

// parseLines 逐行解析分享链接；不是链接但能按 base64 解出链接的行会展开成多条。
// decoded 表示是否展开过 base64 行
func parseLines(s string, depth int) (items []Item, decoded bool) {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "//") {
			continue
		}
		if !strings.Contains(line, "://") && depth < maxBase64Depth {
			if dec, err := decodeBase64(line); err == nil && bytes.Contains(dec, []byte("://")) {
				sub, _ := parseLines(string(dec), depth+1)
				items = append(items, sub...)
				decoded = true
				continue
			}
		}
		p, err := ParseURI(line)
		if err == nil {
			p.Raw = line
		}
		items = append(items, newItem(line, p, err))
	}
	return items, decoded
}

func newItem(raw string, p *Proxy, err error) Item {
	if err != nil {
		return Item{Raw: raw, Err: err.Error()}
	}
	return Item{Raw: raw, Proxy: p}
}

// ---------- Clash YAML ----------

func parseClash(data []byte) ([]Item, bool) {
	var doc struct {
		Proxies []map[string]any `yaml:"proxies"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil || doc.Proxies == nil {
		return nil, false
	}
	items := make([]Item, 0, len(doc.Proxies))
	for _, m := range doc.Proxies {
		p, err := FromClashMap(m)
		items = append(items, newItem(toString(m["name"]), p, err))
	}
	return items, true
}

// FromClashMap 把 Clash / mihomo 的 proxy 条目转为统一结构
func FromClashMap(m map[string]any) (*Proxy, error) {
	protocol := toString(m["type"])
	if protocol == "socks" {
		protocol = ProtoSOCKS5
	}
	port, ok := toInt(m["port"])
	if !ok {
		return nil, fmt.Errorf("端口无效: %v", m["port"])
	}

	cfg := make(map[string]any, len(m))
	for k, v := range m {
		switch k {
		case "name", "type", "server", "port":
		default:
			cfg[k] = jsonCompatible(v)
		}
	}
	p := &Proxy{
		Name:     strings.TrimSpace(toString(m["name"])),
		Protocol: protocol,
		Server:   toString(m["server"]),
		Port:     port,
		Config:   cfg,
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return p, nil
}

// jsonCompatible 把 YAML 解出的 map[any]any 等结构转为可 JSON 序列化的形式
func jsonCompatible(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = jsonCompatible(val)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[toString(k)] = jsonCompatible(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = jsonCompatible(val)
		}
		return out
	}
	return v
}

// ---------- sing-box JSON ----------

func parseSingBox(data []byte) ([]Item, error) {
	var doc struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if doc.Outbounds == nil {
		return nil, errors.New("缺少 outbounds")
	}
	var items []Item
	for _, ob := range doc.Outbounds {
		if singBoxIgnored[toString(ob["type"])] {
			continue
		}
		p, err := FromSingBox(ob)
		items = append(items, newItem(toString(ob["tag"]), p, err))
	}
	return items, nil
}
