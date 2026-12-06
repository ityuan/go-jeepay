package main

import (
	"log/slog"
	"os"

	"github.com/ityuan/go-jeepay/pkg/bootstrap"
)

func main() {
	if err := bootstrap.RunHTTP("admin-app", bootstrap.EnvPort("HTTP_PORT", 9217)); err != nil {
		slog.Error("admin-app stopped", "error", err)
		os.Exit(1)
	}
}
