package admin

import (
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestLocalUSDTSettingsRequireAdminSession(t *testing.T) {
	h := new(PaymentHandler)
	for _, handler := range []gin.HandlerFunc{h.LocalUSDTReport, h.SaveLocalUSDT} {
		for _, tt := range []struct{ method, role string }{{"", ""}, {"jwt", "user"}, {"admin_api_key", "admin"}} {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Set("auth_method", tt.method)
			c.Set(string(middleware.ContextKeyUserRole), tt.role)
			handler(c)
			require.Equal(t, 403, w.Code)
			require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
		}
	}
}

func TestUSDTSettingsRequireAdminSession(t *testing.T) {
	for _, tt := range []struct {
		method, role string
		allowed      bool
	}{
		{"", "", false}, {"jwt", "user", false}, {"admin_api_key", "admin", false}, {"jwt", "admin", true},
	} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Set("auth_method", tt.method)
		c.Set(string(middleware.ContextKeyUserRole), tt.role)
		require.Equal(t, tt.allowed, directOperator(c))
		require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
		if !tt.allowed {
			require.Equal(t, 403, w.Code)
		}
	}
}
