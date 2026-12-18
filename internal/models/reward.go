package models

import (
	"time"

	"github.com/gofrs/uuid"
	"github.com/shopspring/decimal"
)

const (
	ShareScale int32 = 6
	INRScale   int32 = 4

	UnitINR = "INR"
)

type RewardEvent struct {
	ID             uuid.UUID       `gorm:"type:uuid;primaryKey;column:id" json:"id"`
	IdempotencyKey string          `gorm:"column:idempotency_key;uniqueIndex;not null" json:"idempotency_key"`
	UserID         string          `gorm:"column:user_id;not null;index" json:"user_id"`
	StockID        uint            `gorm:"column:stock_id;not null;index" json:"stock_id"`
	Stock          *Stock          `gorm:"foreignKey:StockID" json:"stock,omitempty"`
	StockSymbol    string          `gorm:"column:stock_symbol;not null;index" json:"stock_symbol"`
	Shares         decimal.Decimal `gorm:"type:numeric(18,6);column:shares;not null" json:"shares"`
	RewardedAt     time.Time       `gorm:"column:rewarded_at;not null" json:"rewarded_at"`
	CreatedAt      time.Time       `gorm:"column:created_at;not null" json:"created_at"`
}

type Stock struct {
	ID        uint      `gorm:"primaryKey;autoIncrement:true;column:id"`
	Symbol    string    `gorm:"column:symbol;uniqueIndex;not null"`
	Price     float64   `gorm:"column:price;not null"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null"`
}

type DoubleEntryLedger struct {
	Account   string    `gorm:"column:account;not null;index"`
	Type      string    `gorm:"column:type;not null"`
	Asset     string    `gorm:"column:asset;not null;index"`
	Debit     int64     `gorm:"column:debit;not null"`
	Credit    int64     `gorm:"column:credit;not null"`
	Timestamp time.Time `gorm:"column:timestamp;not null;index"`
	TxnId     string    `gorm:"column:txn_id;not null;index"`
}

type UserHolding struct {
	UserID      string          `gorm:"primaryKey;column:user_id;not null" json:"user_id"`
	StockSymbol string          `gorm:"primaryKey;column:stock_symbol;not null" json:"stock_symbol"`
	Shares      decimal.Decimal `gorm:"type:numeric(18,6);column:shares;not null" json:"shares"`
	UpdatedAt   time.Time       `gorm:"column:updated_at;not null" json:"updated_at"`
}

// RoundShares rounds fractional share quantities to NUMERIC(18, 6) using banker's rounding.
func RoundShares(v decimal.Decimal) decimal.Decimal {
	return v.RoundBank(ShareScale)
}

// RoundINR rounds monetary INR values to NUMERIC(18, 4) using banker's rounding.
func RoundINR(v decimal.Decimal) decimal.Decimal {
	return v.RoundBank(INRScale)
}

// FormatShares formats share quantities to 6 fixed decimal places.
func FormatShares(v decimal.Decimal) string {
	return RoundShares(v).StringFixed(ShareScale)
}

// FormatINR formats INR monetary values to 4 fixed decimal places.
func FormatINR(v decimal.Decimal) string {
	return RoundINR(v).StringFixed(INRScale)
}
