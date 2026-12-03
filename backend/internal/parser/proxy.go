// Package parser 负责代理节点在 分享链接 / 订阅 / Clash YAML / sing-box JSON 与统一结构之间的转换。
// 统一结构的 Config 采用 mihomo proxy 字段格式，见 docs/架构说明.md 3.1。
package parser

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// 支持的协议，与 store.Node.Protocol 取值一致（同 mihomo 的 type）
const (
	ProtoSS        = "ss"
	ProtoSSR       = "ssr"
	ProtoVMess     = "vmess"
	ProtoVLESS     = "vless"
	ProtoTrojan    = "trojan"
	ProtoHysteria  = "hysteria"
	ProtoHysteria2 = "hysteria2"
	ProtoTUIC      = "tuic"
	ProtoAnyTLS    = "anytls"
	ProtoSOCKS5    = "socks5"
	ProtoHTTP      = "http"
)

// Protocols 全部支持的协议
var Protocols = []string{
	ProtoSS, ProtoSSR, ProtoVMess, ProtoVLESS, ProtoTrojan,
	ProtoHysteria, ProtoHysteria2, ProtoTUIC, ProtoAnyTLS, ProtoSOCKS5, ProtoHTTP,
}

// 各协议必须有的 Config 字段
var requiredFields = map[string][]string{
	ProtoSS:        {"cipher", "password"},
	ProtoSSR:       {"cipher", "password", "obfs", "protocol"},
	ProtoVMess:     {"uuid"},
	ProtoVLESS:     {"uuid"},
	ProtoTrojan:    {"password"},
	ProtoHysteria:  {},
	ProtoHysteria2: {"password"},
	ProtoTUIC:      {},
	ProtoAnyTLS:    {"password"},
	ProtoSOCKS5:    {},
	ProtoHTTP:      {},
}

// Proxy 解析后的节点。Config 不包含 name/type/server/port
type Proxy struct {
	Name     string         `json:"name"`
	Protocol string         `json:"protocol"`
	Server   string         `json:"server"`
	Port     int            `json:"port"`
	Config   map[string]any `json:"config"`
	// Raw 原始分享链接，仅从分享链接解析时才有；不参与指纹计算
	Raw string `json:"raw,omitempty"`
}

var ErrUnsupported = errors.New("不支持的协议")

func IsSupported(protocol string) bool {
	_, ok := requiredFields[protocol]
	return ok
}

// Validate 校验基本字段和协议必填字段
func (p *Proxy) Validate() error {
	if !IsSupported(p.Protocol) {
		return fmt.Errorf("%w: %s", ErrUnsupported, p.Protocol)
	}
	if p.Server == "" {
		return errors.New("缺少服务器地址")
	}
	if p.Port < 1 || p.Port > 65535 {
		return fmt.Errorf("端口无效: %d", p.Port)
	}
	for _, k := range requiredFields[p.Protocol] {
		if isZero(p.Config[k]) {
			return fmt.Errorf("缺少必填字段: %s", k)
		}
	}
	if p.Protocol == ProtoTUIC && isZero(p.Config["token"]) && (isZero(p.Config["uuid"]) || isZero(p.Config["password"])) {
		return errors.New("TUIC 节点需要 uuid + password（v5）或 token（v4）")
	}
	if p.Name == "" {
		p.Name = joinHostPort(p.Server, p.Port)
	}
	return nil
}

// ---------- 通用工具 ----------

// decodeBase64 宽松解码：兼容标准/URL 安全字母表、有无填充、夹带空白
func decodeBase64(s string) ([]byte, error) {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, s)
	s = strings.TrimRight(s, "=")
	if strings.ContainsAny(s, "-_") {
		return base64.RawURLEncoding.DecodeString(s)
	}
	return base64.RawStdEncoding.DecodeString(s)
}

func encodeBase64URL(s string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(s))
}

func joinHostPort(host string, port int) string {
	if strings.Contains(host, ":") {
		return fmt.Sprintf("[%s]:%d", host, port)
	}
	return fmt.Sprintf("%s:%d", host, port)
}

func parsePort(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 1 || n > 65535 {
		return 0, fmt.Errorf("端口无效: %q", s)
	}
	return n, nil
}

// toInt 兼容 YAML(int) / JSON(float64) / 字符串
func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case uint64:
		return int(n), true
	case float64:
		return int(n), true
	case string:
		i, err := strconv.Atoi(strings.TrimSpace(n))
		return i, err == nil
	}
	return 0, false
}

func toString(v any) string {
	switch s := v.(type) {
	case nil:
		return ""
	case string:
		return s
	default:
		return fmt.Sprint(s)
	}
}

func toBool(v any) bool {
	switch b := v.(type) {
	case bool:
		return b
	case string:
		return isTrue(b)
	case int:
		return b != 0
	case float64:
		return b != 0
	}
	return false
}

func isTrue(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

func isZero(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return x == ""
	case bool:
		return !x
	case int:
		return x == 0
	case int64:
		return x == 0
	case float64:
		return x == 0
	case []any:
		return len(x) == 0
	case []string:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}

// setIf 只在值非零时写入，避免配置里出现大量空字段
func setIf(m map[string]any, key string, v any) {
	if !isZero(v) {
		m[key] = v
	}
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func toStringList(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		out := make([]string, 0, len(x))
		for _, i := range x {
			out = append(out, toString(i))
		}
		return out
	case string:
		return splitList(x)
	}
	return nil
}

func subMap(m map[string]any, key string) map[string]any {
	if v, ok := m[key].(map[string]any); ok {
		return v
	}
	return nil
}
