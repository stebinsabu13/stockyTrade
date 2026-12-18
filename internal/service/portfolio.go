package service

import (
	"github.com/stebinsabu13/stockyTrade/internal/config"
	"github.com/stebinsabu13/stockyTrade/internal/repository"

	"gorm.io/gorm"
)

type PortfolioService struct {
	pool        *gorm.DB
	cfg         *config.Config
	rewardRepo  *repository.RewardRepo
	holdingRepo *repository.HoldingRepo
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
