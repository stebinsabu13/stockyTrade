package repository

import (
	"context"
	"fmt"

	"github.com/stebinsabu13/stockyTrade/internal/models"
	"gorm.io/gorm"
)

type LedgerRepo struct{}

func NewLedgerRepo() *LedgerRepo {
	return &LedgerRepo{}
}

func (r *LedgerRepo) InsertEntries(ctx context.Context, tx *gorm.DB, entries []models.DoubleEntryLedger) error {
	if len(entries) == 0 {
		return nil
	}
	if err := tx.WithContext(ctx).Create(&entries).Error; err != nil {
		return fmt.Errorf("insert double-entry ledger rows: %w", err)
	}
	return nil
}
