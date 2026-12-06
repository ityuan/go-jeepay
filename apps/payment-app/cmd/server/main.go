package main

import (
	"log/slog"
	"os"

	"github.com/ityuan/go-jeepay/pkg/bootstrap"
)

func main() {
	if err := bootstrap.RunHTTP("payment-app", bootstrap.EnvPort("HTTP_PORT", 9216)); err != nil {
		slog.Error("payment-app stopped", "error", err)
		os.Exit(1)
	}
}
