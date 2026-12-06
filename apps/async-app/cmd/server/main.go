package main

import (
	"log/slog"
	"os"

	"github.com/ityuan/go-jeepay/pkg/bootstrap"
)

func main() {
	if err := bootstrap.RunHTTP("async-app", bootstrap.EnvPort("HTTP_PORT", 9220)); err != nil {
		slog.Error("async-app stopped", "error", err)
		os.Exit(1)
	}
}
