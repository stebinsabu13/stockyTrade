package handler

import (
	"github.com/gin-gonic/gin"
	"github.com/sirupsen/logrus"
	"github.com/stebinsabu13/stockyTrade/internal/logger"
)

type Handlers struct {
	Reward    *RewardHandler
	Portfolio *PortfolioHandler
}

func NewRouter(log *logrus.Logger, h Handlers) *gin.Engine {
	r := gin.New()
	r.Use(logger.GinLoggerMiddleware(log))
	r.Use(logger.GinRecoveryMiddleware(log))

	r.POST("/reward", h.Reward.RecordReward)
	r.GET("/today-stocks/:userId", h.Portfolio.GetTodayStocks)
	r.GET("/historical-inr/:userId", h.Portfolio.GetHistoricalINR)
	r.GET("/stats/:userId", h.Portfolio.GetStats)
	r.GET("/portfolio/:userId", h.Portfolio.GetPortfolio)

	return r
}

func respondError(c *gin.Context, log *logrus.Logger, err error) {
	status, code, msg := logger.MapErrorToHTTP(err)
	reqID, _ := c.Get(logger.RequestIDKey)

	if status >= 500 {
		log.WithFields(logrus.Fields{
			"request_id": reqID,
			"error":      err.Error(),
			"code":       code,
		}).Error("request failed with server error")
	} else {
		log.WithFields(logrus.Fields{
			"request_id": reqID,
			"error":      err.Error(),
			"code":       code,
		}).Warn("request rejected")
	}

	c.JSON(status, gin.H{
		"error":      code,
		"message":    msg,
		"request_id": reqID,
	})
}
