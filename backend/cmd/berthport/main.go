package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"berthport/app"
	"berthport/internal/config"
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

	cfg, err := app.LoadConfig(*configPath)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return app.Run(ctx, cfg, nil)
}
