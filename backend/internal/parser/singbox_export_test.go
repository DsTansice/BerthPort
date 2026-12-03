package parser

import (
	"strings"
	"testing"
)

// 导出为 sing-box outbound 再读回，指纹应保持不变
func TestToSingBoxRoundTrip(t *testing.T) {
	for _, tc := range uriCases(t) {
		t.Run(tc.name, func(t *testing.T) {
			p, err := ParseURI(tc.link)
			if err != nil {
				t.Fatal(err)
			}
			ob, err := ToSingBox(p, "x")
			if p.Protocol == ProtoSSR {
				if err == nil {
					t.Fatal("SSR should be rejected for sing-box")
				}
				return
			}
			if err != nil {
				t.Fatalf("ToSingBox: %v", err)
			}
			back, err := FromSingBox(ob)
			if err != nil {
				t.Fatalf("FromSingBox(%v): %v", ob, err)
			}
			if Fingerprint(p) != Fingerprint(back) {
				t.Errorf("fingerprint changed\n before: %#v\n after:  %#v\n outbound: %#v", p.Config, back.Config, ob)
			}
		})
	}
}

func TestToSingBoxUnsupported(t *testing.T) {
	cases := map[string]*Proxy{
		"tuic v4":       {Protocol: ProtoTUIC, Server: "a", Port: 1, Config: map[string]any{"token": "t"}},
		"hy1 faketcp":   {Protocol: ProtoHysteria, Server: "a", Port: 1, Config: map[string]any{"protocol": "faketcp"}},
		"tcp http mask": {Protocol: ProtoVMess, Server: "a", Port: 1, Config: map[string]any{"uuid": "u", "network": "http"}},
	}
	for name, p := range cases {
		if _, err := ToSingBox(p, "x"); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestSingBoxPortRanges(t *testing.T) {
	got := strings.Join(sbPortRanges("443,20000-30000"), " ")
	if got != "443:443 20000:30000" {
		t.Errorf("got %s", got)
	}
	if leadingInt("100 Mbps") != 100 || leadingInt("") != 0 {
		t.Error("leadingInt")
	}
}
