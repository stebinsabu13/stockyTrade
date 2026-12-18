package handler

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gofrs/uuid"
	"github.com/sirupsen/logrus"
	"github.com/stebinsabu13/stockyTrade/internal/logger"
	"github.com/stebinsabu13/stockyTrade/internal/models"
	"github.com/stebinsabu13/stockyTrade/internal/service"
)

type PortfolioHandler struct {
	portfolioService *service.PortfolioService
	log              *logrus.Logger
}

func NewPortfolioHandler(portfolioService *service.PortfolioService, log *logrus.Logger) *PortfolioHandler {
	return &PortfolioHandler{
		portfolioService: portfolioService,
		log:              log,
	}
}

type todayStockRewardDTO struct {
	ID             uuid.UUID `json:"id"`
	IdempotencyKey string    `json:"idempotency_key"`
	UserID         string    `json:"user_id"`
	StockSymbol    string    `json:"stock_symbol"`
	Shares         string    `json:"shares"`
	RewardedAt     time.Time `json:"rewarded_at"`
	CreatedAt      time.Time `json:"created_at"`
}

type todayStocksResponseDTO struct {
	UserID   string                `json:"user_id"`
	Date     string                `json:"date"`
	Timezone string                `json:"timezone"`
	Count    int                   `json:"count"`
	Rewards  []todayStockRewardDTO `json:"rewards"`
}

type dailyHistoricalINRDTO struct {
	Date        string `json:"date"`
	INRValue    string `json:"inr_value"`
	RewardCount int    `json:"reward_count"`
}

type historicalINRResponseDTO struct {
	UserID        string                  `json:"user_id"`
	UpToDate      string                  `json:"up_to_date"`
	Timezone      string                  `json:"timezone"`
	TotalINRValue string                  `json:"total_inr_value"`
	DailyValues   []dailyHistoricalINRDTO `json:"daily_values"`
}

type todayStockShareDTO struct {
	StockSymbol string `json:"stock_symbol"`
	TotalShares string `json:"total_shares"`
}

type statsResponseDTO struct {
	UserID              string               `json:"user_id"`
	Date                string               `json:"date"`
	Timezone            string               `json:"timezone"`
	TodaySharesBySymbol []todayStockShareDTO `json:"today_shares_by_symbol"`
	CurrentPortfolioINR string               `json:"current_portfolio_inr"`
}

func (h *PortfolioHandler) GetTodayStocks(c *gin.Context) {
	userID, ok := h.validatePortfolioRequest(c)
	if !ok {
		return
	}

	res, err := h.portfolioService.GetTodayStocks(c.Request.Context(), userID)
	if err != nil {
		respondError(c, h.log, err)
		return
	}

	c.JSON(http.StatusOK, mapTodayStocksResponse(res))
}

func (h *PortfolioHandler) GetHistoricalINR(c *gin.Context) {
	userID, ok := h.validatePortfolioRequest(c)
	if !ok {
		return
	}

	res, err := h.portfolioService.GetHistoricalINR(c.Request.Context(), userID)
	if err != nil {
		respondError(c, h.log, err)
		return
	}

	c.JSON(http.StatusOK, mapHistoricalINRResponse(res))
}

func (h *PortfolioHandler) GetStats(c *gin.Context) {
	userID, ok := h.validatePortfolioRequest(c)
	if !ok {
		return
	}

	res, err := h.portfolioService.GetStats(c.Request.Context(), userID)
	if err != nil {
		respondError(c, h.log, err)
		return
	}

	c.JSON(http.StatusOK, mapStatsResponse(res))
}

// GetPortfolio is a placeholder handler for GET /portfolio/:userId.
func (h *PortfolioHandler) GetPortfolio(c *gin.Context) {
	respondNotImplemented(c, "portfolio")
}

func (h *PortfolioHandler) validatePortfolioRequest(c *gin.Context) (string, bool) {
	if h.portfolioService == nil {
		respondError(c, h.log, fmt.Errorf("portfolio service is not configured"))
		return "", false
	}

	userID := strings.TrimSpace(c.Param("userId"))
	if userID == "" {
		respondError(c, h.log, fmt.Errorf("%w: userId path parameter is required", logger.ErrInvalidInput))
		return "", false
	}
	return userID, true
}

func mapTodayStocksResponse(res service.TodayStocksResult) todayStocksResponseDTO {
	rewards := make([]todayStockRewardDTO, 0, len(res.Rewards))
	for _, r := range res.Rewards {
		rewards = append(rewards, todayStockRewardDTO{
			ID:             r.ID,
			IdempotencyKey: r.IdempotencyKey,
			UserID:         r.UserID,
			StockSymbol:    r.StockSymbol,
			Shares:         models.FormatShares(r.Shares),
			RewardedAt:     r.RewardedAt,
			CreatedAt:      r.CreatedAt,
		})
	}

	return todayStocksResponseDTO{
		UserID:   res.UserID,
		Date:     res.Date,
		Timezone: res.Timezone,
		Count:    len(rewards),
		Rewards:  rewards,
	}
}

func mapHistoricalINRResponse(res service.HistoricalINRResult) historicalINRResponseDTO {
	daily := make([]dailyHistoricalINRDTO, 0, len(res.DailyValues))
	for _, d := range res.DailyValues {
		daily = append(daily, dailyHistoricalINRDTO{
			Date:        d.Date,
			INRValue:    models.FormatINR(d.INRValue),
			RewardCount: d.RewardCount,
		})
	}

	return historicalINRResponseDTO{
		UserID:        res.UserID,
		UpToDate:      res.UpToDate,
		Timezone:      res.Timezone,
		TotalINRValue: models.FormatINR(res.TotalINRValue),
		DailyValues:   daily,
	}
}

func mapStatsResponse(res service.StatsResult) statsResponseDTO {
	bySymbol := make([]todayStockShareDTO, 0, len(res.TodaySharesBySymbol))
	for _, s := range res.TodaySharesBySymbol {
		bySymbol = append(bySymbol, todayStockShareDTO{
			StockSymbol: s.StockSymbol,
			TotalShares: models.FormatShares(s.TotalShares),
		})
	}

	return statsResponseDTO{
		UserID:              res.UserID,
		Date:                res.Date,
		Timezone:            res.Timezone,
		TodaySharesBySymbol: bySymbol,
		CurrentPortfolioINR: models.FormatINR(res.CurrentPortfolioINR),
	}
}

func respondNotImplemented(c *gin.Context, endpoint string) {
	reqID, _ := c.Get(logger.RequestIDKey)
	c.JSON(http.StatusNotImplemented, gin.H{
		"error":      "not_implemented",
		"message":    fmt.Sprintf("%s endpoint is not implemented yet", endpoint),
		"request_id": reqID,
	})
}
