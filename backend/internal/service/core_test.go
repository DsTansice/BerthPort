package service

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"berthport/internal/core"
	"berthport/internal/store"
)

func boolPtr(b bool) *bool { return &b }

func TestBuildSnapshot(t *testing.T) {
	s := newTestService(t)
	ssr := "ssr://" + b64url("1.2.3.4:8989:origin:aes-128-ctr:plain:"+b64url("pw")+"/?remarks="+b64url("SSR"))
	importLinks(t, s, "trojan://pw@a.com:443#A", "trojan://pw@b.com:443#B", "trojan://pw@c.com:443#C", ssr)
	a, b, c, r := nodeByName(t, s, "A"), nodeByName(t, s, "B"), nodeByName(t, s, "C"), nodeByName(t, s, "SSR")
	mustOK(t, s.BatchNodes(NodeBatch{IDs: []uint{b.ID}, Action: BatchDisable}))
	mustOK(t, s.db.Model(&store.Node{}).Where("id = ?", c.ID).Update("status", store.NodeStatusStale).Error)

	gSel, _ := s.CreateGroup(GroupInput{Name: "sel", Strategy: store.StrategySelect, NodeIDs: []uint{a.ID, r.ID}})
	gLB, _ := s.CreateGroup(GroupInput{Name: "lb", Strategy: store.StrategyLoadBalance, NodeIDs: []uint{a.ID}})
	gEmpty, _ := s.CreateGroup(GroupInput{Name: "empty", Strategy: store.StrategySelect, NodeIDs: []uint{b.ID}})
	mustOK(t, s.SelectGroupNode(gSel.ID, r.ID))

	ports := []store.PortBinding{
		{Port: 30001, TargetType: store.TargetNode, TargetID: a.ID, Enabled: true},
		{Port: 30002, TargetType: store.TargetNode, TargetID: b.ID, Enabled: true},
		{Port: 30003, TargetType: store.TargetNode, TargetID: c.ID, Enabled: true},
		{Port: 30004, TargetType: store.TargetNode, TargetID: r.ID, Enabled: true},
		{Port: 30005, TargetType: store.TargetGroup, TargetID: gSel.ID, Enabled: true},
		{Port: 30006, TargetType: store.TargetGroup, TargetID: gLB.ID, Enabled: true},
		{Port: 30007, TargetType: store.TargetGroup, TargetID: gEmpty.ID, Enabled: true},
		{Port: 30008, TargetType: store.TargetNode, TargetID: a.ID, Enabled: false},
		{Port: 30009, TargetType: store.TargetNode, TargetID: a.ID, Enabled: true, ListenLAN: boolPtr(true)},
		{Port: 30010, TargetType: store.TargetNode, TargetID: a.ID, Enabled: true, ListenLAN: boolPtr(true), AuthUser: "u", AuthPass: "p"},
	}
	mustOK(t, s.db.Create(&ports).Error)
	byPort := func(pre map[uint]core.PortState, port int) core.PortState {
		for _, p := range ports {
			if p.Port == port {
				return pre[p.ID]
			}
		}
		return core.PortState{}
	}

	// mihomo：SSR 和 load-balance 都支持
	snap, pre, err := s.BuildSnapshot(core.CapabilitiesOf(core.KindMihomo))
	mustOK(t, err)
	if len(snap.Nodes) != 2 { // A、SSR
		t.Errorf("mihomo nodes = %d", len(snap.Nodes))
	}
	if len(snap.Groups) != 2 { // sel、lb
		t.Errorf("mihomo groups = %d", len(snap.Groups))
	}
	if len(snap.Ports) != 5 { // 30001 30004 30005 30006 30010
		t.Errorf("mihomo ports = %+v", snap.Ports)
	}
	for port, want := range map[int]string{30002: "节点已停用", 30003: "节点已失效（订阅中已不存在）", 30007: "分组没有可用的节点", 30009: "开放局域网的端口必须设置用户名和密码"} {
		if st := byPort(pre, port); st.State != core.PortError || st.Error != want {
			t.Errorf("port %d: %+v, want %q", port, st, want)
		}
	}
	if st := byPort(pre, 30008); st.State != core.PortDisabled {
		t.Errorf("30008 should be disabled: %+v", st)
	}
	for _, p := range snap.Ports {
		if p.Port == 30010 && p.Listen != "0.0.0.0" {
			t.Errorf("LAN port listen = %s", p.Listen)
		}
		if p.Port == 30001 && p.Listen != "127.0.0.1" {
			t.Errorf("local port listen = %s", p.Listen)
		}
	}

	// sing-box：SSR 不支持 → 节点端口报错、分组只剩 A 且选中项被清除；load-balance 分组不可用
	snap, pre, err = s.BuildSnapshot(core.CapabilitiesOf(core.KindSingBox))
	mustOK(t, err)
	if len(snap.Nodes) != 1 || len(snap.Groups) != 1 || snap.Groups[0].Selected != nil {
		t.Errorf("sing-box snapshot nodes=%d groups=%+v", len(snap.Nodes), snap.Groups)
	}
	if st := byPort(pre, 30004); st.Error != "当前内核不支持该协议: ssr" {
		t.Errorf("30004 = %+v", st)
	}
	if st := byPort(pre, 30006); st.Error != "当前内核不支持该分组策略: load-balance" {
		t.Errorf("30006 = %+v", st)
	}

	report, err := s.CoreCompat(core.CapabilitiesOf(core.KindSingBox), core.KindSingBox)
	mustOK(t, err)
	if len(report.UnsupportedNodes) != 1 || len(report.DisabledGroups) != 1 || len(report.AffectedPorts) != 2 {
		t.Errorf("compat = %+v", report)
	}
}

func TestPortAllocation(t *testing.T) {
	s := newTestService(t)
	importLinks(t, s, "trojan://pw@a.com:443#A", "trojan://pw@b.com:443#B")
	a, b := nodeByName(t, s, "A"), nodeByName(t, s, "B")

	base := freeBlock(t, 6)
	mustOK(t, s.UpdateSettings(map[string]any{SetPortRange: []int{base, base + 5}}))
	s.ReservePorts(base + 5)

	// 随机分配落在范围内，且避开保留端口
	for range 3 {
		v, err := s.CreatePort(PortInput{TargetType: store.TargetNode, TargetID: a.ID})
		mustOK(t, err)
		if v.Port < base || v.Port >= base+5 {
			t.Fatalf("random port %d out of range", v.Port)
		}
	}

	// 手动指定：重复、保留、越界、目标不存在
	ports, _ := s.ListPorts()
	if _, err := s.CreatePort(PortInput{Port: ports[0].Port, TargetType: store.TargetNode, TargetID: a.ID}); errKind(err) != KindConflict {
		t.Errorf("duplicate port: %v", err)
	}
	if _, err := s.CreatePort(PortInput{Port: base + 5, TargetType: store.TargetNode, TargetID: a.ID}); errKind(err) != KindConflict {
		t.Errorf("reserved port: %v", err)
	}
	if _, err := s.CreatePort(PortInput{Port: 80, TargetType: store.TargetNode, TargetID: a.ID}); errKind(err) != KindInvalid {
		t.Errorf("privileged port: %v", err)
	}
	if _, err := s.CreatePort(PortInput{TargetType: store.TargetGroup, TargetID: 999}); errKind(err) != KindNotFound {
		t.Errorf("missing target: %v", err)
	}

	// 系统中被其他程序占用的端口
	busy, err := net.Listen("tcp", "0.0.0.0:0")
	mustOK(t, err)
	defer busy.Close()
	if _, err := s.CreatePort(PortInput{Port: busy.Addr().(*net.TCPAddr).Port, TargetType: store.TargetNode, TargetID: a.ID}); errKind(err) != KindConflict {
		t.Errorf("busy port: %v", err)
	}

	// 开放局域网必须设置认证；密码回传打码值时保持不变
	if _, err := s.CreatePort(PortInput{TargetType: store.TargetNode, TargetID: b.ID, ListenLAN: boolPtr(true)}); errKind(err) != KindInvalid {
		t.Errorf("LAN without auth: %v", err)
	}
	v, err := s.CreatePort(PortInput{TargetType: store.TargetNode, TargetID: b.ID, ListenLAN: boolPtr(true), AuthUser: "u", AuthPass: "secret"})
	mustOK(t, err)
	if v.AuthPass != MaskValue || v.ProxyHTTP != "http://u:secret@127.0.0.1:"+strconv.Itoa(v.Port) {
		t.Errorf("view: pass=%q http=%q", v.AuthPass, v.ProxyHTTP)
	}
	v2, err := s.UpdatePort(v.ID, PortInput{Port: v.Port, TargetType: store.TargetNode, TargetID: a.ID, ListenLAN: boolPtr(true), AuthUser: "u", AuthPass: MaskValue})
	mustOK(t, err)
	var saved store.PortBinding
	s.db.First(&saved, v2.ID)
	if saved.AuthPass != "secret" || saved.TargetID != a.ID {
		t.Errorf("after update: %+v", saved)
	}

	// 范围内 5 个可用端口（第 6 个保留）已用掉 4 个，再分配 1 个后用尽
	_, err = s.CreatePort(PortInput{TargetType: store.TargetNode, TargetID: a.ID})
	mustOK(t, err)
	if _, err := s.SuggestPort(nil); errKind(err) != KindConflict {
		t.Errorf("range exhausted: %v", err)
	}
}

func TestBatchCreatePortsSequential(t *testing.T) {
	s := newTestService(t)
	importLinks(t, s, "trojan://pw@a.com:443#A", "trojan://pw@b.com:443#B", "trojan://pw@c.com:443#C")
	var ids []uint
	for _, n := range []string{"A", "B", "C"} {
		ids = append(ids, nodeByName(t, s, n).ID)
	}

	start := freeBlock(t, 5)
	busy, err := net.Listen("tcp", "0.0.0.0:"+strconv.Itoa(start+1))
	mustOK(t, err)
	defer busy.Close()

	views, err := s.BatchCreatePorts(PortBatchCreate{TargetType: store.TargetNode, TargetIDs: ids, Mode: "sequential", StartPort: start})
	mustOK(t, err)
	got := []int{views[0].Port, views[1].Port, views[2].Port}
	if got[0] != start || got[1] != start+2 || got[2] != start+3 {
		t.Errorf("sequential ports = %v (start %d, %d busy)", got, start, start+1)
	}
}

// freeBlock 找一段连续的空闲端口
func freeBlock(t *testing.T, n int) int {
	t.Helper()
	for base := 41000; base < 60000; base += 50 {
		ok := true
		for p := base; p < base+n; p++ {
			if !portFree(p) {
				ok = false
				break
			}
		}
		if ok {
			return base
		}
	}
	t.Fatal("no free port block")
	return 0
}

// ---------- 全链路：数据库 → Snapshot → mihomo → 实际转发 ----------

type connectProxy struct{ hits atomic.Int32 }

func (p *connectProxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.hits.Add(1)
	upstream, err := net.Dial("tcp", r.Host)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	conn, _, _ := w.(http.Hijacker).Hijack()
	conn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n"))
	go func() { io.Copy(upstream, conn); upstream.Close() }()
	io.Copy(conn, upstream)
	conn.Close()
}

func TestFullChainWithMihomo(t *testing.T) {
	s := newTestService(t)
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) }))
	defer target.Close()
	upA, upB := &connectProxy{}, &connectProxy{}
	srvA, srvB := httptest.NewServer(upA), httptest.NewServer(upB)
	defer srvA.Close()
	defer srvB.Close()

	ua, _ := url.Parse(srvA.URL)
	ub, _ := url.Parse(srvB.URL)
	importLinks(t, s, "http://"+ua.Host+"#UpA", "http://"+ub.Host+"#UpB")
	a, b := nodeByName(t, s, "UpA"), nodeByName(t, s, "UpB")
	mustOK(t, s.UpdateSettings(map[string]any{SetTestURL: target.URL, SetCoreLogLevel: "warning"}))

	mgr := core.NewManager(func(core.Kind) (core.Core, error) {
		return core.NewMihomo(t.TempDir(), nil), nil
	}, s.BuildSnapshot)
	s.SetCore(mgr)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mustOK(t, mgr.Start(ctx, core.KindMihomo))
	defer mgr.Core().Stop()
	go mgr.Run(ctx)

	g, err := s.CreateGroup(GroupInput{Name: "G", Strategy: store.StrategySelect, NodeIDs: []uint{a.ID, b.ID}})
	mustOK(t, err)
	port, err := s.CreatePort(PortInput{TargetType: store.TargetGroup, TargetID: g.ID})
	mustOK(t, err)

	// 等待防抖后的异步下发
	waitFor(t, func() bool {
		v, _ := s.GetPort(port.ID)
		return v.Status.State == core.PortRunning
	})

	res, err := s.TestPort(ctx, port.ID)
	mustOK(t, err)
	if !res.OK || upA.hits.Load() == 0 {
		t.Fatalf("port test = %+v, hits A=%d", res, upA.hits.Load())
	}

	// 切换分组节点立即生效，无需重新下发
	mustOK(t, s.SelectGroupNode(g.ID, b.ID))
	if res, _ := s.TestPort(ctx, port.ID); !res.OK || upB.hits.Load() == 0 {
		t.Fatalf("after select: %+v hits B=%d", res, upB.hits.Load())
	}
	view, _ := s.GetPort(port.ID)
	if view.GroupNowNodeName != "UpB" {
		t.Errorf("group now = %q", view.GroupNowNodeName)
	}

	// 延迟测试结果写入数据库
	delays, err := s.TestNodesDelay(ctx, []uint{a.ID, b.ID})
	mustOK(t, err)
	if delays[a.ID] < 0 {
		t.Errorf("delays = %v", delays)
	}
	n, _ := s.GetNode(a.ID, false)
	if n.LastDelayMs == nil || n.LastTestedAt == nil {
		t.Error("delay not saved")
	}

	// 停用端口后异步下发，端口关闭
	mustOK(t, s.SetPortsEnabled([]uint{port.ID}, false))
	waitFor(t, func() bool {
		v, _ := s.GetPort(port.ID)
		return v.Status.State == core.PortDisabled
	})
	if res, _ := s.TestPort(ctx, port.ID); res.OK {
		t.Error("disabled port should not work")
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(50 * time.Millisecond)
	}
}
