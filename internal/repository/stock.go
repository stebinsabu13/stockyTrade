package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/stebinsabu13/stockyTrade/internal/models"
	"gorm.io/gorm"
)

// StockPriceUpdate represents a validated symbol-to-price update.
type StockPriceUpdate struct {
	Symbol string
	Price  float64
}

type StockRepo struct{}

func NewStockRepo() *StockRepo {
	return &StockRepo{}
}

// ListAll returns all tracked stocks ordered alphabetically by symbol.
func (r *StockRepo) ListAll(ctx context.Context, db *gorm.DB) ([]models.Stock, error) {
	var stocks []models.Stock
	if err := db.WithContext(ctx).Order("symbol ASC").Find(&stocks).Error; err != nil {
		return nil, fmt.Errorf("list all stocks: %w", err)
	}
	return stocks, nil
}

// UpdatePrices updates prices and updated_at timestamps for the provided stocks within tx.
func (r *StockRepo) UpdatePrices(
	ctx context.Context,
	tx *gorm.DB,
	updates []StockPriceUpdate,
	updatedAt time.Time,
) (int, error) {
	updated := 0
	for _, u := range updates {
		symbol := strings.ToUpper(strings.TrimSpace(u.Symbol))
		if symbol == "" {
			continue
		}
		res := tx.WithContext(ctx).
			Model(&models.Stock{}).
			Where("symbol = ?", symbol).
			Updates(map[string]any{
				"price":      u.Price,
				"updated_at": updatedAt,
			})
		if res.Error != nil {
			return 0, fmt.Errorf("update stock %q price: %w", symbol, res.Error)
		}
		updated += int(res.RowsAffected)
	}
	return updated, nil
}
