package bootstrap

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/zeromicro/go-zero/rest"
)

type healthResponse struct {
	Service string `json:"service"`
	Status  string `json:"status"`
}

// RunHTTP 启动 go-zero HTTP 服务并注册进程级健康检查路由。
// 各应用尚未接入依赖检查前，Readiness 仅表示进程已启动。
func RunHTTP(service string, port int) error {
	if service == "" {
		return errors.New("service name is required")
	}
	if port < 1 || port > 65535 {
		return fmt.Errorf("invalid HTTP port %d", port)
	}

	server, err := rest.NewServer(rest.RestConf{
		Host: "0.0.0.0",
		Port: port,
	})
	if err != nil {
		return fmt.Errorf("create %s HTTP server: %w", service, err)
	}
	defer server.Stop()

	handler := func(status string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_ = json.NewEncoder(w).Encode(healthResponse{Service: service, Status: status})
		}
	}
	server.AddRoutes([]rest.Route{
		{Method: http.MethodGet, Path: "/healthz", Handler: handler("ok")},
		{Method: http.MethodGet, Path: "/readyz", Handler: handler("ready")},
	})

	slog.Info("starting HTTP service", "service", service, "port", port)
	server.Start()
	return nil
}
