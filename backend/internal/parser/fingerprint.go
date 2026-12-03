package parser

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
)

// fingerprintIgnored 只影响行为、不决定"是不是同一个节点"的字段，不参与指纹计算
var fingerprintIgnored = map[string]bool{
	"udp":                   true,
	"skip-cert-verify":      true,
	"client-fingerprint":    true,
	"alpn":                  true,
	"up":                    true,
	"down":                  true,
	"tfo":                   true,
	"mptcp":                 true,
	"fast-open":             true,
	"udp-relay-mode":        true,
	"congestion-controller": true,
	"reduce-rtt":            true,
	"disable-sni":           true,
	"smux":                  true,
	"ip-version":            true,
	"interface-name":        true,
	"routing-mark":          true,
	"dialer-proxy":          true,
	"fingerprint":           true,
}

// fingerprintDefaults 等于默认值时视同未设置，例如 Clash YAML 常显式写 network: tcp
var fingerprintDefaults = map[string]string{
	"network": "tcp",
	"cipher":  "auto",
	// Hysteria v1 的默认传输协议；SSR 的 protocol 字段不会取这个值
	"protocol": "udp",
}

// Fingerprint 节点指纹：协议 + 服务器 + 端口 + 其余身份相关的配置，与节点名称无关。
// 空值字段会被忽略，因此"显式写 false/空字符串"与"不写"得到相同指纹
func Fingerprint(p *Proxy) string {
	cfg := make(map[string]any, len(p.Config))
	for k, v := range p.Config {
		if fingerprintIgnored[k] {
			continue
		}
		if def, ok := fingerprintDefaults[k]; ok && toString(v) == def {
			continue
		}
		if v = normalize(v); v != nil {
			cfg[k] = v
		}
	}
	// json.Marshal 对 map 的键排序，输出稳定
	body, _ := json.Marshal(cfg)

	h := sha256.New()
	h.Write([]byte(p.Protocol + "|" + strings.ToLower(p.Server) + "|" + strconv.Itoa(p.Port) + "|"))
	h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

// normalize 递归去掉空值，零值返回 nil
func normalize(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, val := range x {
			if val = normalize(val); val != nil {
				out[k] = val
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	case []any:
		if len(x) == 0 {
			return nil
		}
		return x
	default:
		if isZero(v) {
			return nil
		}
		return v
	}
}
