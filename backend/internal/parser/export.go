package parser

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// ToURI 把节点导出为分享链接
func ToURI(p *Proxy) (string, error) {
	c := p.Config
	str := func(k string) string { return toString(c[k]) }
	q := url.Values{}
	u := &url.URL{Host: joinHostPort(p.Server, p.Port), Fragment: p.Name}

	switch p.Protocol {
	case ProtoSS:
		u.Scheme = "ss"
		u.User = url.User(encodeBase64URL(str("cipher") + ":" + str("password")))
		if plugin := ssPluginString(c); plugin != "" {
			q.Set("plugin", plugin)
			u.Path = "/"
		}
	case ProtoSSR:
		return ssrURI(p), nil
	case ProtoVMess:
		return vmessURI(p)
	case ProtoVLESS:
		u.Scheme = "vless"
		u.User = url.User(str("uuid"))
		q.Set("encryption", "none")
		setQ(q, "flow", str("flow"))
		v2Query(q, c, "servername")
	case ProtoTrojan:
		u.Scheme = "trojan"
		u.User = url.User(str("password"))
		v2Query(q, c, "sni")
		q.Set("security", "tls")
		if subMap(c, "reality-opts") != nil {
			q.Set("security", "reality")
		}
	case ProtoHysteria:
		u.Scheme = "hysteria"
		setQ(q, "auth", str("auth-str"))
		setQ(q, "protocol", str("protocol"))
		setQ(q, "upmbps", str("up"))
		setQ(q, "downmbps", str("down"))
		setQ(q, "peer", str("sni"))
		setQ(q, "obfsParam", str("obfs"))
		tlsQuery(q, c)
	case ProtoHysteria2:
		u.Scheme = "hysteria2"
		u.User = url.User(str("password"))
		u.Path = "/"
		setQ(q, "sni", str("sni"))
		setQ(q, "obfs", str("obfs"))
		setQ(q, "obfs-password", str("obfs-password"))
		setQ(q, "pinSHA256", str("fingerprint"))
		setQ(q, "mport", str("ports"))
		setQ(q, "upmbps", str("up"))
		setQ(q, "downmbps", str("down"))
		tlsQuery(q, c)
	case ProtoTUIC:
		u.Scheme = "tuic"
		if token := str("token"); token != "" {
			u.User = url.User(token)
		} else {
			u.User = url.UserPassword(str("uuid"), str("password"))
		}
		setQ(q, "congestion_control", str("congestion-controller"))
		setQ(q, "udp_relay_mode", str("udp-relay-mode"))
		setQ(q, "sni", str("sni"))
		if toBool(c["disable-sni"]) {
			q.Set("disable_sni", "1")
		}
		if toBool(c["skip-cert-verify"]) {
			q.Set("allow_insecure", "1")
		}
		setQ(q, "alpn", strings.Join(toStringList(c["alpn"]), ","))
	case ProtoAnyTLS:
		u.Scheme = "anytls"
		u.User = url.User(str("password"))
		setQ(q, "sni", str("sni"))
		setQ(q, "fp", str("client-fingerprint"))
		tlsQuery(q, c)
	case ProtoSOCKS5:
		u.Scheme = "socks5"
		u.User = userInfo(str("username"), str("password"))
	case ProtoHTTP:
		u.Scheme = "http"
		u.User = userInfo(str("username"), str("password"))
		if toBool(c["tls"]) {
			u.Scheme = "https"
			setQ(q, "sni", str("sni"))
			if toBool(c["skip-cert-verify"]) {
				q.Set("allowInsecure", "1")
			}
		}
	default:
		return "", fmt.Errorf("%w: %s", ErrUnsupported, p.Protocol)
	}

	u.RawQuery = q.Encode()
	return u.String(), nil
}

// ToBase64Subscription 导出为 base64 编码的链接列表（通用订阅格式）
func ToBase64Subscription(proxies []*Proxy) (string, error) {
	lines := make([]string, 0, len(proxies))
	for _, p := range proxies {
		s, err := ShareURI(p)
		if err != nil {
			return "", fmt.Errorf("%s: %w", p.Name, err)
		}
		lines = append(lines, s)
	}
	return base64.StdEncoding.EncodeToString([]byte(strings.Join(lines, "\n"))), nil
}

// ShareURI 分享链接：有原始链接时原样返回，否则由配置生成
func ShareURI(p *Proxy) (string, error) {
	if p.Raw != "" {
		return p.Raw, nil
	}
	return ToURI(p)
}

// VerifiedRaw 校验 p.Raw 确实是该节点的链接（重新解析后指纹一致），否则返回空。
// 用于保存客户端提交的原始链接，防止链接与配置不符
func VerifiedRaw(p *Proxy) string {
	if p.Raw == "" {
		return ""
	}
	q, err := ParseURI(p.Raw)
	if err != nil || Fingerprint(q) != Fingerprint(p) {
		return ""
	}
	return p.Raw
}

// ToClashMap 转为 Clash / mihomo 的 proxy 条目
func ToClashMap(p *Proxy) map[string]any {
	m := make(map[string]any, len(p.Config)+4)
	for k, v := range p.Config {
		m[k] = v
	}
	m["name"] = p.Name
	m["type"] = p.Protocol
	m["server"] = p.Server
	m["port"] = p.Port
	return m
}

// ToClashYAML 导出为只包含 proxies 的 Clash YAML
func ToClashYAML(proxies []*Proxy) (string, error) {
	list := make([]map[string]any, 0, len(proxies))
	for _, p := range proxies {
		list = append(list, ToClashMap(p))
	}
	out, err := yaml.Marshal(map[string]any{"proxies": list})
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func setQ(q url.Values, k, v string) {
	if v != "" {
		q.Set(k, v)
	}
}

func userInfo(user, pass string) *url.Userinfo {
	if user == "" && pass == "" {
		return nil
	}
	return url.UserPassword(user, pass)
}

func tlsQuery(q url.Values, c map[string]any) {
	if toBool(c["skip-cert-verify"]) {
		q.Set("insecure", "1")
	}
	setQ(q, "alpn", strings.Join(toStringList(c["alpn"]), ","))
}

// v2Query applyV2Query 的逆过程
func v2Query(q url.Values, c map[string]any, sniKey string) {
	if toBool(c["tls"]) {
		q.Set("security", "tls")
	}
	if ro := subMap(c, "reality-opts"); ro != nil {
		q.Set("security", "reality")
		setQ(q, "pbk", toString(ro["public-key"]))
		setQ(q, "sid", toString(ro["short-id"]))
	}
	setQ(q, "sni", toString(c[sniKey]))
	setQ(q, "fp", toString(c["client-fingerprint"]))
	setQ(q, "alpn", strings.Join(toStringList(c["alpn"]), ","))
	if toBool(c["skip-cert-verify"]) {
		q.Set("allowInsecure", "1")
	}

	t := transportOf(c)
	setQ(q, "type", t.network)
	setQ(q, "headerType", t.headerType)
	setQ(q, "host", t.host)
	setQ(q, "path", t.path)
	setQ(q, "serviceName", t.serviceName)
}

type transport struct {
	network, headerType, host, path, serviceName string
}

// transportOf applyTransport 的逆过程，输出 v2ray 分享链接中的传输参数
func transportOf(c map[string]any) transport {
	t := transport{network: "tcp"}
	switch toString(c["network"]) {
	case "ws":
		wo := subMap(c, "ws-opts")
		t.network = "ws"
		if toBool(wo["v2ray-http-upgrade"]) {
			t.network = "httpupgrade"
		}
		t.path = toString(wo["path"])
		t.host = toString(subMap(wo, "headers")["Host"])
	case "grpc":
		t.network = "grpc"
		t.serviceName = toString(subMap(c, "grpc-opts")["grpc-service-name"])
	case "h2":
		ho := subMap(c, "h2-opts")
		t.network = "h2"
		t.host = strings.Join(toStringList(ho["host"]), ",")
		t.path = toString(ho["path"])
	case "http":
		ho := subMap(c, "http-opts")
		t.headerType = "http"
		t.path = strings.Join(toStringList(ho["path"]), ",")
		t.host = strings.Join(toStringList(subMap(ho, "headers")["Host"]), ",")
	}
	return t
}

func ssPluginString(c map[string]any) string {
	po := subMap(c, "plugin-opts")
	switch toString(c["plugin"]) {
	case "obfs":
		s := "obfs-local;obfs=" + toString(po["mode"])
		if h := toString(po["host"]); h != "" {
			s += ";obfs-host=" + h
		}
		return s
	case "v2ray-plugin":
		parts := []string{"v2ray-plugin"}
		if m := toString(po["mode"]); m != "" {
			parts = append(parts, "mode="+m)
		}
		if h := toString(po["host"]); h != "" {
			parts = append(parts, "host="+h)
		}
		if p := toString(po["path"]); p != "" {
			parts = append(parts, "path="+p)
		}
		if toBool(po["tls"]) {
			parts = append(parts, "tls")
		}
		if toBool(po["mux"]) {
			parts = append(parts, "mux")
		}
		return strings.Join(parts, ";")
	}
	return ""
}

func ssrURI(p *Proxy) string {
	c := p.Config
	main := strings.Join([]string{
		p.Server, strconv.Itoa(p.Port), toString(c["protocol"]), toString(c["cipher"]),
		toString(c["obfs"]), encodeBase64URL(toString(c["password"])),
	}, ":")
	q := []string{
		"obfsparam=" + encodeBase64URL(toString(c["obfs-param"])),
		"protoparam=" + encodeBase64URL(toString(c["protocol-param"])),
		"remarks=" + encodeBase64URL(p.Name),
	}
	return "ssr://" + encodeBase64URL(main+"/?"+strings.Join(q, "&"))
}

func vmessURI(p *Proxy) (string, error) {
	c := p.Config
	t := transportOf(c)
	aid, _ := toInt(c["alterId"])
	v := map[string]string{
		"v":    "2",
		"ps":   p.Name,
		"add":  p.Server,
		"port": strconv.Itoa(p.Port),
		"id":   toString(c["uuid"]),
		"aid":  strconv.Itoa(aid),
		"scy":  toString(c["cipher"]),
		"net":  t.network,
		"type": "none",
		"host": t.host,
		"path": t.path,
		"sni":  toString(c["servername"]),
		"alpn": strings.Join(toStringList(c["alpn"]), ","),
		"fp":   toString(c["client-fingerprint"]),
	}
	if t.headerType == "http" {
		v["net"], v["type"] = "tcp", "http"
	}
	if t.network == "grpc" {
		v["path"] = t.serviceName
	}
	if toBool(c["tls"]) {
		v["tls"] = "tls"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return "vmess://" + base64.StdEncoding.EncodeToString(b), nil
}
