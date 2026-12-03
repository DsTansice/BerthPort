package parser

import (
	"fmt"
	"strings"
)

// 非代理节点的 outbound 类型，导入时直接跳过
var singBoxIgnored = map[string]bool{
	"direct": true, "block": true, "dns": true, "selector": true, "urltest": true,
}

// FromSingBox 把 sing-box 的 outbound 转为统一结构（mihomo 字段格式）
func FromSingBox(ob map[string]any) (*Proxy, error) {
	str := func(k string) string { return toString(ob[k]) }
	port, _ := toInt(ob["server_port"])
	cfg := map[string]any{}

	p := &Proxy{
		Name:   strings.TrimSpace(str("tag")),
		Server: str("server"),
		Port:   port,
		Config: cfg,
	}

	switch typ := str("type"); typ {
	case "shadowsocks":
		p.Protocol = ProtoSS
		cfg["cipher"] = str("method")
		cfg["password"] = str("password")
		if plugin := str("plugin"); plugin != "" {
			if err := applySSPlugin(cfg, plugin+";"+str("plugin_opts")); err != nil {
				return nil, err
			}
		}
	case "vmess":
		p.Protocol = ProtoVMess
		cfg["uuid"] = str("uuid")
		aid, _ := toInt(ob["alter_id"])
		cfg["alterId"] = aid
		cfg["cipher"] = "auto"
		if s := str("security"); s != "" {
			cfg["cipher"] = s
		}
		sbTLS(cfg, ob, "servername", true)
		if err := sbTransport(cfg, subMap(ob, "transport")); err != nil {
			return nil, err
		}
	case "vless":
		p.Protocol = ProtoVLESS
		cfg["uuid"] = str("uuid")
		setIf(cfg, "flow", str("flow"))
		sbTLS(cfg, ob, "servername", true)
		if err := sbTransport(cfg, subMap(ob, "transport")); err != nil {
			return nil, err
		}
	case "trojan":
		p.Protocol = ProtoTrojan
		cfg["password"] = str("password")
		sbTLS(cfg, ob, "sni", false)
		if err := sbTransport(cfg, subMap(ob, "transport")); err != nil {
			return nil, err
		}
	case "hysteria":
		p.Protocol = ProtoHysteria
		setIf(cfg, "auth-str", str("auth_str"))
		setIf(cfg, "obfs", str("obfs"))
		setIf(cfg, "up", toString(ob["up_mbps"]))
		setIf(cfg, "down", toString(ob["down_mbps"]))
		sbTLS(cfg, ob, "sni", false)
	case "hysteria2":
		p.Protocol = ProtoHysteria2
		cfg["password"] = str("password")
		if obfs := subMap(ob, "obfs"); obfs != nil {
			setIf(cfg, "obfs", toString(obfs["type"]))
			setIf(cfg, "obfs-password", toString(obfs["password"]))
		}
		setIf(cfg, "up", toString(ob["up_mbps"]))
		setIf(cfg, "down", toString(ob["down_mbps"]))
		// sing-box 端口段写法为 "20000:30000"（单个端口为 "443:443"），mihomo 为 "20000-30000"
		if ports := toStringList(ob["server_ports"]); len(ports) > 0 {
			for i, r := range ports {
				if lo, hi, ok := strings.Cut(r, ":"); ok && lo == hi {
					ports[i] = lo
				} else {
					ports[i] = strings.ReplaceAll(r, ":", "-")
				}
			}
			cfg["ports"] = strings.Join(ports, ",")
		}
		sbTLS(cfg, ob, "sni", false)
	case "tuic":
		p.Protocol = ProtoTUIC
		cfg["uuid"] = str("uuid")
		cfg["password"] = str("password")
		setIf(cfg, "congestion-controller", str("congestion_control"))
		setIf(cfg, "udp-relay-mode", str("udp_relay_mode"))
		setIf(cfg, "reduce-rtt", toBool(ob["zero_rtt_handshake"]))
		sbTLS(cfg, ob, "sni", false)
	case "anytls":
		p.Protocol = ProtoAnyTLS
		cfg["password"] = str("password")
		sbTLS(cfg, ob, "sni", false)
	case "socks":
		p.Protocol = ProtoSOCKS5
		setIf(cfg, "username", str("username"))
		setIf(cfg, "password", str("password"))
	case "http":
		p.Protocol = ProtoHTTP
		setIf(cfg, "username", str("username"))
		setIf(cfg, "password", str("password"))
		sbTLS(cfg, ob, "sni", true)
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupported, typ)
	}

	if err := p.Validate(); err != nil {
		return nil, err
	}
	return p, nil
}

// sbTLS 转换 sing-box 的 tls 对象。withTLSFlag：目标协议是否用 tls 字段表示开启 TLS
func sbTLS(cfg map[string]any, ob map[string]any, sniKey string, withTLSFlag bool) {
	t := subMap(ob, "tls")
	if t == nil || !toBool(t["enabled"]) {
		return
	}
	if withTLSFlag {
		cfg["tls"] = true
	}
	setIf(cfg, sniKey, toString(t["server_name"]))
	setIf(cfg, "skip-cert-verify", toBool(t["insecure"]))
	setIf(cfg, "alpn", toStringList(t["alpn"]))
	if t["disable_sni"] != nil {
		setIf(cfg, "disable-sni", toBool(t["disable_sni"]))
	}
	if u := subMap(t, "utls"); u != nil && toBool(u["enabled"]) {
		setIf(cfg, "client-fingerprint", toString(u["fingerprint"]))
	}
	if r := subMap(t, "reality"); r != nil && toBool(r["enabled"]) {
		ro := map[string]any{"public-key": toString(r["public_key"])}
		setIf(ro, "short-id", toString(r["short_id"]))
		cfg["reality-opts"] = ro
	}
}

func sbTransport(cfg map[string]any, t map[string]any) error {
	if t == nil {
		return nil
	}
	host := ""
	switch h := t["host"].(type) {
	case string:
		host = h
	case []any:
		host = strings.Join(toStringList(h), ",")
	}
	if headers := subMap(t, "headers"); headers != nil && host == "" {
		host = strings.Join(toStringList(headers["Host"]), ",")
	}
	path := toString(t["path"])

	switch typ := toString(t["type"]); typ {
	case "http":
		// sing-box 的 http 传输即 HTTP/2
		return applyTransport(cfg, "h2", host, path, "")
	case "ws", "httpupgrade":
		return applyTransport(cfg, typ, host, path, "")
	case "grpc":
		return applyTransport(cfg, "grpc", "", "", toString(t["service_name"]))
	default:
		return fmt.Errorf("不支持的传输方式: %s", typ)
	}
}
