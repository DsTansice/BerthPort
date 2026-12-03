// BerthPort 桌面端：在进程内启动 BerthPort 服务，窗口加载它的管理页面；
// 关闭窗口时缩到托盘，代理端口继续可用，从托盘或菜单退出时才停止服务
package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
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

//go:embed resources/tray.png
var trayIcon []byte

// 正式版管理后台优先使用的端口，被占用时由系统分配
const preferredPort = 8686

// 退出时等待服务停止的最长时间
const stopTimeout = 10 * time.Second

func main() {
	dev := mygo.IsDev()
	cfg, err := loadConfig(dev)

	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	done := make(chan error, 1)
	if err == nil {
		go func() {
			done <- app.Run(ctx, cfg, func(addr string) { ready <- addr })
		}()
	} else {
		done <- err
	}

	var win *mygo.Window
	var quitting bool
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		quitting = true
		// 停止服务，释放内核占用的代理端口
		cancel()
		select {
		case <-done:
		case <-time.After(stopTimeout):
			slog.Warn("berthport did not stop in time")
		}
	})
	mygo.App.OnQuitCanceled(func() { quitting = false })
	// 点击 Dock 图标（macOS）时重新显示窗口
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if win != nil && !hasVisibleWindows {
			win.Show()
		}
	})

	mygo.App.WhenReady(func() {
		var addr string
		select {
		case addr = <-ready:
		case err := <-done:
			mygo.Dialog.Error("泊口启动失败", startError(err))
			mygo.App.Quit()
			return
		}

		url := "http://" + addr
		// 开发时加载 devUrl（Vite 开发服务器），/api 由 Vite 转发到 addr
		if dev {
			url = "/"
		}
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "泊口 · BerthPort",
			Width:     1200,
			Height:    800,
			MinWidth:  800,
			MinHeight: 560,
			StateKey:  "main",
			URL:       url,
		})
		// 关闭窗口只是隐藏，内核继续运行
		win.OnClose(func(e *mygo.CloseEvent) {
			if !quitting {
				e.PreventDefault()
				win.Hide()
			}
		})
		show := func() {
			win.Show()
			win.Focus()
		}
		if _, err := newTray(addr, show); err != nil {
			slog.Warn("create tray icon failed", "err", err)
		}
		slog.Info("window opened", "url", url, "backend", "http://"+addr)
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// loadConfig 读取配置并调整为桌面端：只监听本机；正式版数据放在系统用户配置目录，端口被占用时自动换一个
func loadConfig(dev bool) (*app.Config, error) {
	path := ""
	// mygo dev 在 desktop 目录启动应用，与 Vite 一样读取项目根目录的 .env
	if dev && os.Getenv("BERTHPORT_CONFIG") == "" {
		if _, err := os.Stat("../.env"); err == nil {
			path = "../.env"
		}
	}
	cfg, err := app.LoadConfig(path)
	if err != nil {
		return nil, err
	}
	cfg.Host = "127.0.0.1"
	// 开发时端口必须与 Vite 的转发目标一致，被占用时直接报错
	if dev {
		return cfg, nil
	}

	cfg.Port = preferredPort
	if !portFree(cfg.Host, cfg.Port) {
		cfg.Port = 0
	}
	if os.Getenv("BERTHPORT_DATA_DIR") == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return nil, fmt.Errorf("locate user config dir: %w", err)
		}
		defaultDSN := filepath.Join(cfg.DataDir, "berthport.db")
		cfg.DataDir = filepath.Join(dir, "BerthPort")
		// 只调整默认的 SQLite 路径，不改用户配置的数据库
		if cfg.DBType == "sqlite" && cfg.DBDSN == defaultDSN {
			cfg.DBDSN = filepath.Join(cfg.DataDir, "berthport.db")
		}
	}
	return cfg, nil
}

func newTray(addr string, show func()) (*mygo.Tray, error) {
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "打开泊口", Click: func(*mygo.MenuItem, *mygo.Window) { show() }},
		{Label: "在浏览器中打开", Click: func(*mygo.MenuItem, *mygo.Window) {
			if err := mygo.Shell.OpenExternal("http://" + addr); err != nil {
				slog.Warn("open browser failed", "err", err)
			}
		}},
		mygo.Separator(),
		{Label: "退出泊口", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
	})
	return mygo.NewTray(mygo.TrayOptions{
		ID:             "main",
		Icon:           trayIcon,
		IconIsTemplate: true,
		ToolTip:        "泊口 · BerthPort（" + addr + "）",
		Menu:           menu,
	})
}

func startError(err error) string {
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Op == "listen" {
		return fmt.Sprintf("管理端口被占用：%v\n\n请关闭占用该端口的程序（例如正在运行的 make dev）后重试。", err)
	}
	return err.Error()
}

func portFree(host string, port int) bool {
	ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}
