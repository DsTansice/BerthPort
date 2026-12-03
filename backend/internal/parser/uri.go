package parser

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// ParseURI 解析一条分享链接
func ParseURI(raw string) (*Proxy, error) {
	raw = strings.TrimSpace(raw)
	idx := strings.Index(raw, "://")
	if idx <= 0 {
		return nil, errors.New("不是有效的分享链接")
	}
	scheme := strings.ToLower(raw[:idx])

	var (
		p   *Proxy
		err error
	)
	switch scheme {
	case "ss":
		p, err = parseSS(raw)
	case "ssr":
		p, err = parseSSR(raw)
	case "vmess":
		p, err = parseVMess(raw)
	case "vless":
		p, err = parseVLESS(raw)
	case "trojan":
		p, err = parseTrojan(raw)
	case "hysteria", "hy":
		p, err = parseHysteria(raw)
	case "hysteria2", "hy2":
		p, err = parseHysteria2(raw)
	case "tuic":
		p, err = parseTUIC(raw)
	case "anytls":
		p, err = parseAnyTLS(raw)
	case "socks5", "socks5h", "socks":
		p, err = parseSocks(raw)
	case "http", "https":
		p, err = parseHTTP(raw, scheme == "https")
	default:
		return nil, fmt.Errorf("%w: %s://", ErrUnsupported, scheme)
	}
	if err != nil {
		return nil, err
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return p, nil
}

// parseStdURL 解析标准格式 scheme://[userinfo@]host:port[?query][#name]
func parseStdURL(raw string) (*url.URL, *Proxy, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, nil, fmt.Errorf("链接格式错误: %w", err)
	}
	if u.Hostname() == "" {
		return nil, nil, errors.New("缺少服务器地址")
	}
	port, err := parsePort(u.Port())
	if err != nil {
		return nil, nil, err
	}
	return u, &Proxy{
		Name:   strings.TrimSpace(u.Fragment),
		Server: u.Hostname(),
		Port:   port,
		Config: map[string]any{},
	}, nil
}

func firstNonEmpty(q url.Values, keys ...string) string {
	for _, k := range keys {
		if v := q.Get(k); v != "" {
			return v
		}
	}
	return ""
}

func insecure(q url.Values) bool {
	return isTrue(firstNonEmpty(q, "allowInsecure", "insecure", "allow_insecure", "skip-cert-verify"))
}

// ---------- Shadowsocks ----------

func parseSS(raw string) (*Proxy, error) {
	body := raw[len("ss://"):]
	name := ""
	if i := strings.IndexByte(body, '#'); i >= 0 {
		name, _ = url.PathUnescape(body[i+1:])
		body = body[:i]
	}
	query := ""
	if i := strings.IndexByte(body, '?'); i >= 0 {
		query = body[i:]
		body = body[:i]
	}
	body = strings.TrimSuffix(body, "/")

	// 旧格式：整个 method:password@host:port 被 base64 编码
	if !strings.Contains(body, "@") {
		dec, err := decodeBase64(body)
		if err != nil {
			return nil, errors.New("SS 链接内容无法解码")
		}
		body = string(dec)
	}

	at := strings.LastIndexByte(body, '@')
	if at < 0 {
		return nil, errors.New("SS 链接缺少认证信息")
	}
	userinfo, hostport := body[:at], body[at+1:]

	var method, password string
	if dec, err := decodeBase64(userinfo); err == nil && strings.Contains(string(dec), ":") {
		method, password, _ = strings.Cut(string(dec), ":")
	} else {
		// SIP002 允许 2022 系列加密直接使用 URL 编码的明文
		plain, err := url.PathUnescape(userinfo)
		if err != nil || !strings.Contains(plain, ":") {
			return nil, errors.New("SS 认证信息格式错误")
		}
		method, password, _ = strings.Cut(plain, ":")
	}

	_, p, err := parseStdURL("ss://x@" + hostport)
	if err != nil {
		return nil, err
	}
	p.Protocol = ProtoSS
	p.Name = strings.TrimSpace(name)
	p.Config["cipher"] = method
	p.Config["password"] = password

	if plugin := ssPluginParam(query); plugin != "" {
		if err := applySSPlugin(p.Config, plugin); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// ssPluginParam 手动提取 plugin 参数：其值常含未编码的 ';'，url.ParseQuery 会直接丢弃这类参数
func ssPluginParam(query string) string {
	for _, kv := range strings.Split(strings.TrimPrefix(query, "?"), "&") {
		if v, ok := strings.CutPrefix(kv, "plugin="); ok {
			if dec, err := url.QueryUnescape(v); err == nil {
				return dec
			}
			return v
		}
	}
	return ""
}

// applySSPlugin 解析 SIP003 插件参数，例如 obfs-local;obfs=http;obfs-host=example.com
func applySSPlugin(cfg map[string]any, plugin string) error {
	parts := strings.Split(plugin, ";")
	opts := map[string]string{}
	flags := map[string]bool{}
	for _, kv := range parts[1:] {
		if k, v, ok := strings.Cut(kv, "="); ok {
			opts[k] = v
		} else if kv != "" {
			flags[kv] = true
		}
	}

	switch parts[0] {
	case "obfs-local", "simple-obfs", "obfs":
		po := map[string]any{"mode": opts["obfs"]}
		setIf(po, "host", opts["obfs-host"])
		cfg["plugin"] = "obfs"
		cfg["plugin-opts"] = po
	case "v2ray-plugin":
		po := map[string]any{"mode": "websocket"}
		if m := opts["mode"]; m != "" {
			po["mode"] = m
		}
		setIf(po, "host", opts["host"])
		setIf(po, "path", opts["path"])
		setIf(po, "tls", flags["tls"])
		setIf(po, "mux", flags["mux"])
		cfg["plugin"] = "v2ray-plugin"
		cfg["plugin-opts"] = po
	default:
		return fmt.Errorf("不支持的 SS 插件: %s", parts[0])
	}
	return nil
}

// ---------- ShadowsocksR ----------

// ssr://base64(server:port:protocol:method:obfs:base64(password)/?obfsparam=..&protoparam=..&remarks=..)
func parseSSR(raw string) (*Proxy, error) {
	dec, err := decodeBase64(raw[len("ssr://"):])
	if err != nil {
		return nil, errors.New("SSR 链接内容无法解码")
	}
	main, query, _ := strings.Cut(string(dec), "?")
	main = strings.TrimSuffix(main, "/")

	// 从右往左取 5 段，剩下的是服务器地址（兼容 IPv6）
	parts := strings.Split(main, ":")
	if len(parts) < 6 {
		return nil, errors.New("SSR 链接格式错误")
	}
	n := len(parts)
	port, err := parsePort(parts[n-5])
	if err != nil {
		return nil, err
	}
	pwd, err := decodeBase64(parts[n-1])
	if err != nil {
		return nil, errors.New("SSR 密码无法解码")
	}

	q, _ := url.ParseQuery(query)
	b64 := func(key string) string {
		v, err := decodeBase64(q.Get(key))
		if err != nil {
			return ""
		}
		return string(v)
	}

	cfg := map[string]any{
		"protocol": parts[n-4],
		"cipher":   parts[n-3],
		"obfs":     parts[n-2],
		"password": string(pwd),
	}
	setIf(cfg, "obfs-param", b64("obfsparam"))
	setIf(cfg, "protocol-param", b64("protoparam"))

	return &Proxy{
		Name:     strings.TrimSpace(b64("remarks")),
		Protocol: ProtoSSR,
		Server:   strings.Trim(strings.Join(parts[:n-5], ":"), "[]"),
		Port:     port,
		Config:   cfg,
	}, nil
}

// ---------- VMess ----------

func parseVMess(raw string) (*Proxy, error) {
	body := raw[len("vmess://"):]
	dec, err := decodeBase64(strings.SplitN(body, "#", 2)[0])
	if err != nil || !strings.HasPrefix(strings.TrimSpace(string(dec)), "{") {
		// 少数客户端使用与 VLESS 相同的标准 URL 格式
		return parseVMessStd(raw)
	}

	var v map[string]any
	if err := json.Unmarshal(dec, &v); err != nil {
		return nil, fmt.Errorf("VMess 链接 JSON 解析失败: %w", err)
	}
	str := func(k string) string { return strings.TrimSpace(toString(v[k])) }

	port, ok := toInt(v["port"])
	if !ok {
		return nil, fmt.Errorf("端口无效: %v", v["port"])
	}
	aid, _ := toInt(v["aid"])
	cipher := str("scy")
	if cipher == "" {
		cipher = "auto"
	}

	cfg := map[string]any{"uuid": str("id"), "alterId": aid, "cipher": cipher}
	tls := str("tls") == "tls"
	setIf(cfg, "tls", tls)
	if tls {
		setIf(cfg, "servername", str("sni"))
		setIf(cfg, "alpn", splitList(str("alpn")))
		setIf(cfg, "client-fingerprint", str("fp"))
		setIf(cfg, "skip-cert-verify", isTrue(str("allowInsecure")) || isTrue(str("insecure")))
	}

	network := str("net")
	if network == "tcp" && str("type") == "http" {
		network = "http"
	}
	if err := applyTransport(cfg, network, str("host"), str("path"), str("path")); err != nil {
		return nil, err
	}

	return &Proxy{
		Name:     str("ps"),
		Protocol: ProtoVMess,
		Server:   str("add"),
		Port:     port,
		Config:   cfg,
	}, nil
}

func parseVMessStd(raw string) (*Proxy, error) {
	u, p, err := parseStdURL(raw)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	p.Protocol = ProtoVMess
	p.Config["uuid"] = u.User.Username()
	aid, _ := toInt(q.Get("alterId"))
	p.Config["alterId"] = aid
	p.Config["cipher"] = "auto"
	if s := q.Get("encryption"); s != "" && s != "none" {
		p.Config["cipher"] = s
	}
	if err := applyV2Query(p.Config, q, "servername"); err != nil {
		return nil, err
	}
	return p, nil
}

// ---------- VLESS / Trojan ----------

func parseVLESS(raw string) (*Proxy, error) {
	u, p, err := parseStdURL(raw)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	p.Protocol = ProtoVLESS
	p.Config["uuid"] = u.User.Username()
	setIf(p.Config, "flow", q.Get("flow"))
	if err := applyV2Query(p.Config, q, "servername"); err != nil {
		return nil, err
	}
	return p, nil
}

func parseTrojan(raw string) (*Proxy, error) {
	u, p, err := parseStdURL(raw)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	p.Protocol = ProtoTrojan
	p.Config["password"] = u.User.Username()
	// Trojan 默认就是 TLS
	if q.Get("security") == "" {
		q.Set("security", "tls")
	}
	if err := applyV2Query(p.Config, q, "sni"); err != nil {
		return nil, err
	}
	// mihomo 的 trojan 不使用 tls 字段
	delete(p.Config, "tls")
	return p, nil
}

// applyV2Query 解析 VLESS / Trojan / VMess(标准格式) 共用的 TLS、Reality、传输层参数。
// sniKey：mihomo 中 vless/vmess 用 servername，trojan 用 sni
func applyV2Query(cfg map[string]any, q url.Values, sniKey string) error {
	switch security := q.Get("security"); security {
	case "", "none":
	case "tls", "xtls", "reality":
		cfg["tls"] = true
		setIf(cfg, sniKey, firstNonEmpty(q, "sni", "peer", "servername"))
		setIf(cfg, "alpn", splitList(q.Get("alpn")))
		setIf(cfg, "client-fingerprint", q.Get("fp"))
		setIf(cfg, "skip-cert-verify", insecure(q))
		if security == "reality" {
			ro := map[string]any{"public-key": q.Get("pbk")}
			setIf(ro, "short-id", q.Get("sid"))
			cfg["reality-opts"] = ro
		}
	default:
		return fmt.Errorf("不支持的 security: %s", security)
	}

	network := q.Get("type")
	if network == "tcp" && q.Get("headerType") == "http" {
		network = "http"
	}
	return applyTransport(cfg, network, q.Get("host"), q.Get("path"), q.Get("serviceName"))
}

// applyTransport 把传输层参数转换为 mihomo 的 network + *-opts
func applyTransport(cfg map[string]any, network, host, path, serviceName string) error {
	switch network {
	case "", "tcp", "raw":
	case "ws":
		cfg["network"] = "ws"
		wo := map[string]any{}
		setIf(wo, "path", path)
		if host != "" {
			wo["headers"] = map[string]any{"Host": host}
		}
		setIf(cfg, "ws-opts", wo)
	case "httpupgrade":
		cfg["network"] = "ws"
		wo := map[string]any{"v2ray-http-upgrade": true}
		setIf(wo, "path", path)
		if host != "" {
			wo["headers"] = map[string]any{"Host": host}
		}
		cfg["ws-opts"] = wo
	case "grpc":
		cfg["network"] = "grpc"
		if serviceName != "" {
			cfg["grpc-opts"] = map[string]any{"grpc-service-name": serviceName}
		}
	case "h2":
		cfg["network"] = "h2"
		ho := map[string]any{}
		setIf(ho, "host", splitList(host))
		setIf(ho, "path", path)
		setIf(cfg, "h2-opts", ho)
	case "http":
		cfg["network"] = "http"
		ho := map[string]any{}
		if path != "" {
			ho["path"] = splitList(path)
		}
		if host != "" {
			ho["headers"] = map[string]any{"Host": splitList(host)}
		}
		setIf(cfg, "http-opts", ho)
	default:
		return fmt.Errorf("不支持的传输方式: %s", network)
	}
	return nil
}

// ---------- Hysteria / Hysteria2 / TUIC / AnyTLS ----------

func parseHysteria(raw string) (*Proxy, error) {
	u, p, err := parseStdURL(raw)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	p.Protocol = ProtoHysteria
	setIf(p.Config, "auth-str", firstNonEmpty(q, "auth", "auth_str"))
	setIf(p.Config, "protocol", q.Get("protocol"))
	setIf(p.Config, "up", firstNonEmpty(q, "upmbps", "up"))
	setIf(p.Config, "down", firstNonEmpty(q, "downmbps", "down"))
	setIf(p.Config, "sni", firstNonEmpty(q, "peer", "sni"))
	setIf(p.Config, "skip-cert-verify", insecure(q))
	setIf(p.Config, "alpn", splitList(q.Get("alpn")))
	setIf(p.Config, "obfs", firstNonEmpty(q, "obfsParam", "obfs-password"))
	return p, nil
}

// hy2 链接的端口段可能是端口跳跃形式：host:443,20000-30000
var hy2MultiPort = regexp.MustCompile(`^([a-zA-Z0-9]+://(?:[^@/?#]*@)?(?:\[[^\]]+\]|[^:/?#\[\]]+)):(\d+)([,\-][\d,\-]*)`)

func parseHysteria2(raw string) (*Proxy, error) {
	hopPorts := ""
	if m := hy2MultiPort.FindStringSubmatch(raw); m != nil {
		hopPorts = m[2] + m[3]
		raw = m[1] + ":" + m[2] + raw[len(m[0]):]
	}

	u, p, err := parseStdURL(raw)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	p.Protocol = ProtoHysteria2
	// 认证信息可能是 password，也可能是 user:pass 形式，整体作为密码
	auth := u.User.Username()
	if pw, ok := u.User.Password(); ok {
		auth += ":" + pw
	}
	p.Config["password"] = auth
	setIf(p.Config, "sni", firstNonEmpty(q, "sni", "peer"))
	setIf(p.Config, "skip-cert-verify", insecure(q))
	setIf(p.Config, "alpn", splitList(q.Get("alpn")))
	if obfs := q.Get("obfs"); obfs != "" && obfs != "none" {
		p.Config["obfs"] = obfs
		setIf(p.Config, "obfs-password", q.Get("obfs-password"))
	}
	setIf(p.Config, "fingerprint", q.Get("pinSHA256"))
	if hopPorts == "" {
		hopPorts = q.Get("mport")
	}
	setIf(p.Config, "ports", hopPorts)
	setIf(p.Config, "up", q.Get("upmbps"))
	setIf(p.Config, "down", q.Get("downmbps"))
	return p, nil
}

func parseTUIC(raw string) (*Proxy, error) {
	u, p, err := parseStdURL(raw)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	p.Protocol = ProtoTUIC
	if pw, ok := u.User.Password(); ok {
		p.Config["uuid"] = u.User.Username()
		p.Config["password"] = pw
	} else {
		// TUIC v4 只有 token
		p.Config["token"] = u.User.Username()
	}
	setIf(p.Config, "congestion-controller", firstNonEmpty(q, "congestion_control", "congestion-controller"))
	setIf(p.Config, "udp-relay-mode", firstNonEmpty(q, "udp_relay_mode", "udp-relay-mode"))
	setIf(p.Config, "alpn", splitList(q.Get("alpn")))
	setIf(p.Config, "sni", firstNonEmpty(q, "sni", "peer"))
	setIf(p.Config, "skip-cert-verify", insecure(q))
	setIf(p.Config, "disable-sni", isTrue(q.Get("disable_sni")))
	return p, nil
}

func parseAnyTLS(raw string) (*Proxy, error) {
	u, p, err := parseStdURL(raw)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	p.Protocol = ProtoAnyTLS
	p.Config["password"] = u.User.Username()
	setIf(p.Config, "sni", firstNonEmpty(q, "sni", "peer"))
	setIf(p.Config, "skip-cert-verify", insecure(q))
	setIf(p.Config, "client-fingerprint", q.Get("fp"))
	setIf(p.Config, "alpn", splitList(q.Get("alpn")))
	return p, nil
}

// ---------- SOCKS5 / HTTP(S) ----------

// scheme://[user:pass@]host:port[#tag]
func parseSocks(raw string) (*Proxy, error) {
	u, p, err := parseStdURL(raw)
	if err != nil {
		return nil, err
	}
	p.Protocol = ProtoSOCKS5
	user, pass := userPass(u)
	setIf(p.Config, "username", user)
	setIf(p.Config, "password", pass)
	return p, nil
}

// https 额外支持 sni / servername / peer 与 allowInsecure / insecure
func parseHTTP(raw string, tls bool) (*Proxy, error) {
	u, p, err := parseStdURL(raw)
	if err != nil {
		return nil, err
	}
	p.Protocol = ProtoHTTP
	user, pass := userPass(u)
	setIf(p.Config, "username", user)
	setIf(p.Config, "password", pass)
	if tls {
		q := u.Query()
		p.Config["tls"] = true
		setIf(p.Config, "sni", firstNonEmpty(q, "sni", "servername", "peer"))
		setIf(p.Config, "skip-cert-verify", isTrue(firstNonEmpty(q, "allowInsecure", "insecure")))
	}
	return p, nil
}

// userPass 兼容 v2rayN 的 socks:// 把 user:pass 整体 base64 编码的写法
func userPass(u *url.URL) (string, string) {
	if u.User == nil {
		return "", ""
	}
	user := u.User.Username()
	if pass, ok := u.User.Password(); ok {
		return user, pass
	}
	if dec, err := decodeBase64(user); err == nil && strings.Contains(string(dec), ":") {
		user, pass, _ := strings.Cut(string(dec), ":")
		return user, pass
	}
	return user, ""
}
