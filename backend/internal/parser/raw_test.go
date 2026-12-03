package parser

import "testing"

func TestRawLinkKeptAndVerified(t *testing.T) {
	// 参数顺序、编码方式与生成的链接不同，复制时应原样返回
	raw := "vless://11111111-2222-3333-4444-555555555555@h.com:443?type=ws&security=tls&path=%2Fray&sni=h.com#%E5%8E%9F%E5%A7%8B"
	res, err := ParseContent([]byte(b64(raw + "\ntrojan://pw@a.com:443#A")))
	if err != nil {
		t.Fatal(err)
	}
	p := res.Items[0].Proxy
	if p.Raw != raw {
		t.Fatalf("raw = %q", p.Raw)
	}
	if u, _ := ShareURI(p); u != raw {
		t.Errorf("ShareURI = %q", u)
	}
	if VerifiedRaw(p) != raw {
		t.Error("raw should be verified")
	}

	// 链接与配置不符（被篡改）时不保留
	tampered := *p
	tampered.Raw = "trojan://pw@a.com:443#A"
	if VerifiedRaw(&tampered) != "" {
		t.Error("mismatched raw should be rejected")
	}
	tampered.Raw = "not a link"
	if VerifiedRaw(&tampered) != "" {
		t.Error("invalid raw should be rejected")
	}

	// 没有原始链接时由配置生成
	p.Raw = ""
	if u, err := ShareURI(p); err != nil || u == raw || u == "" {
		t.Errorf("generated = %q %v", u, err)
	}

	// Clash 导入的节点没有原始链接
	clash, _ := ParseContent([]byte("proxies:\n  - {name: A, type: trojan, server: a.com, port: 443, password: pw}\n"))
	if clash.Items[0].Proxy.Raw != "" {
		t.Error("clash item should have no raw link")
	}
}
