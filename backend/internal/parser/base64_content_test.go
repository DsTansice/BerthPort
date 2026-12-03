package parser

import (
	"encoding/base64"
	"strings"
	"testing"
)

const (
	linkA = "trojan://pw@a.example.com:443#A"
	linkB = "vless://11111111-2222-3333-4444-555555555555@b.example.com:443?security=tls#B"
	linkC = "hysteria2://pw@c.example.com:443?sni=c.example.com#C"
)

// 按 76 字符换行（MIME 风格，部分订阅这样返回）
func wrap76(s string) string {
	var b strings.Builder
	for len(s) > 76 {
		b.WriteString(s[:76] + "\n")
		s = s[76:]
	}
	b.WriteString(s)
	return b.String()
}

func TestParseContentBase64Variants(t *testing.T) {
	std := base64.StdEncoding.EncodeToString
	raw := base64.RawURLEncoding.EncodeToString
	all := linkA + "\n" + linkB + "\n" + linkC
	clash := "proxies:\n  - {name: A, type: trojan, server: a.example.com, port: 443, password: pw}\n  - {name: B, type: socks5, server: b.example.com, port: 1080}\n"

	cases := []struct {
		name  string
		input string
		want  []string
	}{
		{"整段标准 base64", std([]byte(all)), []string{"A", "B", "C"}},
		{"整段 URL 安全无填充", raw([]byte(all)), []string{"A", "B", "C"}},
		{"整段 CRLF 换行", std([]byte(strings.ReplaceAll(all, "\n", "\r\n"))), []string{"A", "B", "C"}},
		{"整段 76 字符折行", wrap76(std([]byte(all))), []string{"A", "B", "C"}},
		{"每行一个链接各自编码", std([]byte(linkA)) + "\n" + std([]byte(linkB)) + "\n" + std([]byte(linkC)), []string{"A", "B", "C"}},
		{"多段订阅各占一行", std([]byte(linkA+"\n"+linkB)) + "\n" + std([]byte(linkC)), []string{"A", "B", "C"}},
		{"明文链接与 base64 混合", linkA + "\n" + std([]byte(linkB+"\n"+linkC)), []string{"A", "B", "C"}},
		{"base64 编码的 Clash YAML", std([]byte(clash)), []string{"A", "B"}},
		{"两层 base64", std([]byte(std([]byte(all)))), []string{"A", "B", "C"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := ParseContent([]byte(tc.input))
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, it := range res.Items {
				if it.Proxy == nil {
					t.Errorf("unexpected failed item: %+v", it)
					continue
				}
				got = append(got, it.Proxy.Name)
			}
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Errorf("format=%s got %v, want %v", res.Format, got, tc.want)
			}
		})
	}
}

func TestParseContentBase64Garbage(t *testing.T) {
	// 能解码但内容不是节点
	for _, s := range []string{base64.StdEncoding.EncodeToString([]byte("hello world")), "aGVsbG8=\nd29ybGQ="} {
		if _, err := ParseContent([]byte(s)); err == nil {
			t.Errorf("%q: expected error", s)
		}
	}
}
