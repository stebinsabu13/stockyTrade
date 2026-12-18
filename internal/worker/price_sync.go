package worker

import (
	"context"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stebinsabu13/stockyTrade/internal/service"
)

// PriceSyncer runs a single stock price synchronization pass.
type PriceSyncer interface {
	SyncPrices(ctx context.Context) (service.PriceSyncResult, error)
}

// PriceSyncWorker periodically invokes a PriceSyncer until its context is cancelled.
type PriceSyncWorker struct {
	syncer        PriceSyncer
	interval      time.Duration
	syncOnStartup bool
	log           *logrus.Logger
}

func NewPriceSyncWorker(
	syncer PriceSyncer,
	interval time.Duration,
	syncOnStartup bool,
	log *logrus.Logger,
) *PriceSyncWorker {
	if interval <= 0 {
		interval = time.Hour
	}
	return &PriceSyncWorker{
		syncer:        syncer,
		interval:      interval,
		syncOnStartup: syncOnStartup,
		log:           log,
	}
}

// Start runs the periodic stock price refresh loop until ctx is cancelled.
func (w *PriceSyncWorker) Start(ctx context.Context) {
	if w.syncer == nil {
		return
	}

	if w.syncOnStartup {
		w.runOnce(ctx)
	}

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.runOnce(ctx)
		}
	}
}

func (w *PriceSyncWorker) runOnce(ctx context.Context) {
	defer func() {
		if r := recover(); r != nil && w.log != nil {
			w.log.WithField("panic", r).Error("panic recovered in stock price sync worker")
		}
	}()

	if ctx.Err() != nil {
		return
	}

	if _, err := w.syncer.SyncPrices(ctx); err != nil && ctx.Err() == nil && w.log != nil {
		w.log.WithError(err).Error("scheduled stock price sync failed")
	}
}
