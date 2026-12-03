package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"berthport/internal/api"
	"berthport/internal/config"
	"berthport/internal/core"
	"berthport/internal/service"
	"berthport/internal/store"
	"berthport/internal/web"
)

func main() {
	if err := run(); err != nil {
		slog.Error("berthport exited", "err", err)
		os.Exit(1)
	}
}

func run() error {
	configPath := flag.String("config", "", "配置文件路径（KEY=VALUE 格式），默认读取当前目录或程序所在目录的 "+config.DefaultFile)
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		return err
	}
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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

	mgr := core.NewManager(func(kind core.Kind) (core.Core, error) {
		if kind == core.KindSingBox {
			return core.NewSingBox(ctx, svc.SingBoxPath(), filepath.Join(cfg.DataDir, "sing-box"), mgrLog)
		}
		return core.NewMihomo(filepath.Join(cfg.DataDir, "mihomo"), mgrLog), nil
	}, svc.BuildSnapshot)
	logTarget = mgr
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
		Addr:              cfg.Addr(),
		Handler:           api.NewRouter(cfg, db, svc, webFS),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("berthport listening", "addr", "http://"+cfg.Addr(), "version", api.Version)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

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

// logTarget 内核日志的接收方；工厂函数在 Manager 创建前定义，因此通过包级变量转发
var logTarget *core.Manager

func mgrLog(level, msg string) {
	if logTarget != nil {
		logTarget.Log(level, msg)
	}
}
