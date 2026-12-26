package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/cryptopay"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
)

func (h *PaymentHandler) directCaller(c *gin.Context) (*cryptopay.Service, int64) {
	c.Header("Cache-Control", "private, no-store")
	user, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || user.UserID <= 0 {
		response.Unauthorized(c, "Unauthorized")
		return nil, 0
	}
	rt, err := h.paymentService.DirectUSDT(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return nil, 0
	}
	return rt.Engine, user.UserID
}

func (h *PaymentHandler) USDTAddress(c *gin.Context) {
	engine, uid := h.directCaller(c)
	if engine == nil {
		return
	}
	info, err := engine.DepositInfo(c.Request.Context(), uid)
	if err != nil || !info.Enabled || len(info.Chains) == 0 {
		response.Error(c, 503, "Deposit address unavailable")
		return
	}
	response.Success(c, info)
}

func (h *PaymentHandler) USDTHistory(c *gin.Context) {
	engine, uid := h.directCaller(c)
	if engine == nil {
		return
	}
	history, err := engine.UserDepositHistory(c.Request.Context(), uid, 30)
	if err != nil {
		response.Error(c, 503, "Deposit history unavailable")
		return
	}
	cfg := engine.Config()
	response.Success(c, gin.H{"deposits": history, "chains": cfg.Chains, "enabled": cfg.Enabled, "min_amount": cfg.CreditMinAmount, "max_amount": cfg.CreditMaxAmount})
}

func (h *PaymentHandler) USDTVerify(c *gin.Context) {
	engine, uid := h.directCaller(c)
	if engine == nil {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var req cryptopay.UserDepositTxVerifyRequest
	if c.ShouldBindJSON(&req) != nil {
		response.BadRequest(c, "Invalid transaction")
		return
	}
	result, err := engine.VerifyUserDepositTx(c.Request.Context(), uid, req)
	var limited *cryptopay.UserTxVerifyRateLimitError
	switch {
	case err == nil:
		response.Success(c, result)
	case errors.As(err, &limited):
		c.Header("Retry-After", strconv.Itoa(max(1, limited.RetryAfterSeconds)))
		response.Error(c, 429, "Too many requests")
	case errors.Is(err, cryptopay.ErrUserTxVerifyInvalidChain), errors.Is(err, cryptopay.ErrUserTxVerifyInvalidTxHash), errors.Is(err, cryptopay.ErrUserTxVerifyInvalid):
		response.BadRequest(c, "Invalid network or transaction hash")
	default:
		response.Error(c, 503, "Transaction verification unavailable")
	}
}
