package web

import (
	"embed"
	"io/fs"
)

// dist 由 make build 从 frontend/dist 复制而来；开发模式下只有 .gitkeep
//
//go:embed all:dist
var dist embed.FS

// FS 返回前端构建产物；未构建前端时返回 nil
func FS() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil
	}
	if _, err := fs.Stat(sub, "index.html"); err != nil {
		return nil
	}
	return sub
}
