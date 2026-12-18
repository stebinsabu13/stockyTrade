package service

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stebinsabu13/stockyTrade/internal/config"
	"github.com/stebinsabu13/stockyTrade/internal/logger"
	"github.com/stebinsabu13/stockyTrade/internal/repository"
	"gorm.io/gorm"
)

const (
	defaultPriceSyncTimeout       = 30 * time.Second
	priceSyncLockID         int64 = 78625002
)

// PriceSyncService refreshes tracked stock prices from a StockPriceProvider.
type PriceSyncService struct {
	pool      *gorm.DB
	cfg       *config.Config
	stockRepo *repository.StockRepo
	provider  StockPriceProvider
	log       *logrus.Logger
}

func NewPriceSyncService(
	pool *gorm.DB,
	cfg *config.Config,
	stockRepo *repository.StockRepo,
	provider StockPriceProvider,
	log *logrus.Logger,
) *PriceSyncService {
	return &PriceSyncService{
		pool:      pool,
		cfg:       cfg,
		stockRepo: stockRepo,
		provider:  provider,
		log:       log,
	}
}

// SyncPrices fetches latest prices for all tracked stocks and updates them atomically.
func (s *PriceSyncService) SyncPrices(ctx context.Context) error {
	if s.pool == nil || s.stockRepo == nil || s.provider == nil {
		return fmt.Errorf("price sync service dependencies are not fully initialized")
	}

	started := time.Now()
	runCtx, cancel := context.WithTimeout(ctx, s.syncTimeout())
	defer cancel()

	stocks, err := s.stockRepo.ListAll(runCtx, s.pool)
	if err != nil {
		return err
	}
	if len(stocks) == 0 {
		return nil
	}

	quotes, err := s.provider.FetchLatestPrices(runCtx, stocks)
	if err != nil {
		return fmt.Errorf("fetch stock prices: %w", err)
	}

	updates, err := validatePriceQuotes(quotes)
	if err != nil {
		return err
	}

	now := s.now()
	var (
		updatedCount int
		skipped      bool
	)

	err = s.pool.WithContext(runCtx).Transaction(func(tx *gorm.DB) error {
		var locked bool
		if lockErr := tx.Raw("SELECT pg_try_advisory_xact_lock(?)", priceSyncLockID).Scan(&locked).Error; lockErr != nil {
			return fmt.Errorf("acquire price sync advisory lock: %w", lockErr)
		}
		if !locked {
			skipped = true
			return nil
		}

		count, txErr := s.stockRepo.UpdatePrices(runCtx, tx, updates, now)
		if txErr != nil {
			return txErr
		}
		updatedCount = count
		return nil
	})
	if err != nil {
		return err
	}

	if s.log != nil {
		duration := time.Since(started)
		s.log.WithFields(logrus.Fields{
			"updated_count": updatedCount,
			"skipped":       skipped,
			"duration_ms":   float64(duration.Microseconds()) / 1000.0,
		}).Info("stock prices synchronized")
	}

	return nil
}

func validatePriceQuotes(quotes []StockPriceQuote) ([]repository.StockPriceUpdate, error) {
	updates := make([]repository.StockPriceUpdate, 0, len(quotes))
	for _, q := range quotes {
		symbol := strings.ToUpper(strings.TrimSpace(q.Symbol))
		if symbol == "" {
			return nil, fmt.Errorf("%w: stock quote symbol cannot be empty", logger.ErrInvalidInput)
		}
		if math.IsNaN(q.Price) || math.IsInf(q.Price, 0) || q.Price <= 0 {
			return nil, fmt.Errorf("%w: invalid quote price %v for %s", logger.ErrPriceUnavailable, q.Price, symbol)
		}
		updates = append(updates, repository.StockPriceUpdate{
			Symbol: symbol,
			Price:  q.Price,
		})
	}
	return updates, nil
}

func (s *PriceSyncService) syncTimeout() time.Duration {
	if s.cfg != nil && s.cfg.PriceSyncTimeout > 0 {
		return s.cfg.PriceSyncTimeout
	}
	return defaultPriceSyncTimeout
}

func (s *PriceSyncService) now() time.Time {
	if s.cfg != nil && s.cfg.Timezone != nil {
		return time.Now().In(s.cfg.Timezone)
	}
	return time.Now().UTC()
}
