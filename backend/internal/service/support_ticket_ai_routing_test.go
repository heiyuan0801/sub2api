package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The fixture supplies provider predictions separately from expected decisions.
// This exercises the routing contract, not the external model's accuracy.
func TestSupportTicketRoutingCorpus(t *testing.T) {
	raw, err := os.ReadFile("testdata/support_ticket_routing.json")
	require.NoError(t, err)
	var cases []struct {
		ID, Subject, Body, Choice, Want string
		Confidence                      json.RawMessage
	}
	require.NoError(t, json.Unmarshal(raw, &cases))
	require.Len(t, cases, 20)
	ai := NewSupportTicketAI(nil, &panelRateLimitSettingRepo{}, ticketTestCipher{}, nil)
	key := "synthetic-router-token"
	cfg, err := ai.prepareRouting(t.Context(), TicketAISettingsInput{Enabled: true, APIKey: &key})
	require.NoError(t, err)
	for _, tc := range cases {
		t.Run(tc.ID, func(t *testing.T) {
			job := ticketAIJob{subject: tc.Subject, initialBody: tc.Body, body: "private-followup", role: "user", route: "pending", chat: true}
			if RequestsTicketHandoff(job.subject) || RequestsTicketHandoff(job.initialBody) {
				require.Equal(t, "human", tc.Want)
				answer, err := ai.diagnose(t.Context(), job)
				require.NoError(t, err)
				require.True(t, answer.Handoff)
				require.Empty(t, answer.Reply)
				return
			}
			ai.client.Transport = ticketTransport(func(req *http.Request) (*http.Response, error) {
				deadline, ok := req.Context().Deadline()
				require.True(t, ok)
				require.LessOrEqual(t, time.Until(deadline), 10*time.Second)
				var data struct{ State string }
				require.NoError(t, json.NewDecoder(req.Body).Decode(&data))
				require.Contains(t, data.State, tc.Subject)
				require.Contains(t, data.State, ticketAIText(tc.Body, 2500))
				require.NotContains(t, data.State, "private-followup")
				require.NotContains(t, data.State, "EXAMPLE-")
				route := map[string]any{"type": "choice", "choice": tc.Choice}
				if tc.Confidence != nil {
					route["confidence"] = tc.Confidence
				}
				response, err := json.Marshal(map[string]any{"answers": map[string]any{"route": route}})
				require.NoError(t, err)
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(response)))}, nil
			})
			result, err := ai.classify(t.Context(), cfg, ticketRouteText(job))
			require.NoError(t, err)
			require.Equal(t, tc.Want, result.staffRoute())
		})
	}
}

func TestSupportTicketRoutingPrivacy(t *testing.T) {
	job := ticketAIJob{
		subject: "HTTP 502 user@example.org CF-Ray: trace-example",
		initialBody: "订单号：EXAMPLE-CN\n验证码：654321\n+1 (202) 555-0142\n4242 4242 4242 4242\nCVV: 987\n" +
			"X-Request-ID: client-test\nhttps://example.org/secret\nCookie: session=hidden\nAuthorization: Bearer secret\nAPI Key：exampleKey\n密碼：examplePassword\n" +
			"192.0.2.42\n123456789012abcdeffedcba98765432\nraw-trace\n" + strings.Repeat("测", 2600),
		body: "private-followup", requestID: "client:raw-trace",
	}
	state := ticketRouteText(job)
	require.Contains(t, state, "HTTP 502")
	require.Len(t, []rune(state), 2500)
	for _, secret := range []string{"example.org", "trace-example", "EXAMPLE-CN", "654321", "555", "4242", "987", "client-test", "secret", "exampleKey", "examplePassword", "hidden", "192.0.2.42", "abcdeffedcba", "raw-trace", "private-followup"} {
		require.NotContains(t, state, secret)
	}
}

func TestSupportTicketRoutingDeadline(t *testing.T) {
	ai := NewSupportTicketAI(nil, &panelRateLimitSettingRepo{}, ticketTestCipher{}, nil)
	key := "test-router-credential"
	ai.client.Transport = ticketTransport(func(req *http.Request) (*http.Response, error) {
		<-req.Context().Done()
		return nil, req.Context().Err()
	})
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	_, err := ai.TestRouting(ctx, TicketAISettingsInput{APIKey: &key})
	require.ErrorIs(t, ctx.Err(), context.DeadlineExceeded)
	require.ErrorIs(t, err, errTicketAIProvider)
	require.NotContains(t, err.Error(), key)
}

func TestSupportTicketRoutingLateResult(t *testing.T) {
	ai := NewSupportTicketAI(nil, &panelRateLimitSettingRepo{}, ticketTestCipher{}, nil)
	key := "test-router-credential"
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	ai.client.Transport = ticketTransport(func(req *http.Request) (*http.Response, error) {
		cancel()
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"answers":{"route":{"type":"choice","choice":"engineering","confidence":1}}}`))}, nil
	})
	result, err := ai.TestRouting(ctx, TicketAISettingsInput{APIKey: &key})
	require.ErrorIs(t, err, errTicketAIProvider)
	require.Empty(t, result.Choice)
}
