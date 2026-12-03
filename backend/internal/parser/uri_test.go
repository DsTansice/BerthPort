package parser

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func b64(s string) string    { return base64.StdEncoding.EncodeToString([]byte(s)) }
func b64url(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }

func vmessLink(t *testing.T, v map[string]any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return "vmess://" + b64(string(b))
}

type uriCase struct {
	name     string
	link     string
	protocol string
	server   string
	port     int
	nodeName string
	config   map[string]any // 只检查列出的字段
}

func uriCases(t *testing.T) []uriCase {
	ssrMain := "1.2.3.4:8989:auth_aes128_md5:aes-128-ctr:tls1.2_ticket_auth:" + b64url("ssrpass")
	ssrLink := "ssr://" + b64url(ssrMain+"/?obfsparam="+b64url("obfs.example.com")+"&protoparam="+b64url("32:abc")+"&remarks="+b64url("SSR 节点"))
	ssrV6 := "ssr://" + b64url("2001:db8::1:443:origin:aes-256-cfb:plain:"+b64url("p")+"/?remarks="+b64url("v6"))

	return []uriCase{
		{
			name: "ss sip002 base64", link: "ss://" + b64url("aes-256-gcm:pass123") + "@1.2.3.4:8388#SS%20%E9%A6%99%E6%B8%AF",
			protocol: ProtoSS, server: "1.2.3.4", port: 8388, nodeName: "SS 香港",
			config: map[string]any{"cipher": "aes-256-gcm", "password": "pass123"},
		},
		{
			name: "ss legacy whole base64", link: "ss://" + b64("chacha20-ietf-poly1305:pwd@example.com:443") + "#Legacy",
			protocol: ProtoSS, server: "example.com", port: 443, nodeName: "Legacy",
			config: map[string]any{"cipher": "chacha20-ietf-poly1305", "password": "pwd"},
		},
		{
			name: "ss 2022 plain userinfo", link: "ss://2022-blake3-aes-128-gcm:YWJj%3D%3D@example.com:443#SS2022",
			protocol: ProtoSS, server: "example.com", port: 443, nodeName: "SS2022",
			config: map[string]any{"cipher": "2022-blake3-aes-128-gcm", "password": "YWJj=="},
		},
		{
			name: "ss obfs plugin unencoded", link: "ss://" + b64url("aes-128-gcm:p") + "@h.com:8388/?plugin=obfs-local;obfs=http;obfs-host=bing.com#obfs",
			protocol: ProtoSS, server: "h.com", port: 8388, nodeName: "obfs",
			config: map[string]any{"plugin": "obfs", "plugin-opts": map[string]any{"mode": "http", "host": "bing.com"}},
		},
		{
			name: "ss v2ray-plugin encoded", link: "ss://" + b64url("aes-128-gcm:p") + "@h.com:443/?plugin=v2ray-plugin%3Bmode%3Dwebsocket%3Bhost%3Dcdn.com%3Bpath%3D%2Fws%3Btls#v2",
			protocol: ProtoSS, server: "h.com", port: 443, nodeName: "v2",
			config: map[string]any{"plugin": "v2ray-plugin", "plugin-opts": map[string]any{"mode": "websocket", "host": "cdn.com", "path": "/ws", "tls": true}},
		},
		{
			name: "ssr", link: ssrLink,
			protocol: ProtoSSR, server: "1.2.3.4", port: 8989, nodeName: "SSR 节点",
			config: map[string]any{
				"protocol": "auth_aes128_md5", "cipher": "aes-128-ctr", "obfs": "tls1.2_ticket_auth",
				"password": "ssrpass", "obfs-param": "obfs.example.com", "protocol-param": "32:abc",
			},
		},
		{
			name: "ssr ipv6", link: ssrV6,
			protocol: ProtoSSR, server: "2001:db8::1", port: 443, nodeName: "v6",
			config: map[string]any{"protocol": "origin", "cipher": "aes-256-cfb", "obfs": "plain", "password": "p"},
		},
		{
			name: "vmess ws tls json",
			link: vmessLink(t, map[string]any{
				"v": "2", "ps": "VMess 日本", "add": "jp.example.com", "port": "443", "id": "11111111-2222-3333-4444-555555555555",
				"aid": 0, "scy": "auto", "net": "ws", "type": "none", "host": "cdn.example.com", "path": "/ray", "tls": "tls", "sni": "jp.example.com",
			}),
			protocol: ProtoVMess, server: "jp.example.com", port: 443, nodeName: "VMess 日本",
			config: map[string]any{
				"uuid": "11111111-2222-3333-4444-555555555555", "cipher": "auto", "tls": true, "servername": "jp.example.com",
				"network": "ws", "ws-opts": map[string]any{"path": "/ray", "headers": map[string]any{"Host": "cdn.example.com"}},
			},
		},
		{
			name:     "vmess grpc numeric port",
			link:     vmessLink(t, map[string]any{"ps": "g", "add": "1.1.1.1", "port": 8443, "id": "u", "aid": "64", "net": "grpc", "path": "svc"}),
			protocol: ProtoVMess, server: "1.1.1.1", port: 8443, nodeName: "g",
			config: map[string]any{"alterId": 64, "network": "grpc", "grpc-opts": map[string]any{"grpc-service-name": "svc"}},
		},
		{
			name:     "vless reality vision",
			link:     "vless://uuid-1@hk.example.com:443?encryption=none&security=reality&sni=www.apple.com&fp=chrome&pbk=PBK&sid=ab12&type=tcp&flow=xtls-rprx-vision#Reality%20HK",
			protocol: ProtoVLESS, server: "hk.example.com", port: 443, nodeName: "Reality HK",
			config: map[string]any{
				"uuid": "uuid-1", "flow": "xtls-rprx-vision", "tls": true, "servername": "www.apple.com", "client-fingerprint": "chrome",
				"reality-opts": map[string]any{"public-key": "PBK", "short-id": "ab12"},
			},
		},
		{
			name: "vless httpupgrade", link: "vless://u@h.com:80?type=httpupgrade&path=%2Fup&host=cdn.com#hu",
			protocol: ProtoVLESS, server: "h.com", port: 80, nodeName: "hu",
			config: map[string]any{"network": "ws", "ws-opts": map[string]any{"v2ray-http-upgrade": true, "path": "/up", "headers": map[string]any{"Host": "cdn.com"}}},
		},
		{
			name: "trojan grpc", link: "trojan://pwd@t.example.com:443?type=grpc&serviceName=svc&sni=sni.com&allowInsecure=1#Trojan",
			protocol: ProtoTrojan, server: "t.example.com", port: 443, nodeName: "Trojan",
			config: map[string]any{"password": "pwd", "sni": "sni.com", "skip-cert-verify": true, "network": "grpc", "grpc-opts": map[string]any{"grpc-service-name": "svc"}},
		},
		{
			name: "hysteria v1", link: "hysteria://h1.com:443?protocol=udp&auth=abc&peer=sni.com&insecure=1&upmbps=50&downmbps=100&alpn=h3&obfsParam=ob#H1",
			protocol: ProtoHysteria, server: "h1.com", port: 443, nodeName: "H1",
			config: map[string]any{"auth-str": "abc", "protocol": "udp", "sni": "sni.com", "skip-cert-verify": true, "up": "50", "down": "100", "alpn": []string{"h3"}, "obfs": "ob"},
		},
		{
			name: "hysteria2 port hopping", link: "hysteria2://pw@h2.com:443,20000-30000/?sni=s.com&obfs=salamander&obfs-password=op&insecure=1#H2",
			protocol: ProtoHysteria2, server: "h2.com", port: 443, nodeName: "H2",
			config: map[string]any{"password": "pw", "sni": "s.com", "obfs": "salamander", "obfs-password": "op", "skip-cert-verify": true, "ports": "443,20000-30000"},
		},
		{
			name: "hy2 alias ipv6 userpass", link: "hy2://user:pass@[2001:db8::1]:8443?sni=s#v6",
			protocol: ProtoHysteria2, server: "2001:db8::1", port: 8443, nodeName: "v6",
			config: map[string]any{"password": "user:pass", "sni": "s"},
		},
		{
			name: "tuic v5", link: "tuic://uuid-2:pw@tuic.com:443?congestion_control=bbr&udp_relay_mode=native&alpn=h3&sni=s.com&allow_insecure=1#TUIC",
			protocol: ProtoTUIC, server: "tuic.com", port: 443, nodeName: "TUIC",
			config: map[string]any{"uuid": "uuid-2", "password": "pw", "congestion-controller": "bbr", "udp-relay-mode": "native", "sni": "s.com", "skip-cert-verify": true},
		},
		{
			name: "anytls", link: "anytls://pw@any.com:443?sni=s.com&insecure=1#Any",
			protocol: ProtoAnyTLS, server: "any.com", port: 443, nodeName: "Any",
			config: map[string]any{"password": "pw", "sni": "s.com", "skip-cert-verify": true},
		},
		{
			name: "socks5 with auth", link: "socks5://u:p@1.2.3.4:1080#S5",
			protocol: ProtoSOCKS5, server: "1.2.3.4", port: 1080, nodeName: "S5",
			config: map[string]any{"username": "u", "password": "p"},
		},
		{
			name: "socks5h default name", link: "socks5h://proxy.local:1080",
			protocol: ProtoSOCKS5, server: "proxy.local", port: 1080, nodeName: "proxy.local:1080",
			config: map[string]any{},
		},
		{
			name: "http encoded password", link: "http://u:p%40x@h.com:8080#H",
			protocol: ProtoHTTP, server: "h.com", port: 8080, nodeName: "H",
			config: map[string]any{"username": "u", "password": "p@x"},
		},
		{
			name: "https servername beats peer", link: "https://h.com:443?servername=a.com&peer=b.com&insecure=true#HS",
			protocol: ProtoHTTP, server: "h.com", port: 443, nodeName: "HS",
			config: map[string]any{"tls": true, "sni": "a.com", "skip-cert-verify": true},
		},
		{
			name: "https sni beats servername", link: "https://h.com:443?sni=s.com&servername=a.com&allowInsecure=1",
			protocol: ProtoHTTP, server: "h.com", port: 443, nodeName: "h.com:443",
			config: map[string]any{"tls": true, "sni": "s.com", "skip-cert-verify": true},
		},
	}
}

func TestParseURI(t *testing.T) {
	for _, tc := range uriCases(t) {
		t.Run(tc.name, func(t *testing.T) {
			p, err := ParseURI(tc.link)
			if err != nil {
				t.Fatalf("ParseURI error: %v", err)
			}
			if p.Protocol != tc.protocol || p.Server != tc.server || p.Port != tc.port || p.Name != tc.nodeName {
				t.Fatalf("got %s %s:%d %q, want %s %s:%d %q", p.Protocol, p.Server, p.Port, p.Name, tc.protocol, tc.server, tc.port, tc.nodeName)
			}
			for k, want := range tc.config {
				if got := p.Config[k]; !reflect.DeepEqual(got, want) {
					t.Errorf("config[%q] = %#v, want %#v", k, got, want)
				}
			}
		})
	}
}

// 导出后再解析，指纹和名称应保持不变
func TestURIRoundTrip(t *testing.T) {
	for _, tc := range uriCases(t) {
		t.Run(tc.name, func(t *testing.T) {
			p, err := ParseURI(tc.link)
			if err != nil {
				t.Fatal(err)
			}
			link, err := ToURI(p)
			if err != nil {
				t.Fatalf("ToURI error: %v", err)
			}
			p2, err := ParseURI(link)
			if err != nil {
				t.Fatalf("re-parse %q: %v", link, err)
			}
			if p2.Name != p.Name {
				t.Errorf("name %q -> %q", p.Name, p2.Name)
			}
			if Fingerprint(p) != Fingerprint(p2) {
				t.Errorf("fingerprint changed\n before: %#v\n after:  %#v\n link: %s", p.Config, p2.Config, link)
			}
		})
	}
}

func TestParseURIErrors(t *testing.T) {
	cases := map[string]string{
		"unsupported scheme": "wireguard://abc@h.com:51820",
		"no scheme":          "just-text",
		"bad port":           "trojan://pw@h.com:99999",
		"missing password":   "trojan://@h.com:443",
		"bad ss":             "ss://!!!",
		"unknown network":    "vless://u@h.com:443?type=kcp",
		"unknown ss plugin":  "ss://" + b64url("aes-128-gcm:p") + "@h.com:443/?plugin=shadow-tls",
	}
	for name, link := range cases {
		t.Run(name, func(t *testing.T) {
			if p, err := ParseURI(link); err == nil {
				t.Fatalf("expected error, got %#v", p)
			}
		})
	}

	_, err := ParseURI("wireguard://abc@h.com:51820")
	if !errors.Is(err, ErrUnsupported) {
		t.Errorf("want ErrUnsupported, got %v", err)
	}
}
