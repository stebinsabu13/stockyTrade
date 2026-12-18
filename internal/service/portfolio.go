package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/stebinsabu13/stockyTrade/internal/config"
	"github.com/stebinsabu13/stockyTrade/internal/logger"
	"github.com/stebinsabu13/stockyTrade/internal/models"
	"github.com/stebinsabu13/stockyTrade/internal/repository"
	"gorm.io/gorm"
)

type PortfolioService struct {
	pool        *gorm.DB
	cfg         *config.Config
	rewardRepo  *repository.RewardRepo
	holdingRepo *repository.HoldingRepo
}

// TodayStocksResult holds all stock reward events granted to a user on the current calendar day.
type TodayStocksResult struct {
	UserID   string               `json:"user_id"`
	Date     string               `json:"date"`
	Timezone string               `json:"timezone"`
	Rewards  []models.RewardEvent `json:"rewards"`
}

func NewPortfolioService(
	pool *gorm.DB,
	cfg *config.Config,
	rewardRepo *repository.RewardRepo,
	holdingRepo *repository.HoldingRepo,
) *PortfolioService {
	return &PortfolioService{
		pool:        pool,
		cfg:         cfg,
		rewardRepo:  rewardRepo,
		holdingRepo: holdingRepo,
	}
}

func (s *PortfolioService) GetTodayStocks(ctx context.Context, userID string) (TodayStocksResult, error) {
	if s.pool == nil || s.rewardRepo == nil {
		return TodayStocksResult{}, fmt.Errorf("portfolio service dependencies are not fully initialized")
	}

	trimmedUserID := strings.TrimSpace(userID)
	if trimmedUserID == "" {
		return TodayStocksResult{}, fmt.Errorf("%w: user_id is required", logger.ErrInvalidInput)
	}

	loc := s.location()
	now := time.Now().In(loc)
	startOfDay, endOfDay := dayBounds(now)

	events, err := s.rewardRepo.ListByUserAndTimeRange(ctx, s.pool, trimmedUserID, startOfDay, endOfDay)
	if err != nil {
		return TodayStocksResult{}, err
	}

	if events == nil {
		events = make([]models.RewardEvent, 0)
	}
	for i := range events {
		events[i].RewardedAt = events[i].RewardedAt.In(loc)
		events[i].CreatedAt = events[i].CreatedAt.In(loc)
	}

	return TodayStocksResult{
		UserID:   trimmedUserID,
		Date:     startOfDay.Format("2006-01-02"),
		Timezone: loc.String(),
		Rewards:  events,
	}, nil
}

func (s *PortfolioService) location() *time.Location {
	if s.cfg != nil && s.cfg.Timezone != nil {
		return s.cfg.Timezone
	}
	return time.UTC
}

func dayBounds(t time.Time) (time.Time, time.Time) {
	loc := t.Location()
	start := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
	return start, start.AddDate(0, 0, 1)
}
