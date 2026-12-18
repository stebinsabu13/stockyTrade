package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stebinsabu13/stockyTrade/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type HoldingRepo struct{}

func NewHoldingRepo() *HoldingRepo {
	return &HoldingRepo{}
}

func (r *HoldingRepo) AddShares(
	ctx context.Context,
	tx *gorm.DB,
	userID string,
	stockSymbol string,
	shares decimal.Decimal,
	updatedAt time.Time,
) (models.UserHolding, error) {
	var holding models.UserHolding
	err := tx.WithContext(ctx).
		Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("user_id = ? AND stock_symbol = ?", userID, stockSymbol).
		First(&holding).Error

	if errors.Is(err, gorm.ErrRecordNotFound) {
		holding = models.UserHolding{
			UserID:      userID,
			StockSymbol: stockSymbol,
			Shares:      models.RoundShares(shares),
			UpdatedAt:   updatedAt,
		}
		if createErr := tx.WithContext(ctx).Create(&holding).Error; createErr != nil {
			return models.UserHolding{}, fmt.Errorf("create user holding: %w", createErr)
		}
		return holding, nil
	}
	if err != nil {
		return models.UserHolding{}, fmt.Errorf("fetch user holding: %w", err)
	}

	holding.Shares = models.RoundShares(holding.Shares.Add(shares))
	holding.UpdatedAt = updatedAt

	if updateErr := tx.WithContext(ctx).
		Model(&models.UserHolding{}).
		Where("user_id = ? AND stock_symbol = ?", userID, stockSymbol).
		Updates(map[string]any{
			"shares":     holding.Shares,
			"updated_at": holding.UpdatedAt,
		}).Error; updateErr != nil {
		return models.UserHolding{}, fmt.Errorf("update user holding: %w", updateErr)
	}

	return holding, nil
}

func (r *HoldingRepo) ListByUser(ctx context.Context, db *gorm.DB, userID string) ([]models.UserHolding, error) {
	var holdings []models.UserHolding
	err := db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("stock_symbol ASC").
		Find(&holdings).Error
	if err != nil {
		return nil, fmt.Errorf("list user holdings for %q: %w", userID, err)
	}
	return holdings, nil
}
