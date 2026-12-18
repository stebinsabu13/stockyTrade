package service

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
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

// DailyHistoricalINR summarizes the INR value of a user's stock rewards for a single past calendar day.
type DailyHistoricalINR struct {
	Date        string          `json:"date"`
	INRValue    decimal.Decimal `json:"inr_value"`
	RewardCount int             `json:"reward_count"`
}

// HistoricalINRResult holds the total and per-day INR valuation of all past stock rewards up to yesterday.
type HistoricalINRResult struct {
	UserID        string               `json:"user_id"`
	UpToDate      string               `json:"up_to_date"`
	Timezone      string               `json:"timezone"`
	TotalINRValue decimal.Decimal      `json:"total_inr_value"`
	DailyValues   []DailyHistoricalINR `json:"daily_values"`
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

// GetTodayStocks returns all stock reward events recorded for userID during today in the configured timezone.
func (s *PortfolioService) GetTodayStocks(ctx context.Context, userID string) (TodayStocksResult, error) {
	trimmedUserID, err := s.validateUserQuery(userID)
	if err != nil {
		return TodayStocksResult{}, err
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

func (s *PortfolioService) GetHistoricalINR(ctx context.Context, userID string) (HistoricalINRResult, error) {
	trimmedUserID, err := s.validateUserQuery(userID)
	if err != nil {
		return HistoricalINRResult{}, err
	}

	loc := s.location()
	now := time.Now().In(loc)
	startOfToday, _ := dayBounds(now)
	yesterday := startOfToday.AddDate(0, 0, -1)

	events, err := s.rewardRepo.ListByUserBefore(ctx, s.pool, trimmedUserID, startOfToday)
	if err != nil {
		return HistoricalINRResult{}, err
	}

	dailyValues, totalINR, err := aggregateHistoricalINR(events, loc)
	if err != nil {
		return HistoricalINRResult{}, err
	}

	return HistoricalINRResult{
		UserID:        trimmedUserID,
		UpToDate:      yesterday.Format("2006-01-02"),
		Timezone:      loc.String(),
		TotalINRValue: totalINR,
		DailyValues:   dailyValues,
	}, nil
}

func (s *PortfolioService) validateUserQuery(userID string) (string, error) {
	if s.pool == nil || s.rewardRepo == nil {
		return "", fmt.Errorf("portfolio service dependencies are not fully initialized")
	}
	trimmedUserID := strings.TrimSpace(userID)
	if trimmedUserID == "" {
		return "", fmt.Errorf("%w: user_id is required", logger.ErrInvalidInput)
	}
	return trimmedUserID, nil
}

func aggregateHistoricalINR(
	events []models.RewardEvent,
	loc *time.Location,
) ([]DailyHistoricalINR, decimal.Decimal, error) {
	if loc == nil {
		loc = time.UTC
	}

	byDate := make(map[string]*DailyHistoricalINR)
	totalINR := models.RoundINR(decimal.Zero)

	for _, event := range events {
		if event.Stock == nil || event.Stock.Price <= 0 {
			return nil, decimal.Zero, fmt.Errorf(
				"%w: stock price unavailable for %s",
				logger.ErrPriceUnavailable,
				event.StockSymbol,
			)
		}

		rewardINR := models.RoundINR(event.Shares.Mul(decimal.NewFromFloat(event.Stock.Price)))
		dateKey := event.RewardedAt.In(loc).Format("2006-01-02")

		bucket, exists := byDate[dateKey]
		if !exists {
			bucket = &DailyHistoricalINR{
				Date:     dateKey,
				INRValue: models.RoundINR(decimal.Zero),
			}
			byDate[dateKey] = bucket
		}
		bucket.INRValue = models.RoundINR(bucket.INRValue.Add(rewardINR))
		bucket.RewardCount++
		totalINR = models.RoundINR(totalINR.Add(rewardINR))
	}

	daily := make([]DailyHistoricalINR, 0, len(byDate))
	for _, entry := range byDate {
		daily = append(daily, *entry)
	}
	sort.Slice(daily, func(i, j int) bool {
		return daily[i].Date < daily[j].Date
	})

	return daily, totalINR, nil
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
