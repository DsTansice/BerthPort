package service

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"berthport/internal/parser"
	"berthport/internal/store"
)

func TestShareOriginalLink(t *testing.T) {
	s := newTestService(t)
	raw := "vless://11111111-2222-3333-4444-555555555555@h.com:443?type=ws&security=tls&path=%2Fray&sni=h.com#V"
	importLinks(t, s, raw, "trojan://pw@a.com:443#A")
	v := nodeByName(t, s, "V")

	uri, original, err := s.NodeShareURI(v.ID)
	mustOK(t, err)
	if !original || uri != raw {
		t.Fatalf("share = %q original=%v", uri, original)
	}

	// 原始链接不随节点列表返回
	page, err := s.ListNodes(NodeQuery{})
	mustOK(t, err)
	if strings.Contains(mustJSON(t, page), "11111111-2222") {
		t.Error("list should not expose raw link or uuid")
	}

	// 批量导出分享链接 / base64 也使用原始链接
	text, err := s.ExportNodes([]uint{v.ID}, ExportURI)
	mustOK(t, err)
	if text != raw {
		t.Errorf("export uri = %q", text)
	}

	// 只改名：原始链接保留
	n, _ := s.GetNode(v.ID, true)
	_, err = s.UpdateNode(v.ID, NodeInput{Name: "改名", Protocol: n.Protocol, Server: n.Server, Port: n.Port, Config: n.Config})
	mustOK(t, err)
	if _, original, _ := s.NodeShareURI(v.ID); !original {
		t.Error("rename should keep raw link")
	}

	// 修改配置：原始链接失效，改为由配置生成
	_, err = s.UpdateNode(v.ID, NodeInput{Name: "改名", Protocol: n.Protocol, Server: "new.com", Port: n.Port, Config: n.Config})
	mustOK(t, err)
	uri, original, err = s.NodeShareURI(v.ID)
	mustOK(t, err)
	if original || !strings.Contains(uri, "@new.com:443") {
		t.Errorf("after config change: %q original=%v", uri, original)
	}

	// 手动新建的节点没有原始链接
	m, err := s.CreateNode(NodeInput{Name: "M", Protocol: parser.ProtoTrojan, Server: "m.com", Port: 443, Config: map[string]any{"password": "p"}})
	mustOK(t, err)
	if _, original, _ := s.NodeShareURI(m.ID); original {
		t.Error("manual node has no raw link")
	}
}

func TestImportRejectsTamperedRaw(t *testing.T) {
	s := newTestService(t)
	p := &parser.Proxy{Name: "A", Protocol: parser.ProtoTrojan, Server: "a.com", Port: 443,
		Config: map[string]any{"password": "pw"}, Raw: "trojan://other@evil.com:443#A"}
	_, err := s.CommitImport(ImportCommit{Proxies: []*parser.Proxy{p}})
	mustOK(t, err)
	var n store.Node
	mustOK(t, s.db.Where("name = ?", "A").First(&n).Error)
	if n.RawURI != "" {
		t.Errorf("tampered raw saved: %q", n.RawURI)
	}
}

func TestSubscriptionKeepsRawLink(t *testing.T) {
	s := newTestService(t)
	fake := &fakeSub{}
	srv := httptest.NewServer(fake)
	defer srv.Close()

	raw := "trojan://pw@a.com:443?sni=a.com&allowInsecure=0#A"
	fake.set(raw)
	_, _, err := s.CreateSubscription(context.Background(), SubscriptionInput{Name: "S", URL: srv.URL})
	mustOK(t, err)
	a := nodeByName(t, s, "A")
	if uri, original, _ := s.NodeShareURI(a.ID); !original || uri != raw {
		t.Errorf("share = %q original=%v", uri, original)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	mustOK(t, err)
	return string(b)
}
