// BerthPort 桌面端：在进程内启动 BerthPort 服务，窗口加载它的管理页面
package main

import (
	"context"
	"log"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"berthport/app"

	"github.com/egoist/mygo"
)

// 管理后台优先使用的端口，被占用时由系统分配
const preferredPort = 8686

func main() {
	cfg, err := app.LoadConfig("")
	if err != nil {
		log.Fatal(err)
	}
	// 桌面端只在本机提供管理页面
	cfg.Host = "127.0.0.1"
	cfg.Port = preferredPort
	if !portFree(cfg.Host, cfg.Port) {
		cfg.Port = 0
	}
	if os.Getenv("BERTHPORT_DATA_DIR") == "" {
		if dir, err := os.UserConfigDir(); err == nil {
			cfg.DataDir = filepath.Join(dir, "BerthPort")
			cfg.DBDSN = filepath.Join(cfg.DataDir, "berthport.db")
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- app.Run(ctx, cfg, func(addr string) { ready <- addr })
	}()

	// 退出前停止服务，释放内核占用的代理端口
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
		}
	})

	mygo.App.WhenReady(func() {
		var addr string
		select {
		case addr = <-ready:
		case err := <-done:
			log.Fatalf("start berthport: %v", err)
		}
		mygo.NewWindow(mygo.WindowOptions{
			Title:     "泊口 · BerthPort",
			Width:     1200,
			Height:    800,
			MinWidth:  800,
			MinHeight: 560,
			StateKey:  "main",
			URL:       "http://" + addr,
		})
		slog.Info("window opened", "url", "http://"+addr)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func portFree(host string, port int) bool {
	ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}
