package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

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

func (r *RewardRepo) GetStocksBySymbols(ctx context.Context, db *gorm.DB, symbols []string) (map[string]models.Stock, error) {
	seen := make(map[string]struct{}, len(symbols))
	unique := make([]string, 0, len(symbols))
	for _, s := range symbols {
		norm := strings.ToUpper(strings.TrimSpace(s))
		if norm == "" {
			continue
		}
		if _, ok := seen[norm]; !ok {
			seen[norm] = struct{}{}
			unique = append(unique, norm)
		}
	}

	result := make(map[string]models.Stock, len(unique))
	if len(unique) == 0 {
		return result, nil
	}

	var stocks []models.Stock
	if err := db.WithContext(ctx).Where("symbol IN ?", unique).Find(&stocks).Error; err != nil {
		return nil, fmt.Errorf("fetch stocks by symbols: %w", err)
	}

	for _, stock := range stocks {
		result[strings.ToUpper(strings.TrimSpace(stock.Symbol))] = stock
	}
	return result, nil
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

func (r *RewardRepo) ListByUserAndTimeRange(
	ctx context.Context,
	db *gorm.DB,
	userID string,
	startInclusive time.Time,
	endExclusive time.Time,
) ([]models.RewardEvent, error) {
	return r.listByUserQuery(
		ctx,
		db,
		userID,
		"user_id = ? AND rewarded_at >= ? AND rewarded_at < ?",
		userID,
		startInclusive,
		endExclusive,
	)
}

func (r *RewardRepo) ListByUserBefore(
	ctx context.Context,
	db *gorm.DB,
	userID string,
	endExclusive time.Time,
) ([]models.RewardEvent, error) {
	return r.listByUserQuery(
		ctx,
		db,
		userID,
		"user_id = ? AND rewarded_at < ?",
		userID,
		endExclusive,
	)
}

func (r *RewardRepo) listByUserQuery(
	ctx context.Context,
	db *gorm.DB,
	userID string,
	query string,
	args ...any,
) ([]models.RewardEvent, error) {
	var events []models.RewardEvent
	err := db.WithContext(ctx).
		Preload("Stock").
		Where(query, args...).
		Order("rewarded_at ASC, created_at ASC").
		Find(&events).Error
	if err != nil {
		return nil, fmt.Errorf("list reward events for user %q: %w", userID, err)
	}
	return events, nil
}
