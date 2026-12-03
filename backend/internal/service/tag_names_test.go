package service

import (
	"sort"
	"testing"

	"berthport/internal/parser"
	"berthport/internal/store"
)

func nodeTagNames(t *testing.T, s *Service, id uint) []string {
	t.Helper()
	n, err := s.GetNode(id, false)
	mustOK(t, err)
	var names []string
	for _, tg := range n.Tags {
		names = append(names, tg.Name)
	}
	sort.Strings(names)
	return names
}

func tagCount(t *testing.T, s *Service) int64 {
	var c int64
	mustOK(t, s.db.Model(&store.Tag{}).Count(&c).Error)
	return c
}

func TestNodeTagNamesCreatedOnSave(t *testing.T) {
	s := newTestService(t)
	hk, err := s.CreateTag(TagInput{Name: "香港"})
	mustOK(t, err)

	in := NodeInput{Name: "A", Protocol: parser.ProtoTrojan, Server: "a.com", Port: 443, Config: map[string]any{"password": "p"},
		TagIDs: []uint{hk.ID}, TagNames: []string{"新标签", " 香港 ", "新标签", ""}}
	n, err := s.CreateNode(in)
	mustOK(t, err)
	if got := nodeTagNames(t, s, n.ID); len(got) != 2 || got[0] != "新标签" || got[1] != "香港" {
		t.Fatalf("tags = %v", got)
	}
	if tagCount(t, s) != 2 {
		t.Errorf("existing tag should be reused, count = %d", tagCount(t, s))
	}
	var created store.Tag
	mustOK(t, s.db.Where("name = ?", "新标签").First(&created).Error)
	if created.Color == "" {
		t.Error("new tag should get a color")
	}

	// 编辑：只传名称也会替换标签
	in.TagIDs, in.TagNames = nil, []string{"美国"}
	_, err = s.UpdateNode(n.ID, in)
	mustOK(t, err)
	if got := nodeTagNames(t, s, n.ID); len(got) != 1 || got[0] != "美国" {
		t.Errorf("after update tags = %v", got)
	}

	// 保存失败时不留下新建的标签
	before := tagCount(t, s)
	in.TagIDs, in.TagNames = []uint{9999}, []string{"不该创建"}
	if _, err := s.UpdateNode(n.ID, in); errKind(err) != KindInvalid {
		t.Fatalf("expected invalid tag error, got %v", err)
	}
	if tagCount(t, s) != before {
		t.Error("tag created although save failed")
	}
}

func TestImportTagNames(t *testing.T) {
	s := newTestService(t)
	preview, err := s.ParseImport([]byte("trojan://pw@a.com:443#A\ntrojan://pw@b.com:443#B"))
	mustOK(t, err)
	var proxies []*parser.Proxy
	for _, it := range preview.Items {
		proxies = append(proxies, it.Proxy)
	}
	_, err = s.CommitImport(ImportCommit{Proxies: proxies, TagNames: []string{"机场X"}})
	mustOK(t, err)
	for _, name := range []string{"A", "B"} {
		if got := nodeTagNames(t, s, nodeByName(t, s, name).ID); len(got) != 1 || got[0] != "机场X" {
			t.Errorf("%s tags = %v", name, got)
		}
	}
}
