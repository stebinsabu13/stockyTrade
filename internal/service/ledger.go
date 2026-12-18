package service

import (
	"context"
	"fmt"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stebinsabu13/stockyTrade/internal/logger"
	"github.com/stebinsabu13/stockyTrade/internal/models"
	"github.com/stebinsabu13/stockyTrade/internal/repository"
	"gorm.io/gorm"
)

type LedgerService struct {
	ledgerRepo *repository.LedgerRepo
}

type FeeRates struct {
	BrokerageRate decimal.Decimal
	STTRate       decimal.Decimal
	GSTRate       decimal.Decimal
}

// DefaultFeeRates returns the default brokerage (0.03%), STT (0.1%), and GST (18% on brokerage) rates.
func DefaultFeeRates() FeeRates {
	return FeeRates{
		BrokerageRate: decimal.RequireFromString("0.0003"),
		STTRate:       decimal.RequireFromString("0.001"),
		GSTRate:       decimal.RequireFromString("0.18"),
	}
}

type RecordRewardLedgerInput struct {
	TxnID         string
	UserID        string
	StockSymbol   string
	Shares        decimal.Decimal
	StockPriceINR decimal.Decimal
	Fees          FeeRates
	Timestamp     time.Time
}

func NewLedgerService(ledgerRepo *repository.LedgerRepo) *LedgerService {
	return &LedgerService{ledgerRepo: ledgerRepo}
}

func (s *LedgerService) RecordRewardEntries(
	ctx context.Context,
	tx *gorm.DB,
	input RecordRewardLedgerInput,
) error {
	if s.ledgerRepo == nil {
		return fmt.Errorf("ledger repository is not configured")
	}

	entries, err := BuildRewardLedgerEntries(input)
	if err != nil {
		return err
	}

	return s.ledgerRepo.InsertEntries(ctx, tx, entries)
}

func BuildRewardLedgerEntries(input RecordRewardLedgerInput) ([]models.DoubleEntryLedger, error) {
	if input.TxnID == "" || input.UserID == "" || input.StockSymbol == "" {
		return nil, fmt.Errorf("%w: txn_id, user_id, and stock_symbol are required for ledger", logger.ErrInvalidInput)
	}
	if !input.Shares.IsPositive() || !input.StockPriceINR.IsPositive() {
		return nil, fmt.Errorf("%w: shares and stock price must be positive for ledger", logger.ErrInvalidInput)
	}
	if input.Fees.BrokerageRate.IsNegative() || input.Fees.STTRate.IsNegative() || input.Fees.GSTRate.IsNegative() {
		return nil, fmt.Errorf("%w: fee rates cannot be negative", logger.ErrInvalidInput)
	}

	scaledShares, err := decimalToScaledInt64(models.RoundShares(input.Shares), models.ShareScale)
	if err != nil {
		return nil, fmt.Errorf("scale shares for ledger: %w", err)
	}

	entries := appendBalancedPair(
		nil,
		fmt.Sprintf("user:%s:holding", input.UserID), "ASSET",
		"company:reward_pool", "EQUITY",
		input.StockSymbol,
		scaledShares,
		input.Timestamp,
		input.TxnID,
	)

	grossINR := models.RoundINR(input.Shares.Mul(input.StockPriceINR))
	brokerageINR := models.RoundINR(grossINR.Mul(input.Fees.BrokerageRate))
	sttINR := models.RoundINR(grossINR.Mul(input.Fees.STTRate))
	gstINR := models.RoundINR(brokerageINR.Mul(input.Fees.GSTRate))

	inrLegs := []struct {
		debitAccount string
		amountINR    decimal.Decimal
	}{
		{debitAccount: "company:reward_expense", amountINR: grossINR},
		{debitAccount: "company:brokerage_expense", amountINR: brokerageINR},
		{debitAccount: "company:stt_expense", amountINR: sttINR},
		{debitAccount: "company:gst_expense", amountINR: gstINR},
	}

	for _, leg := range inrLegs {
		scaledINR, scaleErr := decimalToScaledInt64(leg.amountINR, models.INRScale)
		if scaleErr != nil {
			return nil, fmt.Errorf("scale INR amount for %s: %w", leg.debitAccount, scaleErr)
		}
		if scaledINR == 0 {
			continue
		}
		entries = appendBalancedPair(
			entries,
			leg.debitAccount, "EXPENSE",
			"company:cash", "ASSET",
			models.UnitINR,
			scaledINR,
			input.Timestamp,
			input.TxnID,
		)
	}

	if err := verifyBalancedEntries(entries); err != nil {
		return nil, err
	}
	return entries, nil
}

func appendBalancedPair(
	entries []models.DoubleEntryLedger,
	debitAccount, debitType string,
	creditAccount, creditType string,
	asset string,
	amount int64,
	ts time.Time,
	txnID string,
) []models.DoubleEntryLedger {
	return append(entries,
		models.DoubleEntryLedger{
			Account:   debitAccount,
			Type:      debitType,
			Asset:     asset,
			Debit:     amount,
			Credit:    0,
			Timestamp: ts,
			TxnId:     txnID,
		},
		models.DoubleEntryLedger{
			Account:   creditAccount,
			Type:      creditType,
			Asset:     asset,
			Debit:     0,
			Credit:    amount,
			Timestamp: ts,
			TxnId:     txnID,
		},
	)
}

func decimalToScaledInt64(v decimal.Decimal, scale int32) (int64, error) {
	scaled := v.Shift(scale).Round(0)
	bi := scaled.BigInt()
	if !bi.IsInt64() {
		return 0, fmt.Errorf("%w: value %s overflows int64 at scale %d", logger.ErrInvalidInput, v.String(), scale)
	}
	return bi.Int64(), nil
}

func verifyBalancedEntries(entries []models.DoubleEntryLedger) error {
	if len(entries) == 0 {
		return fmt.Errorf("ledger entries cannot be empty")
	}

	totals := make(map[string]int64)
	for _, entry := range entries {
		if entry.Debit < 0 || entry.Credit < 0 {
			return fmt.Errorf("ledger entry amounts cannot be negative")
		}
		totals[entry.Asset] += entry.Debit - entry.Credit
	}

	for asset, net := range totals {
		if net != 0 {
			return fmt.Errorf("unbalanced ledger entries for asset %s: net=%d", asset, net)
		}
	}
	return nil
}
