package db

import (
	"context"
	"fmt"
	"time"

	"github.com/stebinsabu13/stockyTrade/internal/config"
	"github.com/stebinsabu13/stockyTrade/internal/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func InitDB(ctx context.Context, cfg *config.Config) (*gorm.DB, error) {
	dsn := cfg.DSN()
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, err
	}

	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("unwrap sql.DB: %w", err)
	}
	if cfg.DBMaxConns > 0 {
		sqlDB.SetMaxOpenConns(int(cfg.DBMaxConns))
	}
	if cfg.DBMinConns > 0 {
		sqlDB.SetMaxIdleConns(int(cfg.DBMinConns))
	}

	if err := SeedSampleStocks(ctx, db); err != nil {
		return nil, fmt.Errorf("seed sample stocks: %w", err)
	}

	return db, nil
}

// SeedSampleStocks checks if the stocks table has any rows and seeds sample Indian stocks if empty.
func SeedSampleStocks(ctx context.Context, db *gorm.DB) error {
	if db == nil {
		return fmt.Errorf("database handle is nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var count int64
		if err := tx.Model(&models.Stock{}).Count(&count).Error; err != nil {
			return fmt.Errorf("count stocks: %w", err)
		}
		if count > 0 {
			return nil
		}

		samples := defaultSampleStocks(time.Now().UTC())
		if err := tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "symbol"}},
			DoNothing: true,
		}).Create(&samples).Error; err != nil {
			return fmt.Errorf("insert sample stocks: %w", err)
		}
		return nil
	})
}

func defaultSampleStocks(now time.Time) []models.Stock {
	return []models.Stock{
		{Symbol: "RELIANCE", Price: 2500.00, UpdatedAt: now},
		{Symbol: "TCS", Price: 3600.00, UpdatedAt: now},
		{Symbol: "INFY", Price: 1550.00, UpdatedAt: now},
		{Symbol: "HDFCBANK", Price: 1650.00, UpdatedAt: now},
		{Symbol: "ICICIBANK", Price: 1150.00, UpdatedAt: now},
	}
}
