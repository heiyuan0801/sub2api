package service

import (
	"context"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

var ErrMissingRequestPrice = infraerrors.ServiceUnavailable("MODEL_PRICE_MISSING", "No price is configured for this model")

type PriceReview struct {
	Model      string      `json:"model"`
	Billed     string      `json:"billed"`
	Upstream   string      `json:"upstream"`
	Mode       BillingMode `json:"mode"`
	Source     string      `json:"source"`
	Rate       float64     `json:"rate"`
	TimeRate   float64     `json:"time_rate"`
	Input      *float64    `json:"input"`
	Output     *float64    `json:"output"`
	PerRequest *float64    `json:"per_request"`
	Status     string      `json:"status"`
}

// Preview the standard text price at the first token tier without a user's
// private overrides. An explicit zero price is different from an absent rate.
func (s *GatewayService) ReviewPrice(ctx context.Context, g *Group, model string) PriceReview {
	key := &APIKey{Group: g, GroupID: &g.ID}
	d := s.inflightEstimateDeps()
	primary, fallbacks, upstream := inflightBillingModelCandidates(ctx, d, key, model)
	at := time.Now()
	rate, _ := computePeakAwareMultipliers(key, g.RateMultiplier, at)
	result := PriceReview{Model: model, Upstream: upstream, Rate: rate, TimeRate: 1, Status: "missing"}
	if g.Platform == PlatformMuse && model == MuseVideoModel {
		if LookupVideoModelPrice(g.VideoModelPrices, model, "") != nil {
			result.Status = "configured"
			result.Source = "group"
			result.Billed = model
			result.Mode = "video"
		}
		return result
	}
	if d.resolver == nil {
		return result
	}
	inspect := func(models []string) bool {
		for _, name := range models {
			price := d.resolver.Resolve(ctx, PricingInput{Model: name, GroupID: &g.ID, Group: g})
			if price == nil {
				continue
			}
			token := d.resolver.GetIntervalPricing(price, 1)
			if token == nil && price.DefaultPerRequestPrice == 0 && len(price.RequestTiers) == 0 && (price.channelPricing == nil || price.channelPricing.PerRequestPrice == nil) {
				continue
			}
			result.Billed = name
			result.Mode = price.Mode
			result.Source = price.Source
			result.TimeRate = resolvedChannelTimeMultiplier(price, at)
			result.Status = "configured"
			if token != nil {
				input, output := token.InputPricePerToken*1e6, token.OutputPricePerToken*1e6
				result.Input = &input
				result.Output = &output
			}
			if price.channelPricing != nil {
				result.PerRequest = price.channelPricing.PerRequestPrice
			}
			return true
		}
		return false
	}
	if !inspect(append(primary, fallbacks...)) && d.accountMappedModels != nil {
		inspect(d.accountMappedModels(ctx, key, upstream))
	}
	if rate == 0 && result.Status == "missing" {
		result.Status = "free"
	}
	return result
}

func (d inflightEstimateDeps) zeroPriceConfigured(ctx context.Context, key *APIKey, model string) bool {
	if d.resolver == nil {
		return false
	}
	primary, fallbacks, _ := inflightBillingModelCandidates(ctx, d, key, model)
	for _, name := range append(primary, fallbacks...) {
		r := d.resolver.Resolve(ctx, PricingInput{Model: name, GroupID: key.GroupID, Group: key.Group})
		if r == nil || r.channelPricing == nil {
			continue
		}
		p := r.channelPricing
		if p.PerRequestPrice != nil && *p.PerRequestPrice == 0 || p.InputPrice != nil && *p.InputPrice == 0 && p.OutputPrice != nil && *p.OutputPrice == 0 {
			return true
		}
	}
	return false
}
