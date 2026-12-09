package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"cxcopilot/internal/api"
	"cxcopilot/internal/copilot"
	"cxcopilot/internal/domain"
	"cxcopilot/internal/tools"
)

func main() {
	r := tools.NewRegistry(domain.NewStore(), nil)
	planner, err := copilot.PlannerFromEnv(r)
	if err != nil {
		slog.Error("configuração do planner", "error", err)
		os.Exit(1)
	}
	app := &api.Server{Registry: r, Copilot: &copilot.Copilot{Registry: r, Planner: planner, MaxSteps: 4}}
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	server := &http.Server{Addr: addr, Handler: app.Handler(), ReadHeaderTimeout: 5 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			slog.Error("shutdown", "error", err)
		}
	}()
	slog.Info("servidor iniciado", "address", server.Addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("servidor", "error", err)
		os.Exit(1)
	}
}
