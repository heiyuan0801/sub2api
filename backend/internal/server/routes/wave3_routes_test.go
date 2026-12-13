//go:build unit

package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAutoTopUpUserRoutesRegisterWithoutConflictAndRequireJWT(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)

	r := gin.New()
	v1 := r.Group("/api/v1")

	rejectUnauth := middleware.JWTAuthMiddleware(func(c *gin.Context) {
		c.AbortWithStatus(http.StatusUnauthorized)
	})
	noopAudit := middleware.AuditLogMiddleware(func(c *gin.Context) { c.Next() })
	limiter := middleware.NewPanelRateLimiter(nil, nil)

	h := &handler.Handlers{
		User:             &handler.UserHandler{},
		APIKey:           &handler.APIKeyHandler{},
		Usage:            &handler.UsageHandler{},
		Redeem:           &handler.RedeemHandler{},
		Subscription:     &handler.SubscriptionHandler{},
		Announcement:     &handler.AnnouncementHandler{},
		ChannelMonitor:   &handler.ChannelMonitorUserHandler{},
		ChannelMonitorV2: &handler.ChannelMonitorV2Handler{},
		AvailableChannel: &handler.AvailableChannelHandler{},
		Totp:             &handler.TotpHandler{},
		Passkey:          &handler.PasskeyHandler{},
		AutoTopUp:        &handler.AutoTopUpHandler{},
	}

	require.NotPanics(t, func() {
		RegisterUserRoutes(v1, h, rejectUnauth, noopAudit, nil, limiter)
	})

	endpoints := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/payment/auto-topup"},
		{http.MethodPost, "/api/v1/payment/auto-topup/setup-intent"},
		{http.MethodPut, "/api/v1/payment/auto-topup"},
		{http.MethodDelete, "/api/v1/payment/auto-topup/payment-method"},
	}

	for _, ep := range endpoints {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(ep.method, ep.path, nil)
		r.ServeHTTP(w, req)
		require.Equal(t, http.StatusUnauthorized, w.Code, "%s %s must be matched and JWT-guarded", ep.method, ep.path)
	}
}
