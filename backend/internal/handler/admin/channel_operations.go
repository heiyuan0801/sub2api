package admin

import (
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func ProvideChannelHandler(cache *service.BillingCacheService, keys *service.APIKeyService, ops *service.OperationsService, gateway *service.GatewayService, groups service.GroupRepository, channels *service.ChannelService, billing *service.BillingService, pricing *service.PricingService, accounts service.AccountRepository) *ChannelHandler {
	h := NewChannelHandler(channels, billing, pricing, accounts)
	h.operations = ops
	h.opsBilling = cache
	h.opsKeys = keys
	h.gateway = gateway
	h.groups = groups
	return h
}

func (h *ChannelHandler) Operations(c *gin.Context) {
	ctx := c.Request.Context()
	data, err := h.operations.Snapshot(ctx)
	if response.ErrorFrom(c, err) {
		return
	}
	c.Header("Cache-Control", "private, no-store")
	response.Success(c, gin.H{"snapshot": data, "policy": h.operations.Policy(ctx)})
}

func (h *ChannelHandler) SaveOperations(c *gin.Context) {
	var p service.OperationsPolicy
	if c.ShouldBindJSON(&p) != nil || !p.Valid() {
		response.BadRequest(c, "Invalid operations policy")
		return
	}
	if response.ErrorFrom(c, h.operations.Save(c.Request.Context(), p)) {
		return
	}
	response.Success(c, p)
}

func (h *ChannelHandler) CheckPricing(c *gin.Context) {
	ctx := c.Request.Context()
	id, err := strconv.ParseInt(c.Query("group_id"), 10, 64)
	model := strings.TrimSpace(c.Query("model"))
	if err != nil || id < 1 || len(model) > 256 {
		response.BadRequest(c, "Invalid group or model")
		return
	}
	g, err := h.groups.GetByID(ctx, id)
	if response.ErrorFrom(c, err) {
		return
	}
	models := []string{model}
	if model == "" {
		models = h.gateway.GetAvailableModels(ctx, &id, g.Platform)
	}
	prices := []service.PriceReview{}
	for _, name := range models {
		if ctx.Err() != nil {
			return
		}
		prices = append(prices, h.gateway.ReviewPrice(ctx, g, name))
	}
	response.Success(c, prices)
}
