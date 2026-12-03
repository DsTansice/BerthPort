package parser

import (
	"fmt"
	"strconv"
	"strings"
)

// ToSingBox 把统一结构转为 sing-box outbound（FromSingBox 的逆过程）。tag 由调用方指定
func ToSingBox(p *Proxy, tag string) (map[string]any, error) {
	c := p.Config
	str := func(k string) string { return toString(c[k]) }
	ob := map[string]any{"tag": tag, "server": p.Server, "server_port": p.Port}

	switch p.Protocol {
	case ProtoSS:
		ob["type"] = "shadowsocks"
		ob["method"] = str("cipher")
		ob["password"] = str("password")
		if plugin := ssPluginString(c); plugin != "" {
			name, opts, _ := strings.Cut(plugin, ";")
			ob["plugin"] = name
			setIf(ob, "plugin_opts", opts)
		} else if str("plugin") != "" {
			return nil, fmt.Errorf("sing-box 不支持 SS 插件: %s", str("plugin"))
		}
	case ProtoVMess:
		ob["type"] = "vmess"
		ob["uuid"] = str("uuid")
		aid, _ := toInt(c["alterId"])
		setIf(ob, "alter_id", aid)
		ob["security"] = firstNonEmptyStr(str("cipher"), "auto")
		sbSetTLS(ob, c, "servername", toBool(c["tls"]))
		if err := sbSetTransport(ob, c); err != nil {
			return nil, err
		}
	case ProtoVLESS:
		ob["type"] = "vless"
		ob["uuid"] = str("uuid")
		setIf(ob, "flow", str("flow"))
		sbSetTLS(ob, c, "servername", toBool(c["tls"]))
		if err := sbSetTransport(ob, c); err != nil {
			return nil, err
		}
	case ProtoTrojan:
		ob["type"] = "trojan"
		ob["password"] = str("password")
		sbSetTLS(ob, c, "sni", true)
		if err := sbSetTransport(ob, c); err != nil {
			return nil, err
		}
	case ProtoHysteria:
		if proto := str("protocol"); proto != "" && proto != "udp" {
			return nil, fmt.Errorf("sing-box 的 Hysteria 只支持 udp 传输，不支持 %s", proto)
		}
		ob["type"] = "hysteria"
		setIf(ob, "auth_str", str("auth-str"))
		setIf(ob, "obfs", str("obfs"))
		setIf(ob, "up_mbps", leadingInt(str("up")))
		setIf(ob, "down_mbps", leadingInt(str("down")))
		sbSetTLS(ob, c, "sni", true)
	case ProtoHysteria2:
		ob["type"] = "hysteria2"
		ob["password"] = str("password")
		if obfs := str("obfs"); obfs != "" {
			ob["obfs"] = map[string]any{"type": obfs, "password": str("obfs-password")}
		}
		setIf(ob, "up_mbps", leadingInt(str("up")))
		setIf(ob, "down_mbps", leadingInt(str("down")))
		if ports := str("ports"); ports != "" {
			ob["server_ports"] = sbPortRanges(ports)
		}
		sbSetTLS(ob, c, "sni", true)
	case ProtoTUIC:
		if str("token") != "" {
			return nil, fmt.Errorf("sing-box 不支持 TUIC v4（token）")
		}
		ob["type"] = "tuic"
		ob["uuid"] = str("uuid")
		ob["password"] = str("password")
		setIf(ob, "congestion_control", str("congestion-controller"))
		setIf(ob, "udp_relay_mode", str("udp-relay-mode"))
		setIf(ob, "zero_rtt_handshake", toBool(c["reduce-rtt"]))
		sbSetTLS(ob, c, "sni", true)
	case ProtoAnyTLS:
		ob["type"] = "anytls"
		ob["password"] = str("password")
		sbSetTLS(ob, c, "sni", true)
	case ProtoSOCKS5:
		ob["type"] = "socks"
		ob["version"] = "5"
		setIf(ob, "username", str("username"))
		setIf(ob, "password", str("password"))
	case ProtoHTTP:
		ob["type"] = "http"
		setIf(ob, "username", str("username"))
		setIf(ob, "password", str("password"))
		sbSetTLS(ob, c, "sni", toBool(c["tls"]))
	case ProtoSSR:
		return nil, fmt.Errorf("sing-box 不支持 ShadowsocksR")
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupported, p.Protocol)
	}
	return ob, nil
}

func sbSetTLS(ob, c map[string]any, sniKey string, enabled bool) {
	if !enabled {
		return
	}
	t := map[string]any{"enabled": true}
	setIf(t, "server_name", toString(c[sniKey]))
	setIf(t, "insecure", toBool(c["skip-cert-verify"]))
	setIf(t, "alpn", toStringList(c["alpn"]))
	setIf(t, "disable_sni", toBool(c["disable-sni"]))
	if fp := toString(c["client-fingerprint"]); fp != "" {
		t["utls"] = map[string]any{"enabled": true, "fingerprint": fp}
	}
	if ro := subMap(c, "reality-opts"); ro != nil {
		r := map[string]any{"enabled": true, "public_key": toString(ro["public-key"])}
		setIf(r, "short_id", toString(ro["short-id"]))
		t["reality"] = r
		// reality 需要 uTLS
		if _, ok := t["utls"]; !ok {
			t["utls"] = map[string]any{"enabled": true, "fingerprint": "chrome"}
		}
	}
	ob["tls"] = t
}

func sbSetTransport(ob, c map[string]any) error {
	t := transportOf(c)
	switch {
	case t.headerType == "http":
		return fmt.Errorf("sing-box 不支持 tcp + http 伪装传输")
	case t.network == "tcp":
	case t.network == "ws", t.network == "httpupgrade":
		tr := map[string]any{"type": t.network}
		setIf(tr, "path", t.path)
		if t.host != "" {
			if t.network == "ws" {
				tr["headers"] = map[string]any{"Host": t.host}
			} else {
				tr["host"] = t.host
			}
		}
		ob["transport"] = tr
	case t.network == "grpc":
		tr := map[string]any{"type": "grpc"}
		setIf(tr, "service_name", t.serviceName)
		ob["transport"] = tr
	case t.network == "h2":
		tr := map[string]any{"type": "http"}
		setIf(tr, "host", splitList(t.host))
		setIf(tr, "path", t.path)
		ob["transport"] = tr
	}
	return nil
}

// sbPortRanges mihomo "443,20000-30000" → sing-box ["443:443", "20000:30000"]
func sbPortRanges(ports string) []string {
	var out []string
	for _, p := range splitList(ports) {
		if lo, hi, ok := strings.Cut(p, "-"); ok {
			out = append(out, lo+":"+hi)
		} else {
			out = append(out, p+":"+p)
		}
	}
	return out
}

// leadingInt 取 "100 Mbps" 之类字符串开头的数字
func leadingInt(s string) int {
	s = strings.TrimSpace(s)
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	n, _ := strconv.Atoi(s[:end])
	return n
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
