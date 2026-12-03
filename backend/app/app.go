// Package app 启动 BerthPort 服务（数据库、内核、调度、HTTP），供命令行和桌面端共用
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"time"

	"berthport/internal/api"
	"berthport/internal/config"
	"berthport/internal/core"
	"berthport/internal/service"
	"berthport/internal/store"
	"berthport/internal/web"
)

// Config 启动配置（字段说明见 internal/config）
type Config = config.Config

// LoadConfig 加载配置，规则见 config.Load；调用方可在 Run 之前修改返回值的字段
func LoadConfig(path string) (*Config, error) {
	return config.Load(path)
}

// Run 启动服务并阻塞到 ctx 取消或服务出错；开始监听后以实际地址（host:port）调用 onReady。
// cfg.Port 为 0 时使用系统分配的空闲端口
func Run(ctx context.Context, cfg *Config, onReady func(addr string)) error {
	if cfg.File != "" {
		slog.Info("config loaded", "file", cfg.File)
	}

	db, err := store.Open(cfg)
	if err != nil {
		return err
	}
	if sqlDB, err := db.DB(); err == nil {
		defer sqlDB.Close()
	}
	slog.Info("database ready", "type", cfg.DBType)

	if !cfg.IsLocalOnly() {
		slog.Warn("admin panel is exposed beyond localhost, make sure an admin password is set", "host", cfg.Host)
	}

	webFS := web.FS()
	if webFS == nil {
		slog.Info("frontend not embedded, serving API only")
	}

	// 先监听，端口为 0 时才能知道实际端口并在分配节点端口时避开
	ln, err := net.Listen("tcp", cfg.Addr())
	if err != nil {
		return err
	}
	defer ln.Close()
	addr := ln.Addr().(*net.TCPAddr)
	cfg.Port = addr.Port

	svc := service.New(db)
	svc.ReservePorts(cfg.Port)
	if o := cfg.SettingOverrides(); len(o) > 0 {
		if err := svc.UpdateSettings(o); err != nil {
			return fmt.Errorf("apply settings from config: %w", err)
		}
		slog.Info("settings overridden by config", "settings", o)
	}
	if cfg.FrontendPort > 0 {
		svc.ReservePorts(cfg.FrontendPort)
	}
	if pw := cfg.AdminPassword; pw != "" && !svc.PasswordEnabled() {
		if err := svc.SetPassword("", pw); err != nil {
			return fmt.Errorf("BERTHPORT_ADMIN_PASSWORD: %w", err)
		}
		slog.Info("admin password initialized from environment")
	}

	// 内核日志的接收方；工厂函数在 Manager 创建前定义，因此通过变量转发
	var mgr *core.Manager
	mgrLog := func(level, msg string) {
		if mgr != nil {
			mgr.Log(level, msg)
		}
	}
	mgr = core.NewManager(func(kind core.Kind) (core.Core, error) {
		if kind == core.KindSingBox {
			return core.NewSingBox(ctx, svc.SingBoxPath(), filepath.Join(cfg.DataDir, "sing-box"), mgrLog)
		}
		return core.NewMihomo(filepath.Join(cfg.DataDir, "mihomo"), mgrLog), nil
	}, svc.BuildSnapshot)
	svc.SetCore(mgr)

	kind := svc.CoreKindSetting()
	if err := mgr.Start(ctx, kind); err != nil {
		slog.Error("start core failed", "kind", kind, "err", err)
		if kind != core.KindMihomo {
			slog.Warn("falling back to mihomo")
			if err := mgr.Start(ctx, core.KindMihomo); err != nil {
				slog.Error("start mihomo failed", "err", err)
			}
		}
	}
	coreDone := make(chan struct{})
	go func() {
		mgr.Run(ctx)
		close(coreDone)
	}()

	go svc.RunScheduler(ctx)

	srv := &http.Server{
		Handler:           api.NewRouter(cfg, db, svc, webFS),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()
	listenAddr := cfg.Addr()
	slog.Info("berthport listening", "addr", "http://"+listenAddr, "version", api.Version)
	if onReady != nil {
		onReady(listenAddr)
	}

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err = srv.Shutdown(shutdownCtx)
	// 等待内核停止（sing-box 子进程需要退出）
	select {
	case <-coreDone:
	case <-shutdownCtx.Done():
	}
	return err
}
