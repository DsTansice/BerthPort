package api

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"berthport/internal/config"
	"berthport/internal/core"
	"berthport/internal/service"
	"berthport/internal/store"
)

func newTestServer(t *testing.T, desktop Desktop) (*httptest.Server, *service.Service, *core.Manager) {
	t.Helper()
	dir := t.TempDir()
	cfg := &config.Config{Host: "127.0.0.1", DataDir: dir, DBType: config.DBSQLite, DBDSN: dir + "/test.db"}
	db, err := store.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			sqlDB.Close()
		}
	})
	svc := service.New(db)
	// 未启动内核：只用到事件订阅和状态
	mgr := core.NewManager(nil, svc.BuildSnapshot)
	svc.SetCore(mgr)
	srv := httptest.NewServer(NewRouter(cfg, db, svc, nil, desktop))
	t.Cleanup(srv.Close)
	return srv, svc, mgr
}

// nextEvent 读取下一条 data 事件，跳过心跳注释和空行
func nextEvent(t *testing.T, r *bufio.Reader) core.Event {
	t.Helper()
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("read event: %v", err)
		}
		data, ok := strings.CutPrefix(strings.TrimRight(line, "\n"), "data: ")
		if !ok {
			continue
		}
		var ev core.Event
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			t.Fatalf("decode %q: %v", data, err)
		}
		return ev
	}
}

func TestEventsStream(t *testing.T) {
	srv, _, mgr := newTestServer(t, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/v1/events", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("content-type = %q", ct)
	}
	if res.Header.Get("X-Accel-Buffering") != "no" {
		t.Error("missing X-Accel-Buffering: no")
	}

	r := bufio.NewReader(res.Body)
	// 连接后先收到当前状态
	if ev := nextEvent(t, r); ev.Type != core.EventStatus {
		t.Fatalf("first event = %q, want %q", ev.Type, core.EventStatus)
	}

	// 之后实时收到日志
	mgr.Log("info", "hello stream")
	ev := nextEvent(t, r)
	if ev.Type != core.EventLog {
		t.Fatalf("event = %q, want %q", ev.Type, core.EventLog)
	}
	b, _ := json.Marshal(ev.Data)
	if !strings.Contains(string(b), "hello stream") {
		t.Errorf("log data = %s", b)
	}
}
