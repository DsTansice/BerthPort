package core

import (
	"context"
	"fmt"
	"os"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	C "github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub/executor"
	mlog "github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel"
	"gopkg.in/yaml.v3"

	"berthport/internal/parser"
	"berthport/internal/store"
)

// Mihomo 进程内运行的 mihomo 内核。mihomo 使用全局状态，整个进程只能有一个实例
type Mihomo struct {
	mihomoCaps
	mu      sync.Mutex
	started bool
	owned   map[int]bool // 当前由 mihomo 监听的端口
	logStop chan struct{}
	onLog   atomic.Pointer[LogFunc]
}

var (
	mihomoOnce     sync.Once
	mihomoInstance *Mihomo
)

// mihomoEmptyConfig 不含任何节点和监听端口的配置。
// skip-auth-prefixes 为空：端口认证对本机连接同样生效（mihomo 默认对 127.0.0.1 跳过认证）
const mihomoEmptyConfig = "mode: rule\nskip-auth-prefixes: []\nrules: [\"MATCH,DIRECT\"]\n"

// NewMihomo homeDir 用于 mihomo 的缓存文件等运行时数据
func NewMihomo(homeDir string, onLog LogFunc) *Mihomo {
	mihomoOnce.Do(func() {
		_ = os.MkdirAll(homeDir, 0o755)
		C.SetHomeDir(homeDir)
		mihomoInstance = &Mihomo{owned: map[int]bool{}}
		// force=true 会改写 mihomo 的全局认证 / IP 过滤设置，而监听端口的协程会并发读取这些值；
		// 因此只在尚无任何监听端口时执行一次，之后的下发都使用 force=false
		if cfg, err := executor.ParseWithBytes([]byte(mihomoEmptyConfig)); err == nil {
			executor.ApplyConfig(cfg, true)
		}
	})
	mihomoInstance.onLog.Store(&onLog)
	return mihomoInstance
}

func (m *Mihomo) Kind() Kind { return KindMihomo }

// Version 取依赖中 mihomo 模块的版本；C.Version 只在 mihomo 自身构建时由 ldflags 注入
func (m *Mihomo) Version() string { return mihomoVersion }

var mihomoVersion = func() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, dep := range info.Deps {
			if dep.Path == "github.com/metacubex/mihomo" {
				if dep.Replace != nil {
					dep = dep.Replace
				}
				return strings.TrimPrefix(dep.Version, "v")
			}
		}
	}
	return C.Version
}()

func (m *Mihomo) Running() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.started
}

// BuildMihomoConfig 把 Snapshot 翻译为 mihomo 配置（YAML）
func BuildMihomoConfig(snap *Snapshot) ([]byte, error) {
	proxies := make([]map[string]any, 0, len(snap.Nodes))
	for _, n := range snap.Nodes {
		m := parser.ToClashMap(n.Proxy)
		m["name"] = NodeTag(n.ID)
		// 默认开启 UDP，便于通过 SOCKS5 端口转发 UDP
		if _, ok := m["udp"]; !ok {
			m["udp"] = true
		}
		proxies = append(proxies, m)
	}

	groups := make([]map[string]any, 0, len(snap.Groups))
	for _, g := range snap.Groups {
		members := make([]string, len(g.Members))
		for i, id := range g.Members {
			members[i] = NodeTag(id)
		}
		gm := map[string]any{"name": GroupTag(g.ID), "type": g.Strategy, "proxies": members}
		if g.Strategy != store.StrategySelect {
			gm["url"] = firstNonEmpty(g.TestURL, snap.TestURL)
			gm["interval"] = g.IntervalSec
			gm["lazy"] = false
		}
		if g.Strategy == store.StrategyURLTest {
			gm["tolerance"] = g.ToleranceMs
		}
		if g.Strategy == store.StrategyLoadBalance {
			gm["strategy"] = g.LBStrategy
		}
		groups = append(groups, gm)
	}

	listeners := make([]map[string]any, 0, len(snap.Ports))
	for _, p := range snap.Ports {
		l := map[string]any{
			"name": PortTag(p.Port), "type": "mixed", "listen": p.Listen,
			"port": p.Port, "proxy": p.Target, "udp": p.UDP,
		}
		if p.Username != "" || p.Password != "" {
			l["users"] = []map[string]string{{"username": p.Username, "password": p.Password}}
		}
		listeners = append(listeners, l)
	}

	cfg := map[string]any{
		"mode":         "rule",
		"log-level":    firstNonEmpty(snap.LogLevel, "info"),
		"ipv6":         true,
		"profile":      map[string]any{"store-selected": false, "store-fake-ip": false},
		"proxies":      proxies,
		"proxy-groups": groups,
		"listeners":    listeners,
		"rules":        []string{"MATCH,DIRECT"},
	}
	return yaml.Marshal(cfg)
}

func (m *Mihomo) Apply(ctx context.Context, snap *Snapshot) (map[uint]PortState, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	ports, states := precheckPorts(snap.Ports, m.owned)
	applied := *snap
	applied.Ports = ports

	buf, err := BuildMihomoConfig(&applied)
	if err != nil {
		return nil, err
	}
	cfg, err := executor.ParseWithBytes(buf)
	if err != nil {
		return nil, fmt.Errorf("mihomo 配置校验失败: %w", err)
	}

	if !m.started {
		m.startLogs()
	}
	executor.ApplyConfig(cfg, false)
	m.started = true

	// 恢复 select 分组的选择
	for _, g := range snap.Groups {
		if g.Strategy == store.StrategySelect && g.Selected != nil {
			_ = m.selectLocked(g.ID, *g.Selected)
		}
	}

	m.owned = verifyPorts(ports, states, 2*time.Second)
	return states, nil
}

func (m *Mihomo) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.started {
		return nil
	}
	// 应用空配置：关闭全部监听端口并释放节点
	cfg, err := executor.ParseWithBytes([]byte(mihomoEmptyConfig))
	if err != nil {
		return err
	}
	executor.ApplyConfig(cfg, false)
	m.started = false
	m.owned = map[int]bool{}
	if m.logStop != nil {
		close(m.logStop)
		m.logStop = nil
	}
	return nil
}

func (m *Mihomo) startLogs() {
	stop := make(chan struct{})
	m.logStop = stop
	sub := mlog.Subscribe()
	go func() {
		defer mlog.UnSubscribe(sub)
		for {
			select {
			case <-stop:
				return
			case ev, ok := <-sub:
				if !ok {
					return
				}
				if fn := m.onLog.Load(); fn != nil && *fn != nil {
					(*fn)(ev.LogLevel.String(), ev.Payload)
				}
			}
		}
	}()
}

func (m *Mihomo) TestDelay(ctx context.Context, nodeIDs []uint, url string, timeout time.Duration) map[uint]int {
	proxies := tunnel.Proxies()
	out := make(map[uint]int, len(nodeIDs))
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 16)
	for _, id := range nodeIDs {
		p, ok := proxies[NodeTag(id)]
		if !ok {
			mu.Lock()
			out[id] = -1
			mu.Unlock()
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(id uint, p C.Proxy) {
			defer func() { <-sem; wg.Done() }()
			tctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			delay := -1
			if d, err := p.URLTest(tctx, url, nil); err == nil {
				delay = int(d)
			}
			mu.Lock()
			out[id] = delay
			mu.Unlock()
		}(id, p)
	}
	wg.Wait()
	return out
}

func (m *Mihomo) SelectGroupNode(groupID, nodeID uint) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.selectLocked(groupID, nodeID)
}

func (m *Mihomo) selectLocked(groupID, nodeID uint) error {
	p, ok := tunnel.Proxies()[GroupTag(groupID)]
	if !ok {
		return fmt.Errorf("分组未加载到内核")
	}
	sel, ok := p.Adapter().(outboundgroup.SelectAble)
	if !ok {
		return fmt.Errorf("该分组不支持手动选择")
	}
	return sel.Set(NodeTag(nodeID))
}

func (m *Mihomo) GroupNow(groupID uint) (uint, bool) {
	p, ok := tunnel.Proxies()[GroupTag(groupID)]
	if !ok {
		return 0, false
	}
	g, ok := p.Adapter().(interface{ Now() string })
	if !ok {
		return 0, false
	}
	return parseNodeTag(g.Now())
}

func parseNodeTag(tag string) (uint, bool) {
	if !strings.HasPrefix(tag, "n") {
		return 0, false
	}
	var id uint
	if _, err := fmt.Sscanf(tag[1:], "%d", &id); err != nil {
		return 0, false
	}
	return id, true
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
