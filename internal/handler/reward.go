package handler

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gofrs/uuid"
	"github.com/shopspring/decimal"
	"github.com/sirupsen/logrus"
	"github.com/stebinsabu13/stockyTrade/internal/logger"
	"github.com/stebinsabu13/stockyTrade/internal/models"
	"github.com/stebinsabu13/stockyTrade/internal/service"
)

type RewardHandler struct {
	rewardService *service.RewardService
	log           *logrus.Logger
}

func NewRewardHandler(rewardService *service.RewardService, log *logrus.Logger) *RewardHandler {
	return &RewardHandler{
		rewardService: rewardService,
		log:           log,
	}
}

type recordRewardRequest struct {
	IdempotencyKey string          `json:"idempotency_key"`
	UserID         string          `json:"user_id" binding:"required"`
	StockSymbol    string          `json:"stock_symbol" binding:"required"`
	Shares         decimal.Decimal `json:"shares" binding:"required"`
	RewardType     string          `json:"reward_type"`
	RewardedAt     *time.Time      `json:"rewarded_at"`
}

type rewardResponseDTO struct {
	ID               uuid.UUID `json:"id"`
	IdempotencyKey   string    `json:"idempotency_key"`
	UserID           string    `json:"user_id"`
	Shares           string    `json:"shares"`
	StockSymbol      string    `json:"stock_symbol"`
	CreatedAt        time.Time `json:"created_at"`
	IdempotentReplay bool      `json:"idempotent_replay"`
}

func (h *RewardHandler) RecordReward(c *gin.Context) {
	var req recordRewardRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, h.log, fmt.Errorf("%w: %v", logger.ErrInvalidInput, err))
		return
	}

	idempotencyKey := c.GetHeader("Idempotency-Key")
	if idempotencyKey == "" {
		idempotencyKey = req.IdempotencyKey
	}

	var reqTS *time.Time
	if rawTS := c.GetHeader("X-Request-Timestamp"); rawTS != "" {
		parsed, err := time.Parse(time.RFC3339, rawTS)
		if err != nil {
			respondError(c, h.log, fmt.Errorf("%w: invalid X-Request-Timestamp (expected RFC3339)", logger.ErrInvalidInput))
			return
		}
		reqTS = &parsed
	}

	res, err := h.rewardService.RecordReward(c.Request.Context(), service.RecordRewardInput{
		IdempotencyKey:   idempotencyKey,
		UserID:           req.UserID,
		StockSymbol:      req.StockSymbol,
		Shares:           req.Shares,
		RewardedAt:       req.RewardedAt,
		RequestTimestamp: reqTS,
	})
	if err != nil {
		respondError(c, h.log, err)
		return
	}

	statusCode := http.StatusCreated
	if res.IdempotentReplay {
		statusCode = http.StatusOK
	}

	c.JSON(statusCode, rewardResponseDTO{
		ID:               res.Reward.ID,
		IdempotencyKey:   res.Reward.IdempotencyKey,
		UserID:           res.Reward.UserID,
		StockSymbol:      res.Reward.StockSymbol,
		Shares:           models.FormatShares(res.Reward.Shares),
		CreatedAt:        res.Reward.CreatedAt,
		IdempotentReplay: res.IdempotentReplay,
	})
}
