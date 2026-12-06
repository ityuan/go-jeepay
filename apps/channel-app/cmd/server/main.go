package main

import (
	"log/slog"
	"os"

	"github.com/ityuan/go-jeepay/pkg/bootstrap"
)

func main() {
	if err := bootstrap.RunHTTP("channel-app", bootstrap.EnvPort("HTTP_PORT", 9219)); err != nil {
		slog.Error("channel-app stopped", "error", err)
		os.Exit(1)
	}
}
