//go:build unit

package routes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/pkg/adminaccess"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type ticketKeyStore struct {
	service.SupportTicketRepository
	actor  service.SupportTicketActor
	detail service.SupportTicketDetail
	reply  string
}

func (s *ticketKeyStore) List(_ context.Context, actor service.SupportTicketActor, _, _ string, _ int64, _ int) ([]service.SupportTicket, int64, error) {
	s.actor = actor
	return []service.SupportTicket{s.detail.Ticket}, 1, nil
}

func (s *ticketKeyStore) Get(_ context.Context, actor service.SupportTicketActor, _ int64) (*service.SupportTicketDetail, error) {
	s.actor = actor
	return &s.detail, nil
}

func (s *ticketKeyStore) GetAttachment(_ context.Context, actor service.SupportTicketActor, _, _ int64) (*service.SupportTicketImage, error) {
	s.actor = actor
	return &service.SupportTicketImage{
		SupportTicketAttachment: service.SupportTicketAttachment{FileName: "image.png", ContentType: "image/png"},
		Data:                    []byte("private attachment"),
	}, nil
}

func (s *ticketKeyStore) Reply(ctx context.Context, actor service.SupportTicketActor, id int64, input service.NewSupportTicketMessage) (*service.SupportTicketDetail, error) {
	s.reply = input.Body
	return s.Get(ctx, actor, id)
}

func (s *ticketKeyStore) Close(ctx context.Context, actor service.SupportTicketActor, id int64) (*service.SupportTicketDetail, error) {
	return s.Get(ctx, actor, id)
}

func TestSupportTicketAdminKeyPermissions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const read, reply, closeTicket = "tickets.read", "tickets.reply", "tickets.close"
	for _, tc := range []struct {
		name        string
		permissions []string
		full        bool
	}{
		{"default", nil, false},
		{"read", []string{read}, false},
		{"reply", []string{reply}, false},
		{"close", []string{closeTicket}, false},
		{"read-reply", []string{read, reply}, false},
		{"read-close", []string{read, closeTicket}, false},
		{"write-only", []string{reply, closeTicket}, false},
		{"all-three", []string{read, reply, closeTicket}, false},
		{"full-access", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			granted := func(permission string) bool {
				return tc.full || slices.Contains(tc.permissions, permission)
			}
			settings := service.NewSettingService(nil, nil)
			settings.SetScopedAdminKeyRepository(&scopedRouteKeys{})
			key, _, err := settings.CreateScopedAdminKey(context.Background(), service.ScopedAdminKeyInput{
				Name: "工单客服", Enabled: true, ConfirmFullAccess: tc.full,
				Policy: adminaccess.Policy{FullAccess: tc.full, GlobalPermissions: tc.permissions},
			}, 9)
			require.NoError(t, err)
			auth := middleware.NewAdminAuthMiddleware(nil, service.NewUserService(&scopedRouteUsers{}, nil, nil, nil), settings, nil)
			store := &ticketKeyStore{detail: service.SupportTicketDetail{
				Ticket:   service.SupportTicket{ID: 42, UserID: 26, Subject: "private subject"},
				Messages: []service.SupportTicketMessage{{Body: "private history"}},
			}}
			engine := gin.New()
			registerSupportTicketRoutes(engine.Group("/api/v1/admin", gin.HandlerFunc(auth)), handler.NewSupportTicketHandler(store, nil, settings), true)
			for _, op := range []struct {
				method, path string
				allowed      bool
				contains     string
			}{
				{"GET", "", granted(read), "private subject"},
				{"GET", "/42", granted(read), "private history"},
				{"GET", "/42/attachments/7", granted(read), "private attachment"},
				{"POST", "/42/messages", granted(reply), "private history"},
				{"POST", "/42/close", granted(closeTicket), "private history"},
				{"POST", "/42/handoff", false, ""},
				{"GET", "/ai", false, ""},
				{"PUT", "/ai", false, ""},
				{"POST", "/ai/test", false, ""},
				{"GET", "/ai/routing", false, ""},
				{"PUT", "/ai/routing", false, ""},
				{"POST", "/ai/routing/test", false, ""},
				{"GET", "/email-settings", false, ""},
				{"PUT", "/email-settings", false, ""},
			} {
				t.Run(op.method+op.path, func(t *testing.T) {
					store.actor = service.SupportTicketActor{}
					req := httptest.NewRequest(op.method, "/api/v1/admin/support/tickets"+op.path, strings.NewReader(`{"body":"reply text"}`))
					req.Header.Set("x-api-key", key)
					req.Header.Set("Content-Type", "application/json")
					w := httptest.NewRecorder()
					engine.ServeHTTP(w, req)
					if !op.allowed {
						require.Equal(t, http.StatusForbidden, w.Code)
						require.Zero(t, store.actor, "denied operations must not reach the repository")
						require.NotContains(t, w.Body.String(), "private")
						return
					}
					require.Equal(t, http.StatusOK, w.Code, w.Body.String())
					require.Equal(t, service.SupportTicketActor{UserID: 9, Staff: true}, store.actor)
					require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
					if op.path == "/42/messages" {
						require.Equal(t, "reply text", store.reply)
					}
					if !granted(read) {
						require.JSONEq(t, `{"code":0,"message":"success","data":{"id":42}}`, w.Body.String())
					} else {
						require.Contains(t, w.Body.String(), op.contains)
					}
				})
			}
		})
	}
}
