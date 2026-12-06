package main

import (
	"log/slog"
	"os"

	"github.com/ityuan/go-jeepay/apps/admin-app/internal/server"
)

func main() {
	if err := server.Run(); err != nil {
		slog.Error("admin-app 启动失败", "error", err)
		os.Exit(1)
	}
}
