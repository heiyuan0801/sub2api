package middleware

import (
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestTrafficOwnerOnly(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
	c.Set(string(ContextKeyAPIKey), &service.APIKey{ID: 24, UserID: 738025})
	finish := watchTraffic(c)
	ObserveTraffic(c, "text", 89)
	require.Empty(t, TrafficRows(738026))
	require.NotEmpty(t, TrafficRows(738025))
	c.Set(service.OpsUpstreamStatusCodeKey, 503)
	c.Status(502)
	finish()
	row := TrafficRows(738025)[0]
	require.Zero(t, row.User)
	require.Zero(t, row.Account)
	require.Zero(t, row.Upstream)
	require.Equal(t, "text", row.Model)
	require.Equal(t, "upstream", row.Cause)
	var found bool
	for _, r := range TrafficRows(0) {
		if r.User == 738025 && r.Upstream == 503 && r.Account == 89 {
			found = true
		}
	}
	require.True(t, found)
}
