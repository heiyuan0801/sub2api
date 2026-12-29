//go:build integration

package service_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	_ "github.com/Wei-Shaw/sub2api/ent/runtime" // Register schema defaults and validators for the standalone test.
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestSupportTicketAIPostgres(t *testing.T) {
	dsn := os.Getenv("SUB2API_TICKET_AI_TEST_DSN")
	if dsn == "" {
		t.Skip("requires a disposable sub2api_ticket_ai_test PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	var name string
	require.NoError(t, db.QueryRow("SELECT current_database()").Scan(&name))
	require.Equal(t, "sub2api_ticket_ai_test", name)
	require.NoError(t, repository.ApplyMigrations(ctx, db))
	require.NoError(t, repository.ApplyMigrations(ctx, db))
	tickets := repository.NewSupportTicketRepository(db)
	client := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	cfg := &config.Config{}
	cfg.Totp.EncryptionKey = strings.Repeat("aa", 32)
	cipher, err := repository.NewAESEncryptor(cfg)
	require.NoError(t, err)
	settings := repository.NewSettingRepository(client)
	ai := service.NewSupportTicketAI(db, settings, cipher, cfg)
	peer := service.NewSupportTicketAI(db, settings, cipher, cfg)
	key := "test-credential-123"
	input := service.TicketAISettingsInput{Enabled: true, Model: "test-chat", BaseURL: "https://provider.example.test/v1", APIKey: &key}
	_, err = ai.Save(ctx, input)
	require.NoError(t, err)
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, q, args...)
		require.NoError(t, err)
	}
	insert := func(q string, args ...any) int64 {
		t.Helper()
		var id int64
		require.NoError(t, db.QueryRowContext(ctx, q, args...).Scan(&id))
		return id
	}
	user := func() int64 {
		return insert("INSERT INTO users(email,password_hash) VALUES ($1,'test') RETURNING id", uuid.NewString()+"@example.test")
	}
	owner, other := user(), user()
	actor := service.SupportTicketActor{UserID: owner}
	staff := service.SupportTicketActor{UserID: other, Staff: true}
	account := insert(`INSERT INTO accounts(name,platform,type) VALUES ('private-upstream','openai','apikey') RETURNING id`)
	defer func() {
		exec("DELETE FROM ops_error_logs WHERE user_id IN ($1,$2)", owner, other)
		exec("DELETE FROM users WHERE id IN ($1,$2)", owner, other)
		exec("DELETE FROM accounts WHERE id=$1", account)
	}()
	for _, u := range []int64{owner, other} {
		model := "private-other"
		if u == owner {
			model = "test-model"
		}
		k := insert("INSERT INTO api_keys(user_id,key,name) VALUES ($1,$2,'private-key-name') RETURNING id", u, uuid.NewString())
		exec(`INSERT INTO usage_logs(user_id,api_key_id,account_id,request_id,model,requested_model,input_tokens,output_tokens,actual_cost)
          VALUES ($1,$2,$3,'client:sample-123','private-mapped-model',$4,100,42,0.1)`, u, k, account, model)
		exec(`INSERT INTO ops_error_logs(user_id,client_request_id,request_id,model,error_phase,error_type,status_code,error_message,error_body) VALUES
            ($1,'sample-123','local-123',$2,'request','rate_limit_error',429,'concurrency private-internal-error','{"secret":"private-prompt"}'),
            ($1,'sample-123','local-123','private-recovered','upstream','api_error',200,'recovered',NULL),
            ($1,'unrelated','other-id','unrelated','request','billing_error',402,'balance',NULL)`, u, model)
	}
	create := func(id string, enable bool) int64 {
		t.Helper()
		detail, err := tickets.Create(ctx, owner, service.NewSupportTicket{UseAI: enable, Subject: "Why did it fail?", RequestID: id,
			NewSupportTicketMessage: service.NewSupportTicketMessage{Body: "Error\nAuthorization: Bearer private-token"}})
		require.NoError(t, err)
		return detail.Ticket.ID
	}
	detail := func(id int64) *service.SupportTicketDetail {
		t.Helper()
		d, err := tickets.Get(ctx, actor, id)
		require.NoError(t, err)
		return d
	}
	reply := func(id int64, who service.SupportTicketActor, body string) {
		t.Helper()
		_, err := tickets.Reply(ctx, who, id, service.NewSupportTicketMessage{Body: body})
		require.NoError(t, err)
	}
	chatQuestion := func(r *http.Request) string {
		t.Helper()
		require.Equal(t, "/v1/chat/completions", r.URL.Path)
		require.Equal(t, "Bearer "+key, r.Header.Get("Authorization"))
		var data struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&data))
		require.Len(t, data.Messages, 2)
		q := data.Messages[1].Content
		require.NotContains(t, q, "private-")
		require.NotContains(t, q, "sample-123")
		return q
	}
	var inspect func(string)
	run := func(id int64) {
		t.Helper()
		exec("UPDATE support_tickets SET ai_due_at=now() WHERE id=$1", id)
		ok, err := ai.ProcessTestJob(ctx, func(r *http.Request) (*http.Response, error) {
			q := chatQuestion(r)
			require.NotNil(t, inspect)
			inspect(q)
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"{\"reply\":\"诊断结果\",\"handoff\":false}"}}]}`))}, nil
		})
		require.NoError(t, err)
		require.True(t, ok)
	}
	off := create("", false)
	require.Equal(t, "off", detail(off).Ticket.AIState)
	id := create("client:sample-123", true)
	_, err = tickets.Handoff(ctx, service.SupportTicketActor{UserID: other}, id)
	require.ErrorIs(t, err, service.ErrSupportTicketNotFound)
	inspect = func(q string) {
		require.Contains(t, q, "exact_id")
		require.Contains(t, q, "test-model")
		require.Contains(t, q, "rate_limit")
		require.Contains(t, q, "concurrency_limit")
		require.Contains(t, q, `"input_tokens":100`)
		require.NotContains(t, q, "unrelated")
		ok, err := peer.ProcessTestJob(ctx, nil)
		require.NoError(t, err)
		require.False(t, ok, "another worker cannot claim an active lease")
	}
	run(id)
	got := detail(id)
	require.Len(t, got.Messages, 2)
	require.Equal(t, "ai", got.Messages[1].Role)
	require.Equal(t, "replied", got.Ticket.AIState)
	require.Equal(t, "answered", got.Ticket.Status)
	var event string
	require.NoError(t, db.QueryRow("SELECT event FROM support_ticket_email_outbox WHERE message_id=$1", got.Messages[1].ID).Scan(&event))
	require.Equal(t, "ai_reply", event)
	reply(id, actor, "Request ID: missing-999")
	inspect = func(q string) {
		require.Contains(t, q, `"usage":[]`)
		require.Contains(t, q, `"errors":[]`)
		require.Contains(t, q, "诊断结果")
		reply(id, actor, "X-Client-Request-ID: sample-123")
	}
	run(id)
	require.Len(t, detail(id).Messages, 4, "stale reply dropped")
	inspect = func(q string) {
		require.Contains(t, q, "test-model")
		_, err := tickets.Handoff(ctx, actor, id)
		require.NoError(t, err)
	}
	run(id)
	require.Len(t, detail(id).Messages, 4)
	require.Equal(t, "human", detail(id).Ticket.AIState)
	reply(id, actor, "follow up")
	require.Equal(t, "human", detail(id).Ticket.AIState)
	id = create("", true)
	inspect = func(q string) {
		require.Contains(t, q, "recent_24h_sample")
		require.Contains(t, q, "unrelated")
		reply(id, staff, "An agent has joined.")
	}
	run(id)
	require.Len(t, detail(id).Messages, 2)
	require.Equal(t, "staff", detail(id).Messages[1].Role)
	require.Equal(t, "human", detail(id).Ticket.AIState)
	id = create("sample-123", true)
	inspect = func(q string) {
		require.Contains(t, q, "test-model")
		_, err := tickets.Close(ctx, actor, id)
		require.NoError(t, err)
	}
	run(id)
	require.Equal(t, "closed", detail(id).Ticket.Status)
	require.Len(t, detail(id).Messages, 1)
	id = create("", true)
	inspect = func(q string) {
		input.Enabled = false
		_, err := ai.Save(ctx, input)
		require.NoError(t, err)
	}
	run(id)
	require.Equal(t, "human", detail(id).Ticket.AIState)
	require.Len(t, detail(id).Messages, 1)
	input.Enabled = true
	_, err = ai.Save(ctx, input)
	require.NoError(t, err)
	id = create("", true)
	inspect = nil
	run(id)
	require.Equal(t, "human", detail(id).Ticket.AIState, "per-owner limit leaves the ticket with staff")
	require.Equal(t, "open", detail(id).Ticket.Status)

	exec("DELETE FROM support_ticket_ai_limits WHERE user_id=$1", owner)
	for _, u := range []int64{owner, other} {
		var errorID string
		require.NoError(t, db.QueryRow("SELECT id::text FROM ops_error_logs WHERE user_id=$1 AND status_code=429", u).Scan(&errorID))
		id = create("error:"+errorID, true)
		inspect = func(q string) {
			if u == owner {
				require.Contains(t, q, "concurrency_limit")
				require.Contains(t, q, `"input_tokens":100`)
				require.NotContains(t, q, "unrelated")
			} else {
				require.Contains(t, q, `"usage":[]`)
				require.Contains(t, q, `"errors":[]`)
			}
		}
		run(id)
		require.Equal(t, "replied", detail(id).Ticket.AIState)
	}

	id = create("local:local-123", true)
	inspect = func(q string) { require.Contains(t, q, "rate_limit"); require.NotContains(t, q, "unrelated") }
	run(id)
	require.Equal(t, "replied", detail(id).Ticket.AIState)
	id = create("", true)
	exec("UPDATE support_tickets SET ai_due_at=now() WHERE id=$1", id)
	ok, err := ai.ProcessTestJob(ctx, func(*http.Request) (*http.Response, error) { return nil, context.DeadlineExceeded })
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "human", detail(id).Ticket.AIState)
	require.Len(t, detail(id).Messages, 1)
	id = create("", true)
	reply(id, actor, "请转人工客服")
	reply(id, actor, "补充一下，昨晚开始报错。")
	require.Equal(t, "human", detail(id).Ticket.AIState)
	assertIdle := func(id int64) {
		t.Helper()
		var scheduled bool
		require.NoError(t, db.QueryRowContext(ctx, "SELECT ai_due_at IS NOT NULL FROM support_tickets WHERE id=$1", id).Scan(&scheduled))
		require.False(t, scheduled)
		ok, err := ai.ProcessTestJob(ctx, func(*http.Request) (*http.Response, error) {
			t.Fatal("automation should have stopped")
			return nil, context.Canceled
		})
		require.NoError(t, err)
		require.False(t, ok)
	}
	assertIdle(id)

	exec("DELETE FROM support_ticket_ai_limits WHERE user_id=$1", owner)
	routingKey := "separate-route-credential"
	_, err = ai.SaveRouting(ctx, service.TicketAISettingsInput{Enabled: true, APIKey: &routingKey})
	require.NoError(t, err)
	require.True(t, peer.RoutingAvailable(ctx))
	require.Empty(t, detail(off).Ticket.AIRoute, "historical tickets are not routed")

	route := func(chat bool, choice string, takeover bool) int64 {
		t.Helper()
		created, err := tickets.Create(ctx, owner, service.NewSupportTicket{
			UseRouting: true, UseAI: chat, Subject: "Refund my payment", RequestID: "sample-123",
			NewSupportTicketMessage: service.NewSupportTicketMessage{Body: "I paid twice sample-123 https://private-url.test user@example.org\nAuthorization: Bearer private-token"},
		})
		require.NoError(t, err)
		rid := created.Ticket.ID
		require.Equal(t, "pending", created.Ticket.AIRoute)
		reply(rid, actor, "private-followup")
		exec("UPDATE support_tickets SET ai_due_at=now() WHERE id=$1", rid)
		var calls []string
		ok, err := peer.ProcessTestJob(ctx, func(r *http.Request) (*http.Response, error) {
			calls = append(calls, r.URL.Path)
			if r.URL.Path == "/v1/chat/completions" {
				require.Equal(t, "Bearer "+key, r.Header.Get("Authorization"))
				return nil, context.DeadlineExceeded
			}
			require.Equal(t, "https://app.vllm-sr.ai/v1/systemone", r.URL.String())
			require.Equal(t, "Bearer "+routingKey, r.Header.Get("Authorization"))
			b, err := io.ReadAll(r.Body)
			require.NoError(t, err)
			require.Contains(t, string(b), "I paid twice")
			for _, secret := range []string{"sample-123", "private-", "user@example.org", "test-model", "usage", "429"} {
				require.NotContains(t, string(b), secret)
			}
			if takeover {
				reply(rid, staff, "I'll take it")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"answers":{"route":{"type":"choice","choice":"` + choice + `","confidence":0.98}}}`))}, nil
		})
		require.NoError(t, err)
		require.True(t, ok)
		expected := []string{"/v1/systemone"}
		if chat && !takeover {
			expected = append(expected, "/v1/chat/completions")
		}
		require.Equal(t, expected, calls)
		return rid
	}
	billing := route(false, "billing", false)
	require.Equal(t, "billing", detail(billing).Ticket.AIRoute)
	require.Equal(t, "off", detail(billing).Ticket.AIState)
	require.Equal(t, "open", detail(billing).Ticket.Status)
	require.Len(t, detail(billing).Messages, 2)
	reply(billing, actor, "No further classification")
	require.Equal(t, "billing", detail(billing).Ticket.AIRoute)
	engineering := route(true, "engineering", false)
	require.Equal(t, "engineering", detail(engineering).Ticket.AIRoute, "routing survives a chat error")
	require.Equal(t, "human", detail(engineering).Ticket.AIState)
	require.Equal(t, "failed", detail(route(false, "bogus", false)).Ticket.AIRoute)
	taken := route(true, "engineering", true)
	require.Empty(t, detail(taken).Ticket.AIRoute)
	require.Equal(t, "answered", detail(taken).Ticket.Status)
	items, total, err := tickets.List(ctx, staff, "open", "billing", 0, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, items, 1)
	require.Equal(t, billing, items[0].ID)

	exec("DELETE FROM support_ticket_ai_limits WHERE user_id=$1", owner)
	createBoth := func(body string) int64 {
		t.Helper()
		d, err := tickets.Create(ctx, owner, service.NewSupportTicket{
			UseAI: true, UseRouting: true, Subject: "Account question", RequestID: "client:sample-123",
			NewSupportTicketMessage: service.NewSupportTicketMessage{Body: body},
		})
		require.NoError(t, err)
		return d.Ticket.ID
	}
	checkConversationOnly := func(q string) {
		t.Helper()
		require.Contains(t, q, `"scope":"conversation_only"`)
		require.Contains(t, q, `"usage":[]`)
		require.Contains(t, q, `"errors":[]`)
		require.NotContains(t, q, "test-model")
	}
	for _, tc := range []struct {
		body, prediction, want string
		handoff                bool
	}{
		{"退款申请", `{"type":"choice","choice":"billing","confidence":0.99}`, "billing", true},
		{"How do I read an invoice?", `{"type":"choice","choice":"billing","confidence":0.97}`, "billing", false},
		{"Something went wrong", `{"type":"choice","choice":"engineering","confidence":0.79}`, "failed", false},
		{"无法使用", `{"type":"choice","choice":"engineering"}`, "failed", false},
		{"Timeout", "", "failed", false},
		{"HTTP 429", `{"type":"choice","choice":"engineering","confidence":0.96}`, "engineering", false},
	} {
		exec("DELETE FROM support_ticket_ai_limits WHERE user_id=$1", owner)
		id := createBoth(tc.body + " sample-123\nAuthorization: Bearer private-token")
		exec("UPDATE support_tickets SET ai_due_at=now() WHERE id=$1", id)
		var calls []string
		ok, err := peer.ProcessTestJob(ctx, func(r *http.Request) (*http.Response, error) {
			calls = append(calls, r.URL.Path)
			if r.URL.Path == "/v1/chat/completions" {
				q := chatQuestion(r)
				require.Contains(t, q, tc.body)
				if tc.want == "engineering" {
					require.Contains(t, q, "test-model")
				} else {
					checkConversationOnly(q)
				}
				content := `{"choices":[{"message":{"content":"{\"reply\":\"首答\",\"handoff\":false}"}}]}`
				if tc.handoff {
					content = `{"choices":[{"message":{"content":"{\"reply\":\"首答\",\"handoff\":true}"}}]}`
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(content))}, nil
			}
			require.Equal(t, "/v1/systemone", r.URL.Path)
			if tc.prediction == "" {
				return nil, context.DeadlineExceeded
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"answers":{"route":` + tc.prediction + `}}`))}, nil
		})
		require.NoError(t, err)
		require.True(t, ok)
		require.Equal(t, []string{"/v1/systemone", "/v1/chat/completions"}, calls)
		got := detail(id)
		require.Equal(t, tc.want, got.Ticket.AIRoute)
		require.Len(t, got.Messages, 2)
		require.Equal(t, "ai", got.Messages[1].Role)
		require.Equal(t, "首答", got.Messages[1].Body)
		assertIdle(id)
		if tc.handoff {
			require.Equal(t, "human", got.Ticket.AIState)
			require.Equal(t, "open", got.Ticket.Status)
			reply(id, actor, "补充说明")
			assertIdle(id)
			continue
		}
		require.Equal(t, "replied", got.Ticket.AIState)
		require.Equal(t, "answered", got.Ticket.Status)
		if tc.want != "engineering" {
			reply(id, actor, "Can you clarify? sample-123")
			inspect = checkConversationOnly
			run(id)
			require.Equal(t, tc.want, detail(id).Ticket.AIRoute)
			require.Len(t, detail(id).Messages, 4)
			assertIdle(id)
		}
	}
	imageOnly, err := tickets.Create(ctx, owner, service.NewSupportTicket{
		UseAI: true, Subject: "See screenshot",
		NewSupportTicketMessage: service.NewSupportTicketMessage{Images: []service.SupportTicketImage{{
			SupportTicketAttachment: service.SupportTicketAttachment{FileName: "private-file.png", ContentType: "image/png", Width: 1, Height: 1},
			Data:                    []byte("private-image"),
		}}},
	})
	require.NoError(t, err)
	inspect = checkConversationOnly
	run(imageOnly.Ticket.ID)
	require.Equal(t, "replied", detail(imageOnly.Ticket.ID).Ticket.AIState)

	id = createBoth("Please connect me to a real person.")
	require.Equal(t, "human", detail(id).Ticket.AIState)
	require.Empty(t, detail(id).Ticket.AIRoute)
	assertIdle(id)

	routeOnly, err := tickets.Create(ctx, owner, service.NewSupportTicket{
		UseRouting: true, Subject: "API issue", NewSupportTicketMessage: service.NewSupportTicketMessage{Body: "HTTP 500"},
	})
	require.NoError(t, err)
	require.Equal(t, "off", routeOnly.Ticket.AIState)
	handed, err := tickets.Handoff(ctx, actor, routeOnly.Ticket.ID)
	require.NoError(t, err)
	require.Equal(t, "human", handed.Ticket.AIState)
	require.Empty(t, handed.Ticket.AIRoute)
	assertIdle(routeOnly.Ticket.ID)

	// User takeover while System One is in flight cancels both automation paths,
	// even if another message arrives before the response.
	id = createBoth("Stream failed")
	exec("UPDATE support_tickets SET ai_due_at=now() WHERE id=$1", id)
	ok, err = peer.ProcessTestJob(ctx, func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "/v1/systemone", r.URL.Path)
		reply(id, actor, "请转人工")
		reply(id, actor, "还有一个问题")
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"answers":{"route":{"type":"choice","choice":"engineering","confidence":1}}}`))}, nil
	})
	require.NoError(t, err)
	require.True(t, ok)
	got = detail(id)
	require.Equal(t, "human", got.Ticket.AIState)
	require.Empty(t, got.Ticket.AIRoute)
	require.Equal(t, "open", got.Ticket.Status)
	require.Len(t, got.Messages, 3)
	assertIdle(id)
}
