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

	"farmacia-inventario/backend/internal/config"
	"farmacia-inventario/backend/internal/db"
	"farmacia-inventario/backend/internal/events"
	httpapi "farmacia-inventario/backend/internal/http"
	"farmacia-inventario/backend/internal/repository"
	"farmacia-inventario/backend/internal/service"
)

func main() {
	bootstrapCI := flag.Int64("bootstrap-admin-ci", 0, "CI del jefe_almacen inicial (alternativa a BOOTSTRAP_ADMIN_CI)")
	bootstrapName := flag.String("bootstrap-admin-name", "", "Nombre del jefe_almacen inicial (alternativa a BOOTSTRAP_ADMIN_NAME)")
	bootstrapOnly := flag.Bool("bootstrap-only", false, "Ejecuta migraciones + bootstrap y termina sin iniciar el servidor")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		slog.Error("invalid configuration", "err", err)
		os.Exit(1)
	}
	if *bootstrapCI > 0 {
		cfg.BootstrapAdminCI = *bootstrapCI
	}
	if *bootstrapName != "" {
		cfg.BootstrapAdminName = *bootstrapName
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	database, err := db.Open(ctx, cfg.DBPath)
	if err != nil {
		slog.Error("failed to open sqlite database", "path", cfg.DBPath, "err", err)
		os.Exit(1)
	}
	defer func() {
		if closeErr := database.Close(); closeErr != nil {
			slog.Error("failed to close database", "err", closeErr)
		}
	}()

	if err := database.Migrate(ctx); err != nil {
		slog.Error("failed to run migrations", "err", err)
		os.Exit(1)
	}

	if cfg.BootstrapAdminCI > 0 {
		created, err := database.BootstrapAdmin(ctx, cfg.BootstrapAdminCI, cfg.BootstrapAdminName)
		if err != nil {
			slog.Error("failed to bootstrap admin", "err", err)
			os.Exit(1)
		}
		if created {
			slog.Info("bootstrap jefe_almacen created", "ci", cfg.BootstrapAdminCI, "nombre", cfg.BootstrapAdminName)
		} else {
			slog.Info("bootstrap jefe_almacen already exists", "ci", cfg.BootstrapAdminCI)
		}
	}

	if *bootstrapOnly {
		return
	}

	hub := events.NewHub()
	authRepo := repository.NewAuthRepository()
	userRepo := repository.NewUsuarioRepository()
	medRepo := repository.NewMedicamentoRepository()
	loteRepo := repository.NewLoteRepository()
	pedRepo := repository.NewPedidoRepository()
	regRepo := repository.NewRegistroRepository()
	auditRepo := repository.NewAuditRepository()

	authSvc := service.NewAuthService(database, authRepo, userRepo, hub, cfg.SessionTTL, cfg.SessionRefreshAfter)
	userSvc := service.NewUsuarioService(database, userRepo, authRepo, hub)
	medSvc := service.NewMedicamentoService(database, medRepo, hub)
	loteSvc := service.NewLoteService(database, loteRepo, medRepo, regRepo, hub)
	pedSvc := service.NewPedidoService(database, pedRepo, loteRepo, regRepo, hub)
	regSvc := service.NewRegistroService(database, regRepo, loteRepo, hub)
	exportSvc := service.NewExportService(database, loteRepo, regRepo)
	auditSvc := service.NewAuditService(database, auditRepo)
	limiter := service.NewRateLimiter(20, time.Minute)

	// Periodic session cleanup to keep SQLite tiny.
	go func() {
		if _, err := authSvc.CleanupExpiredSessions(ctx); err != nil {
			slog.Warn("initial session cleanup failed", "err", err)
		}
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if _, err := authSvc.CleanupExpiredSessions(ctx); err != nil {
					slog.Warn("scheduled session cleanup failed", "err", err)
				}
			}
		}
	}()

	router := httpapi.NewRouter(httpapi.Dependencies{
		Cfg:       cfg,
		DB:        database,
		Hub:       hub,
		AuthSvc:   authSvc,
		UserSvc:   userSvc,
		MedSvc:    medSvc,
		LoteSvc:   loteSvc,
		PedSvc:    pedSvc,
		RegSvc:    regSvc,
		ExportSvc: exportSvc,
		AuditSvc:  auditSvc,
		Limiter:   limiter,
	})

	srv := &http.Server{
		Addr:              cfg.BindAddr + ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      0, // Kept 0 for SSE streams; JSON routes set per-request deadlines.
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		slog.Info("server listening", "addr", srv.Addr, "db", cfg.DBPath, "static_dir", cfg.StaticDir)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("server crashed", "err", err)
			stop()
		}
	}()

	<-ctx.Done()
	slog.Info("shutting down gracefully")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("graceful shutdown failed", "err", err)
	}
}
