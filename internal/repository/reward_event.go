package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/stebinsabu13/stockyTrade/internal/logger"
	"github.com/stebinsabu13/stockyTrade/internal/models"
	"gorm.io/gorm"
)

type RewardRepo struct{}

func NewRewardRepo() *RewardRepo {
	return &RewardRepo{}
}

func (r *RewardRepo) GetStockBySymbol(ctx context.Context, tx *gorm.DB, symbol string) (models.Stock, error) {
	var stock models.Stock
	err := tx.WithContext(ctx).Where("symbol = ?", symbol).First(&stock).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.Stock{}, fmt.Errorf("%w: stock %q not found", logger.ErrNotFound, symbol)
		}
		return models.Stock{}, fmt.Errorf("fetch stock %q: %w", symbol, err)
	}
	return stock, nil
}

func (r *RewardRepo) FindByIdempotencyKey(ctx context.Context, db *gorm.DB, key string) (models.RewardEvent, bool, error) {
	var event models.RewardEvent
	err := db.WithContext(ctx).Where("idempotency_key = ?", key).First(&event).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return models.RewardEvent{}, false, nil
		}
		return models.RewardEvent{}, false, fmt.Errorf("lookup reward by idempotency key: %w", err)
	}
	return event, true, nil
}

func (r *RewardRepo) CreateRewardEvent(ctx context.Context, tx *gorm.DB, event *models.RewardEvent) error {
	if err := tx.WithContext(ctx).Omit("Stock").Create(event).Error; err != nil {
		return fmt.Errorf("create reward event: %w", err)
	}
	return nil
}
