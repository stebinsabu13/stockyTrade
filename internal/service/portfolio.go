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

type TodayStocksResult struct {
	UserID   string               `json:"user_id"`
	Date     string               `json:"date"`
	Timezone string               `json:"timezone"`
	Rewards  []models.RewardEvent `json:"rewards"`
}

type DailyHistoricalINR struct {
	Date        string          `json:"date"`
	INRValue    decimal.Decimal `json:"inr_value"`
	RewardCount int             `json:"reward_count"`
}

type HistoricalINRResult struct {
	UserID        string               `json:"user_id"`
	UpToDate      string               `json:"up_to_date"`
	Timezone      string               `json:"timezone"`
	TotalINRValue decimal.Decimal      `json:"total_inr_value"`
	DailyValues   []DailyHistoricalINR `json:"daily_values"`
}

type TodayStockShareTotal struct {
	StockSymbol string          `json:"stock_symbol"`
	TotalShares decimal.Decimal `json:"total_shares"`
}

type StatsResult struct {
	UserID              string                 `json:"user_id"`
	Date                string                 `json:"date"`
	Timezone            string                 `json:"timezone"`
	TodaySharesBySymbol []TodayStockShareTotal `json:"today_shares_by_symbol"`
	CurrentPortfolioINR decimal.Decimal        `json:"current_portfolio_inr"`
}

type PortfolioHolding struct {
	StockSymbol     string          `json:"stock_symbol"`
	Shares          decimal.Decimal `json:"shares"`
	CurrentPriceINR decimal.Decimal `json:"current_price_inr"`
	CurrentValueINR decimal.Decimal `json:"current_value_inr"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

type PortfolioResult struct {
	UserID            string             `json:"user_id"`
	Timezone          string             `json:"timezone"`
	Holdings          []PortfolioHolding `json:"holdings"`
	TotalPortfolioINR decimal.Decimal    `json:"total_portfolio_inr"`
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

func (s *PortfolioService) GetStats(ctx context.Context, userID string) (StatsResult, error) {
	trimmedUserID, err := s.validateUserQuery(userID)
	if err != nil {
		return StatsResult{}, err
	}

	loc := s.location()
	now := time.Now().In(loc)
	startOfToday, endOfToday := dayBounds(now)

	todayEvents, err := s.rewardRepo.ListByUserAndTimeRange(ctx, s.pool, trimmedUserID, startOfToday, endOfToday)
	if err != nil {
		return StatsResult{}, err
	}

	_, portfolioINR, err := s.loadValuedPortfolio(ctx, trimmedUserID, loc)
	if err != nil {
		return StatsResult{}, err
	}

	return StatsResult{
		UserID:              trimmedUserID,
		Date:                startOfToday.Format("2006-01-02"),
		Timezone:            loc.String(),
		TodaySharesBySymbol: aggregateTodaySharesBySymbol(todayEvents),
		CurrentPortfolioINR: portfolioINR,
	}, nil
}

func (s *PortfolioService) GetPortfolio(ctx context.Context, userID string) (PortfolioResult, error) {
	trimmedUserID, err := s.validateUserQuery(userID)
	if err != nil {
		return PortfolioResult{}, err
	}

	loc := s.location()
	valuedHoldings, totalINR, err := s.loadValuedPortfolio(ctx, trimmedUserID, loc)
	if err != nil {
		return PortfolioResult{}, err
	}

	return PortfolioResult{
		UserID:            trimmedUserID,
		Timezone:          loc.String(),
		Holdings:          valuedHoldings,
		TotalPortfolioINR: totalINR,
	}, nil
}

func (s *PortfolioService) loadValuedPortfolio(
	ctx context.Context,
	userID string,
	loc *time.Location,
) ([]PortfolioHolding, decimal.Decimal, error) {
	if s.holdingRepo == nil {
		return nil, decimal.Zero, fmt.Errorf("holding repository is not configured")
	}

	holdings, err := s.holdingRepo.ListByUser(ctx, s.pool, userID)
	if err != nil {
		return nil, decimal.Zero, err
	}

	symbols := collectPositiveHoldingSymbols(holdings)
	stocksBySymbol, err := s.rewardRepo.GetStocksBySymbols(ctx, s.pool, symbols)
	if err != nil {
		return nil, decimal.Zero, err
	}

	return buildPortfolioValuation(holdings, stocksBySymbol, loc)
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

func aggregateTodaySharesBySymbol(events []models.RewardEvent) []TodayStockShareTotal {
	totals := make(map[string]decimal.Decimal)
	for _, event := range events {
		symbol := strings.ToUpper(strings.TrimSpace(event.StockSymbol))
		if symbol == "" {
			continue
		}
		shares := models.RoundShares(event.Shares)
		if !shares.IsPositive() {
			continue
		}
		totals[symbol] = models.RoundShares(totals[symbol].Add(shares))
	}

	grouped := make([]TodayStockShareTotal, 0, len(totals))
	for symbol, totalShares := range totals {
		grouped = append(grouped, TodayStockShareTotal{
			StockSymbol: symbol,
			TotalShares: totalShares,
		})
	}
	sort.Slice(grouped, func(i, j int) bool {
		return grouped[i].StockSymbol < grouped[j].StockSymbol
	})
	return grouped
}

func collectPositiveHoldingSymbols(holdings []models.UserHolding) []string {
	symbols := make([]string, 0, len(holdings))
	for _, holding := range holdings {
		if models.RoundShares(holding.Shares).IsPositive() {
			symbols = append(symbols, holding.StockSymbol)
		}
	}
	return symbols
}

func buildPortfolioValuation(
	holdings []models.UserHolding,
	stocksBySymbol map[string]models.Stock,
	loc *time.Location,
) ([]PortfolioHolding, decimal.Decimal, error) {
	if loc == nil {
		loc = time.UTC
	}

	valued := make([]PortfolioHolding, 0, len(holdings))
	totalINR := models.RoundINR(decimal.Zero)

	for _, holding := range holdings {
		shares := models.RoundShares(holding.Shares)
		if !shares.IsPositive() {
			continue
		}

		symbol := strings.ToUpper(strings.TrimSpace(holding.StockSymbol))
		stock, ok := stocksBySymbol[symbol]
		if !ok || stock.Price <= 0 {
			return nil, decimal.Zero, fmt.Errorf(
				"%w: stock price unavailable for %s",
				logger.ErrPriceUnavailable,
				holding.StockSymbol,
			)
		}

		rawPrice := decimal.NewFromFloat(stock.Price)
		valueINR := models.RoundINR(shares.Mul(rawPrice))

		valued = append(valued, PortfolioHolding{
			StockSymbol:     symbol,
			Shares:          shares,
			CurrentPriceINR: models.RoundINR(rawPrice),
			CurrentValueINR: valueINR,
			UpdatedAt:       holding.UpdatedAt.In(loc),
		})
		totalINR = models.RoundINR(totalINR.Add(valueINR))
	}

	sort.Slice(valued, func(i, j int) bool {
		return valued[i].StockSymbol < valued[j].StockSymbol
	})

	return valued, totalINR, nil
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
