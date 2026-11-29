package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kuangjm123/AIGate/internal/gateway/server"
	"github.com/kuangjm123/AIGate/internal/hub/consoleauth"
	"github.com/kuangjm123/AIGate/internal/hub/consoleweb"
	"github.com/kuangjm123/AIGate/internal/hub/control"
	"github.com/kuangjm123/AIGate/internal/hub/identity"
	"github.com/kuangjm123/AIGate/internal/hub/settings"
	"github.com/kuangjm123/AIGate/internal/hub/tenant"
	"github.com/kuangjm123/AIGate/internal/platform/postgres"
)

func main() {
	if err := run(os.Args[1:]); err != nil && !errors.Is(err, flag.ErrHelp) {
		slog.Error("hub exited with error", "err", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	s, err := settings.Load(args)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.Open(ctx, s.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := postgres.Migrate(ctx, pool); err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              s.ListenAddr,
		Handler:           handlerFor(s, pool),
		ReadHeaderTimeout: 10 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		slog.Info("hub listening", "role", s.Role, "addr", s.ListenAddr, "env", s.Env)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
		slog.Info("hub shutting down", "role", s.Role)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func handlerFor(s settings.Settings, pool *pgxpool.Pool) http.Handler {
	if s.Role == settings.RoleGateway {
		return server.NewHandler()
	}

	tokens := identity.NewTokenIssuer([]byte(s.JWTSecret), 15*time.Minute)
	users := identity.NewService(
		identity.NewPostgresStore(pool),
		identity.NewPostgresSessionStore(pool),
		tokens,
		s.DevAutoVerify(),
	)
	console := consoleauth.New(users, consoleauth.NewPostgresStore(pool))
	tenants := tenant.New(tenant.NewPostgresStore(pool))

	return control.NewHandler(control.Deps{
		Identity:      users,
		Console:       console,
		Tenant:        tenants,
		ConsoleOrigin: s.ConsoleOrigin,
		SecureCookies: s.SecureCookies(),
		ConsoleUI:     consoleweb.NewHandler(),
	})
}
