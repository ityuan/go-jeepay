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

// RunHTTP starts the go-zero HTTP server and registers process-level health routes.
// Readiness is process-only until dependency checks are wired by each application.
func RunHTTP(service string, port int) error {
	if service == "" {
		return errors.New("service name is required")
	}
	if port < 1 || port > 65535 {
		return fmt.Errorf("invalid HTTP port %d", port)
	}

	server, err := rest.NewServer(rest.RestConf{
		Name: service,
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
