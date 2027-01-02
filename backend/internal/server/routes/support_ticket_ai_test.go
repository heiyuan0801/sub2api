package routes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type ticketAISettingStub struct {
	service.SettingRepository
	enabled bool
}

func (r *ticketAISettingStub) GetValue(_ context.Context, setting string) (string, error) {
	if !r.enabled {
		return "", service.ErrSettingNotFound
	}
	if setting == "support_ticket_ai_routing" {
		return `{"enabled":true,"model":"vllm-sr/mobius-1","base_url":"https://app.vllm-sr.ai/v1","ciphertext":"secret-2"}`, nil
	}
	return `{"enabled":true,"model":"hidden-model","base_url":"https://private.example.test/v1","ciphertext":"encrypted-secret"}`, nil
}

type ticketAIStoreStub struct {
	service.SupportTicketRepository
	owner int64
	input service.NewSupportTicket
	actor service.SupportTicketActor
}

func (r *ticketAIStoreStub) Create(_ context.Context, userID int64, input service.NewSupportTicket) (*service.SupportTicketDetail, error) {
	r.owner, r.input = userID, input
	return &service.SupportTicketDetail{}, nil
}
func (r *ticketAIStoreStub) Handoff(_ context.Context, actor service.SupportTicketActor, id int64) (*service.SupportTicketDetail, error) {
	r.actor = actor
	return &service.SupportTicketDetail{Ticket: service.SupportTicket{ID: id}}, nil
}

func TestSupportTicketAIRoutes(t *testing.T) {
	tickets := &ticketAIStoreStub{}
	settings := &ticketAISettingStub{}
	settingSvc := service.NewSettingService(settings, nil)
	h := handler.NewSupportTicketHandler(tickets, service.NewSupportTicketAI(nil, settings, nil, nil), settingSvc)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		if auth := c.GetHeader("Authorization"); auth != "" {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 51})
			c.Set("auth_method", auth)
		}
	})
	registerSupportTicketRoutes(engine.Group("/api/v1"), h, false)
	registerSupportTicketRoutes(engine.Group("/api/v1/admin"), h, true)
	call := func(method, path, auth, body string, status int) string {
		t.Helper()
		r := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		r.Header.Set("Authorization", auth)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, r)
		require.Equal(t, status, w.Code)
		return w.Body.String()
	}
	const user = "/support/tickets"
	const admin = "/admin/support/tickets"
	const jwt = service.AuditAuthMethodJWT
	// 旧版单一管理密钥没有可独立授权的 Principal。
	call("GET", admin, service.AuditAuthMethodAdminAPIKey, "", http.StatusForbidden)
	call("POST", admin+"/18/messages", service.AuditAuthMethodAdminAPIKey, `{"body":"reply"}`, http.StatusForbidden)
	call("POST", admin+"/18/close", service.AuditAuthMethodAdminAPIKey, "", http.StatusForbidden)
	call("GET", user+"/ai", "", "", http.StatusUnauthorized)
	call("GET", admin+"/ai", "api_key", "", http.StatusForbidden)
	call("POST", admin+"/ai/test", "api_key", "{}", http.StatusForbidden)
	call("PUT", admin+"/ai", "api_key", "{}", http.StatusForbidden)
	call("GET", admin+"/ai/routing", "api_key", "", http.StatusForbidden)
	call("PUT", admin+"/ai/routing", "api_key", "{}", http.StatusForbidden)
	call("POST", admin+"/ai/routing/test", "api_key", "{}", http.StatusForbidden)
	call("GET", user+"?route=engineering", jwt, "", http.StatusBadRequest)
	call("GET", admin+"?route=unsupported", jwt, "", http.StatusBadRequest)
	const body = `{"user_id":99,"subject":"help","body":"why?","use_ai":true}`
	call("POST", user, jwt, body, http.StatusCreated)
	require.False(t, tickets.input.UseAI)
	settings.enabled = true
	availability := call("GET", user+"/ai", jwt, "", http.StatusOK)
	require.JSONEq(t, `{"code":0,"message":"success","data":{"enabled":true,"routing_enabled":true}}`, availability)
	result := call("GET", admin+"/ai", jwt, "", http.StatusOK)
	require.Contains(t, result, "hidden-model")
	require.NotContains(t, result, "encrypted-secret")
	require.NotContains(t, result, "ciphertext")
	call("POST", user, jwt, body, http.StatusCreated)
	require.Equal(t, int64(51), tickets.owner)
	require.True(t, tickets.input.UseAI)
	require.False(t, tickets.input.UseRouting)
	call("POST", user, jwt, `{"subject":"help","body":"why?","use_routing":true}`, http.StatusCreated)
	require.True(t, tickets.input.UseRouting)
	require.False(t, tickets.input.UseAI)
	router := call("GET", admin+"/ai/routing", jwt, "", http.StatusOK)
	require.Contains(t, router, "vllm-sr/mobius-1")
	require.NotContains(t, router, "secret-2")
	call("POST", user+"/18/handoff", jwt, `{"staff":true}`, http.StatusOK)
	require.Equal(t, service.SupportTicketActor{UserID: 51}, tickets.actor)
	call("POST", admin+"/18/handoff", jwt, "{}", http.StatusOK)
	require.True(t, tickets.actor.Staff)
}
