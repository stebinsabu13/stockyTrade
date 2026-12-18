package main

import (
	"context"
	"errors"
	"net/http"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stebinsabu13/stockyTrade/internal/config"
	"github.com/stebinsabu13/stockyTrade/internal/db"
	"github.com/stebinsabu13/stockyTrade/internal/handler"
	"github.com/stebinsabu13/stockyTrade/internal/logger"
	"github.com/stebinsabu13/stockyTrade/internal/repository"
	"github.com/stebinsabu13/stockyTrade/internal/service"
	"github.com/stebinsabu13/stockyTrade/internal/worker"
)

func main() {
	cfg, err := config.LoadConfig()
	if err != nil {
		panic("failed to load config: " + err.Error())
	}

	log := logger.New(cfg.LogLevel)
	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	rootCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := db.InitDB(rootCtx, cfg)
	if err != nil {
		log.WithError(err).Fatal("failed to initialize db")
		return
	}

	rewardRepo := repository.NewRewardRepo()
	holdingRepo := repository.NewHoldingRepo()
	ledgerRepo := repository.NewLedgerRepo()
	stockRepo := repository.NewStockRepo()

	ledgerService := service.NewLedgerService(ledgerRepo)
	rewardService := service.NewRewardService(db, cfg, rewardRepo, holdingRepo, ledgerService)
	portfolioService := service.NewPortfolioService(db, cfg, rewardRepo, holdingRepo)

	priceProvider := service.NewRandomPriceProvider(cfg.PriceJitterPct)
	priceSyncService := service.NewPriceSyncService(db, cfg, stockRepo, priceProvider, log)
	priceSyncWorker := worker.NewPriceSyncWorker(
		priceSyncService,
		cfg.PriceRefreshInterval,
		cfg.PriceSyncOnStartup,
		log,
	)

	var workerWG sync.WaitGroup
	workerWG.Add(1)
	go func() {
		defer workerWG.Done()
		priceSyncWorker.Start(rootCtx)
	}()

	// HTTP Router
	router := handler.NewRouter(log, handler.Handlers{
		Reward:    handler.NewRewardHandler(rewardService, log),
		Portfolio: handler.NewPortfolioHandler(portfolioService, log),
	})

	srv := &http.Server{
		Addr:              ":" + cfg.ServerPort,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.WithField("port", cfg.ServerPort).Info("Stocky HTTP server listening")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.WithError(err).Fatal("HTTP server stopped unexpectedly")
		}
	}()

	<-rootCtx.Done()
	log.Info("shutdown signal received; draining connections")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.WithError(err).Error("forced HTTP server shutdown")
	}
	workerWG.Wait()
	log.Info("Stocky service shutdown complete")
}
