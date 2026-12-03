package parser

import "testing"

func mustParse(t *testing.T, link string) *Proxy {
	t.Helper()
	p, err := ParseURI(link)
	if err != nil {
		t.Fatalf("%s: %v", link, err)
	}
	return p
}

func TestFingerprintIgnoresNameAndBehaviorFields(t *testing.T) {
	a := mustParse(t, "trojan://pw@T.example.com:443?sni=s.com#名称A")
	b := mustParse(t, "trojan://pw@t.example.com:443?sni=s.com&allowInsecure=1&alpn=h2,http/1.1#名称B")
	if Fingerprint(a) != Fingerprint(b) {
		t.Error("name / host case / skip-cert-verify / alpn should not affect fingerprint")
	}
}

func TestFingerprintDistinguishesIdentity(t *testing.T) {
	base := mustParse(t, "trojan://pw@t.com:443?sni=s.com")
	others := []string{
		"trojan://pw2@t.com:443?sni=s.com",
		"trojan://pw@t.com:8443?sni=s.com",
		"trojan://pw@t2.com:443?sni=s.com",
		"trojan://pw@t.com:443?sni=other.com",
		"trojan://pw@t.com:443?sni=s.com&type=ws&path=%2Fws",
	}
	for _, link := range others {
		if Fingerprint(base) == Fingerprint(mustParse(t, link)) {
			t.Errorf("%s should differ from base", link)
		}
	}
}

// 同一个节点从分享链接、Clash YAML、sing-box JSON 导入，指纹应一致
func TestFingerprintCrossFormat(t *testing.T) {
	fromURI := mustParse(t, "vless://uuid-1@hk.example.com:443?encryption=none&security=reality&sni=www.apple.com&fp=chrome&pbk=PBK&sid=ab12&type=tcp&flow=xtls-rprx-vision#Reality")

	clash, err := ParseContent([]byte(clashYAML))
	if err != nil {
		t.Fatal(err)
	}
	sb, err := ParseContent([]byte(singBoxJSON))
	if err != nil {
		t.Fatal(err)
	}

	want := Fingerprint(fromURI)
	if got := Fingerprint(clash.Items[0].Proxy); got != want {
		t.Errorf("clash fingerprint differs\n uri:   %#v\n clash: %#v", fromURI.Config, clash.Items[0].Proxy.Config)
	}
	if got := Fingerprint(sb.Items[1].Proxy); got != want {
		t.Errorf("sing-box fingerprint differs\n uri: %#v\n sb:  %#v", fromURI.Config, sb.Items[1].Proxy.Config)
	}
}
