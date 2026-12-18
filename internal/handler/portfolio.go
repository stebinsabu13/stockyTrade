package handler

import (
	"github.com/sirupsen/logrus"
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
