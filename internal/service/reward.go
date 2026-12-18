package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gofrs/uuid"
	"github.com/shopspring/decimal"
	"github.com/stebinsabu13/stockyTrade/internal/config"
	"github.com/stebinsabu13/stockyTrade/internal/logger"
	"github.com/stebinsabu13/stockyTrade/internal/models"
	"github.com/stebinsabu13/stockyTrade/internal/repository"
	"gorm.io/gorm"
)

const defaultReplayWindow = 5 * time.Minute

type RewardService struct {
	pool          *gorm.DB
	cfg           *config.Config
	rewardRepo    *repository.RewardRepo
	holdingRepo   *repository.HoldingRepo
	ledgerService *LedgerService
}

type RecordRewardInput struct {
	IdempotencyKey   string
	UserID           string
	StockSymbol      string
	Shares           decimal.Decimal
	RewardedAt       *time.Time
	RequestTimestamp *time.Time
}

type RecordRewardResult struct {
	Reward           models.RewardEvent `json:"reward"`
	IdempotentReplay bool               `json:"idempotent_replay"`
}

func NewRewardService(
	pool *gorm.DB,
	cfg *config.Config,
	rewardRepo *repository.RewardRepo,
	holdingRepo *repository.HoldingRepo,
	ledgerService *LedgerService,
) *RewardService {
	return &RewardService{
		pool:          pool,
		cfg:           cfg,
		rewardRepo:    rewardRepo,
		holdingRepo:   holdingRepo,
		ledgerService: ledgerService,
	}
}

func (s *RewardService) RecordReward(
	ctx context.Context,
	input RecordRewardInput,
) (res RecordRewardResult, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("recovered from panic: %v", r)
		}
	}()

	if s.pool == nil || s.rewardRepo == nil || s.holdingRepo == nil || s.ledgerService == nil {
		return RecordRewardResult{}, fmt.Errorf("reward service dependencies are not fully initialized")
	}

	userID, stockSymbol, shares, idempotencyKey, err := validateRewardInput(input)
	if err != nil {
		return RecordRewardResult{}, err
	}

	now := s.now()
	if err := s.validateReplayWindow(input.RequestTimestamp, now); err != nil {
		return RecordRewardResult{}, err
	}

	rewardedAt := s.resolveTimestamp(input.RewardedAt, now)
	eventID, err := uuid.NewV4()
	if err != nil {
		return RecordRewardResult{}, fmt.Errorf("generate reward event id: %w", err)
	}

	hasClientKey := idempotencyKey != ""
	if !hasClientKey {
		idempotencyKey = eventID.String()
	}

	var (
		rewardEvent      models.RewardEvent
		idempotentReplay bool
	)

	err = s.pool.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if hasClientKey {
			existing, found, txErr := s.rewardRepo.FindByIdempotencyKey(ctx, tx, idempotencyKey)
			if txErr != nil {
				return txErr
			}
			if found {
				if conflictErr := verifyIdempotentMatch(existing, userID, stockSymbol, shares, input.RewardedAt, rewardedAt); conflictErr != nil {
					return conflictErr
				}
				rewardEvent = existing
				idempotentReplay = true
				return nil
			}
		}

		stock, txErr := s.rewardRepo.GetStockBySymbol(ctx, tx, stockSymbol)
		if txErr != nil {
			return txErr
		}
		if stock.Price <= 0 {
			return fmt.Errorf("%w: invalid price for stock %s", logger.ErrPriceUnavailable, stockSymbol)
		}

		rewardEvent = models.RewardEvent{
			ID:             eventID,
			IdempotencyKey: idempotencyKey,
			UserID:         userID,
			StockID:        stock.ID,
			Stock:          &stock,
			StockSymbol:    stock.Symbol,
			Shares:         shares,
			RewardedAt:     rewardedAt,
			CreatedAt:      now,
		}
		if txErr := s.rewardRepo.CreateRewardEvent(ctx, tx, &rewardEvent); txErr != nil {
			return txErr
		}

		if _, txErr := s.holdingRepo.AddShares(ctx, tx, userID, stock.Symbol, shares, rewardedAt); txErr != nil {
			return txErr
		}

		return s.ledgerService.RecordRewardEntries(ctx, tx, RecordRewardLedgerInput{
			TxnID:         rewardEvent.ID.String(),
			UserID:        userID,
			StockSymbol:   stock.Symbol,
			Shares:        shares,
			StockPriceINR: decimal.NewFromFloat(stock.Price),
			Fees:          s.resolveFeeRates(),
			Timestamp:     rewardedAt,
		})
	})
	if err != nil {
		if hasClientKey && isUniqueViolation(err) {
			existing, found, lookupErr := s.rewardRepo.FindByIdempotencyKey(ctx, s.pool, idempotencyKey)
			if lookupErr == nil && found {
				if conflictErr := verifyIdempotentMatch(existing, userID, stockSymbol, shares, input.RewardedAt, rewardedAt); conflictErr != nil {
					return RecordRewardResult{}, conflictErr
				}
				return RecordRewardResult{
					Reward:           existing,
					IdempotentReplay: true,
				}, nil
			}
		}
		return RecordRewardResult{}, err
	}

	return RecordRewardResult{
		Reward:           rewardEvent,
		IdempotentReplay: idempotentReplay,
	}, nil
}

func validateRewardInput(input RecordRewardInput) (string, string, decimal.Decimal, string, error) {
	userID := strings.TrimSpace(input.UserID)
	if userID == "" {
		return "", "", decimal.Zero, "", fmt.Errorf("%w: user_id is required", logger.ErrInvalidInput)
	}

	stockSymbol := strings.ToUpper(strings.TrimSpace(input.StockSymbol))
	if stockSymbol == "" {
		return "", "", decimal.Zero, "", fmt.Errorf("%w: stock_symbol is required", logger.ErrInvalidInput)
	}

	shares := models.RoundShares(input.Shares)
	if !shares.IsPositive() {
		return "", "", decimal.Zero, "", fmt.Errorf("%w: shares must be greater than zero", logger.ErrInvalidInput)
	}

	return userID, stockSymbol, shares, strings.TrimSpace(input.IdempotencyKey), nil
}

func (s *RewardService) validateReplayWindow(requestTS *time.Time, now time.Time) error {
	if requestTS == nil {
		return nil
	}
	if requestTS.IsZero() {
		return fmt.Errorf("%w: request_timestamp cannot be zero", logger.ErrInvalidInput)
	}

	window := defaultReplayWindow
	if s.cfg != nil && s.cfg.ReplayWindow > 0 {
		window = s.cfg.ReplayWindow
	}

	delta := now.Sub(*requestTS)
	if delta < 0 {
		delta = -delta
	}
	if delta > window {
		return fmt.Errorf(
			"%w: request timestamp %s exceeds replay window (%s)",
			logger.ErrReplayExpired,
			requestTS.UTC().Format(time.RFC3339),
			window,
		)
	}
	return nil
}

func verifyIdempotentMatch(
	existing models.RewardEvent,
	userID string,
	stockSymbol string,
	shares decimal.Decimal,
	requestedAt *time.Time,
	resolvedRewardedAt time.Time,
) error {
	if existing.UserID != userID ||
		!strings.EqualFold(existing.StockSymbol, stockSymbol) ||
		!models.RoundShares(existing.Shares).Equal(shares) {
		return fmt.Errorf(
			"%w: idempotency key %q was already used with a different payload",
			logger.ErrIdempotencyConflict,
			existing.IdempotencyKey,
		)
	}
	if requestedAt != nil && !requestedAt.IsZero() && !existing.RewardedAt.Equal(resolvedRewardedAt) {
		return fmt.Errorf(
			"%w: idempotency key %q was already used with a different rewarded_at timestamp",
			logger.ErrIdempotencyConflict,
			existing.IdempotencyKey,
		)
	}
	return nil
}

func (s *RewardService) resolveFeeRates() FeeRates {
	if s.cfg == nil {
		return DefaultFeeRates()
	}
	return FeeRates{
		BrokerageRate: s.cfg.BrokerageRate,
		STTRate:       s.cfg.STTRate,
		GSTRate:       s.cfg.GSTRate,
	}
}

func (s *RewardService) now() time.Time {
	if s.cfg != nil && s.cfg.Timezone != nil {
		return time.Now().In(s.cfg.Timezone)
	}
	return time.Now().UTC()
}

func (s *RewardService) resolveTimestamp(rewardedAt *time.Time, fallback time.Time) time.Time {
	if rewardedAt != nil && !rewardedAt.IsZero() {
		if s.cfg != nil && s.cfg.Timezone != nil {
			return rewardedAt.In(s.cfg.Timezone)
		}
		return *rewardedAt
	}
	return fallback
}

type sqlStateError interface {
	SQLState() string
}

func isUniqueViolation(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	var stateErr sqlStateError
	if errors.As(err, &stateErr) {
		return stateErr.SQLState() == "23505"
	}
	return false
}
