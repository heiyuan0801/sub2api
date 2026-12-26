package handler

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type proofCache struct {
	service.TotpCache
	key string
}

func (p proofCache) HasStepUpGrant(_ context.Context, uid int64, key string) (bool, error) {
	return uid == 77 && key == p.key, nil
}
func TestFundsProof(t *testing.T) {
	for _, tc := range []struct {
		role, auth, sid, proof string
		want                   int
	}{
		{"admin", "jwt", "a", "a", 204}, {"admin", "jwt", "a", "funds:a", 204}, {"admin", "jwt", "a", "funds:b", 403}, {"admin", "jwt", "", "", 403}, {"admin", "admin_api_key", "a", "a", 403}, {"user", "jwt", "a", "a", 403}, {"admin", "jwt", "a", "", 403},
	} {
		r := gin.New()
		h := NewTotpHandler(service.NewTotpService(nil, nil, proofCache{key: tc.proof}, nil, nil, nil))
		r.POST("/", func(c *gin.Context) {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 77})
			c.Set(string(middleware.ContextKeyUserRole), tc.role)
			c.Set(middleware.ContextKeySessionID, tc.sid)
			c.Set("auth_method", tc.auth)
		}, h.RequireFundsProof, func(c *gin.Context) { c.Status(204) })
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("POST", "/", nil))
		require.Equal(t, tc.want, w.Code, tc)
		if tc.auth == "jwt" && tc.sid == "a" && tc.proof == "" {
			require.Contains(t, w.Body.String(), "STEP_UP_REQUIRED")
		}
	}
}
