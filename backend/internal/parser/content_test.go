package parser

import (
	"strings"
	"testing"
)

const clashYAML = `
mixed-port: 7890
proxies:
  - name: "香港 01"
    type: vless
    server: hk.example.com
    port: 443
    uuid: uuid-1
    network: tcp
    tls: true
    udp: true
    flow: xtls-rprx-vision
    servername: www.apple.com
    client-fingerprint: chrome
    reality-opts:
      public-key: PBK
      short-id: ab12
  - name: ws-trojan
    type: trojan
    server: t.example.com
    port: "443"
    password: pwd
    network: ws
    ws-opts:
      path: /ws
      headers:
        Host: cdn.com
  - name: wg
    type: wireguard
    server: 1.1.1.1
    port: 51820
proxy-groups:
  - name: auto
    type: url-test
    proxies: ["香港 01"]
`

const singBoxJSON = `{
  "log": {"level": "info"},
  "outbounds": [
    {"type": "selector", "tag": "proxy", "outbounds": ["hy2"]},
    {"type": "direct", "tag": "direct"},
    {
      "type": "hysteria2", "tag": "hy2", "server": "h2.com", "server_port": 443,
      "password": "pw", "server_ports": ["20000:30000"],
      "obfs": {"type": "salamander", "password": "op"},
      "tls": {"enabled": true, "server_name": "s.com", "insecure": true}
    },
    {
      "type": "vless", "tag": "reality", "server": "hk.example.com", "server_port": 443,
      "uuid": "uuid-1", "flow": "xtls-rprx-vision",
      "tls": {
        "enabled": true, "server_name": "www.apple.com",
        "utls": {"enabled": true, "fingerprint": "chrome"},
        "reality": {"enabled": true, "public_key": "PBK", "short_id": "ab12"}
      }
    },
    {
      "type": "vmess", "tag": "vm-ws", "server": "v.com", "server_port": 80, "uuid": "u",
      "transport": {"type": "ws", "path": "/ray", "headers": {"Host": "cdn.com"}}
    },
    {"type": "wireguard", "tag": "wg", "server": "1.1.1.1", "server_port": 51820}
  ]
}`

func TestParseContentClash(t *testing.T) {
	res, err := ParseContent([]byte(clashYAML))
	if err != nil {
		t.Fatal(err)
	}
	if res.Format != FormatClash {
		t.Fatalf("format = %s", res.Format)
	}
	if len(res.Items) != 3 {
		t.Fatalf("items = %d, want 3", len(res.Items))
	}
	if res.Items[0].Proxy == nil || res.Items[0].Proxy.Name != "香港 01" {
		t.Errorf("item0 = %+v", res.Items[0])
	}
	if p := res.Items[1].Proxy; p == nil || p.Port != 443 {
		t.Errorf("string port not parsed: %+v", res.Items[1])
	}
	if res.Items[2].Err == "" || res.Items[2].Raw != "wg" {
		t.Errorf("wireguard should fail with raw=wg: %+v", res.Items[2])
	}
}

func TestParseContentSingBox(t *testing.T) {
	res, err := ParseContent([]byte(singBoxJSON))
	if err != nil {
		t.Fatal(err)
	}
	if res.Format != FormatSingBox {
		t.Fatalf("format = %s", res.Format)
	}
	// selector / direct 被跳过
	if len(res.Items) != 4 {
		t.Fatalf("items = %d, want 4", len(res.Items))
	}

	hy2 := res.Items[0].Proxy
	if hy2 == nil {
		t.Fatalf("hy2 failed: %s", res.Items[0].Err)
	}
	if hy2.Config["ports"] != "20000-30000" || hy2.Config["obfs"] != "salamander" || hy2.Config["skip-cert-verify"] != true {
		t.Errorf("hy2 config = %#v", hy2.Config)
	}

	vm := res.Items[2].Proxy
	if vm == nil || vm.Config["network"] != "ws" {
		t.Fatalf("vmess ws = %+v", res.Items[2])
	}

	if res.Items[3].Err == "" {
		t.Errorf("wireguard should fail")
	}
}

func TestParseContentLines(t *testing.T) {
	text := strings.Join([]string{
		"# comment",
		"trojan://pw@a.com:443#A",
		"",
		"not-a-link",
		"socks5://b.com:1080#B",
	}, "\r\n")

	res, err := ParseContent([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	if res.Format != FormatURI || len(res.Items) != 3 {
		t.Fatalf("format=%s items=%d", res.Format, len(res.Items))
	}
	if res.Items[1].Err == "" {
		t.Errorf("bad line should fail: %+v", res.Items[1])
	}

	res, err = ParseContent([]byte(b64(text)))
	if err != nil {
		t.Fatal(err)
	}
	if res.Format != FormatBase64 || len(res.Items) != 3 || res.Items[2].Proxy.Name != "B" {
		t.Fatalf("base64: format=%s items=%+v", res.Format, res.Items)
	}
}

func TestParseContentInvalid(t *testing.T) {
	for _, s := range []string{"", "   ", "hello world", "{\"foo\": 1}"} {
		if _, err := ParseContent([]byte(s)); err == nil {
			t.Errorf("%q: expected error", s)
		}
	}
}

func TestClashYAMLExportRoundTrip(t *testing.T) {
	res, err := ParseContent([]byte(clashYAML))
	if err != nil {
		t.Fatal(err)
	}
	var proxies []*Proxy
	for _, it := range res.Items {
		if it.Proxy != nil {
			proxies = append(proxies, it.Proxy)
		}
	}
	out, err := ToClashYAML(proxies)
	if err != nil {
		t.Fatal(err)
	}
	res2, err := ParseContent([]byte(out))
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range proxies {
		if Fingerprint(p) != Fingerprint(res2.Items[i].Proxy) {
			t.Errorf("%s fingerprint changed after yaml round trip", p.Name)
		}
	}
}

func TestBase64SubscriptionExport(t *testing.T) {
	p, _ := ParseURI("trojan://pw@a.com:443#A")
	s, err := ToBase64Subscription([]*Proxy{p})
	if err != nil {
		t.Fatal(err)
	}
	res, err := ParseContent([]byte(s))
	if err != nil || res.Format != FormatBase64 || res.Items[0].Proxy.Name != "A" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}
