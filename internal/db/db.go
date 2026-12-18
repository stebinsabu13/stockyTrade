package db

import (
	"context"
	"fmt"

	"github.com/stebinsabu13/stockyTrade/internal/config"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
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
	return db, nil
}
