package service

import (
	"context"
	"math"
	"math/rand/v2"
	"strings"
	"sync"

	"github.com/stebinsabu13/stockyTrade/internal/models"
)

const (
	defaultBaselineMinINR = 100.0
	defaultBaselineMaxINR = 5000.0
	minStockPriceINR      = 1.0
)

// StockPriceQuote holds a fetched price quote for a single stock symbol.
type StockPriceQuote struct {
	Symbol string
	Price  float64
}

// StockPriceProvider fetches latest stock prices for a set of tracked stocks.
type StockPriceProvider interface {
	FetchLatestPrices(ctx context.Context, stocks []models.Stock) ([]StockPriceQuote, error)
}

// RandomPriceProvider is a hypothetical price source that generates bounded random INR prices.
type RandomPriceProvider struct {
	mu        sync.Mutex
	rng       *rand.Rand
	jitterPct float64
}

func NewRandomPriceProvider(jitterPct float64) *RandomPriceProvider {
	return NewSeededRandomPriceProvider(jitterPct, rand.Uint64(), rand.Uint64())
}

func NewSeededRandomPriceProvider(jitterPct float64, seed1, seed2 uint64) *RandomPriceProvider {
	if jitterPct < 0 {
		jitterPct = 0
	}
	if jitterPct >= 1.0 {
		jitterPct = 0.99
	}
	return &RandomPriceProvider{
		rng:       rand.New(rand.NewPCG(seed1, seed2)),
		jitterPct: jitterPct,
	}
}

// FetchLatestPrices produces a simulated INR price per stock using a bounded random walk
// around existing prices, or a default range when a stock has no prior positive price.
func (p *RandomPriceProvider) FetchLatestPrices(
	ctx context.Context,
	stocks []models.Stock,
) ([]StockPriceQuote, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	quotes := make([]StockPriceQuote, 0, len(stocks))
	for _, stock := range stocks {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		symbol := strings.ToUpper(strings.TrimSpace(stock.Symbol))
		if symbol == "" {
			continue
		}

		var next float64
		if stock.Price > 0 {
			delta := (p.rng.Float64()*2 - 1) * p.jitterPct
			next = stock.Price * (1 + delta)
		} else {
			next = defaultBaselineMinINR + p.rng.Float64()*(defaultBaselineMaxINR-defaultBaselineMinINR)
		}

		rounded := math.Round(next*100) / 100
		if rounded < minStockPriceINR {
			rounded = minStockPriceINR
		}

		quotes = append(quotes, StockPriceQuote{
			Symbol: symbol,
			Price:  rounded,
		})
	}

	return quotes, nil
}
