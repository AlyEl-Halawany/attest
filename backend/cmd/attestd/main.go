// Command attestd is the HTTP API.
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AlyEl-Halawany/attest/backend/internal/app"
	"github.com/AlyEl-Halawany/attest/backend/internal/blob"
	"github.com/AlyEl-Halawany/attest/backend/internal/clock"
	"github.com/AlyEl-Halawany/attest/backend/internal/config"
	"github.com/AlyEl-Halawany/attest/backend/internal/infra/mongo"
	"github.com/AlyEl-Halawany/attest/backend/internal/token"
	attesthttp "github.com/AlyEl-Halawany/attest/backend/internal/transport/http"
)

func main() {
	if err := run(); err != nil {
		// The logger may not exist yet, so a plain message is the honest
		// fallback here.
		println("attestd: " + err.Error())
		os.Exit(1)
	}
}

func run() error {
	verifyReports := flag.Bool("report", false, "print the site compliance report and exit")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := cfg.Logger()
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	startupCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	db, err := mongo.Open(startupCtx, cfg.MongoURI, cfg.MongoDatabase)
	if err != nil {
		return err
	}
	defer db.Close(context.WithoutCancel(ctx))

	if err := db.EnsureIndexes(startupCtx); err != nil {
		return err
	}
	logger.Info("indexes ready")

	clk := clock.System{}
	store := db.Store()
	tokens := token.NewIssuer(cfg.TokenSecret, cfg.AccessTokenTTL, clk.Now)

	auth := app.NewAuthService(store, tokens, clk, cfg.AccessTokenTTL, cfg.RefreshTokenTTL)
	syncService := app.NewSyncService(db, store, clk)
	reports := app.NewReportService(store, clk)

	if *verifyReports {
		rows, err := reports.SiteCompliance(startupCtx, time.Time{})
		if err != nil {
			return err
		}
		for _, row := range rows {
			logger.Info("site compliance",
				"site", row.SiteName, "customer", row.Customer,
				"inspections", row.Inspections, "submitted", row.Submitted,
				"reviewed", row.Reviewed, "conflicts", row.OpenConflicts,
				"major", row.Major, "critical", row.Critical)
		}
		return nil
	}

	photoStore, err := blob.New(cfg.BlobDir)
	if err != nil {
		return err
	}

	server := attesthttp.NewServer(attesthttp.Deps{
		Auth:           auth,
		Sync:           syncService,
		Store:          store,
		Logger:         logger,
		Readiness:      db.Ping,
		MaxPhotoBytes:  cfg.MaxPhotoBytes,
		Photos:         photoStore,
		AllowedOrigins: cfg.AllowedOrigins,
		Reports:        reports,
	})

	logger.Info("http server listening", "addr", cfg.HTTPAddr)
	return server.Run(ctx, cfg.HTTPAddr, cfg.ShutdownGrace)
}
