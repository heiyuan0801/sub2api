package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"
)

type ticketAIJob struct {
	id, ownerID, messageID         int64
	subject, requestID, body, role string
	attempt                        int
	chat                           bool
	route                          string
	initialBody                    string
}

type ticketAIAnswer struct {
	route   string // Never populated from a chat completion.
	Reply   string `json:"reply"`
	Handoff bool   `json:"handoff"`
}

func (s *SupportTicketAI) Start() {
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel, s.done = cancel, make(chan struct{})
	go func() {
		defer close(s.done)
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			for range 8 {
				if ctx.Err() != nil {
					return
				}
				ok, err := s.processNext(ctx)
				if err != nil && ctx.Err() == nil {
					// Do not log SQL parameters, customer messages or provider errors.
					slog.Warn("Support AI queue unavailable")
				}
				if !ok || err != nil {
					break
				}
			}
		}
	}()
}

func (s *SupportTicketAI) Stop() {
	if s != nil && s.cancel != nil {
		s.cancel()
		<-s.done
	}
}

// A pending ticket is its own durable queue entry. A new customer message
// supersedes any previous one. No row locks are held during provider calls.
func (s *SupportTicketAI) claim(ctx context.Context) (ticketAIJob, error) {
	var j ticketAIJob
	err := s.db.QueryRowContext(ctx, `WITH candidate AS (
        SELECT id FROM support_tickets WHERE (ai_state='pending' OR ai_route='pending') AND status='open' AND ai_due_at<=now()
        ORDER BY ai_due_at,id LIMIT 1 FOR UPDATE SKIP LOCKED
    ), claimed AS (
        UPDATE support_tickets t SET ai_due_at=now()+interval '90 seconds',ai_attempts=t.ai_attempts+1
        FROM candidate c WHERE t.id=c.id RETURNING t.id,t.user_id,t.subject,t.request_id,t.ai_attempts,t.ai_state,t.ai_route
    )
    SELECT c.id,c.user_id,c.subject,c.request_id,c.ai_attempts,m.id,m.body,m.role,
        c.ai_state='pending',c.ai_route,
        CASE WHEN c.ai_route='pending' THEN (SELECT body FROM support_ticket_messages
            WHERE ticket_id=c.id ORDER BY id LIMIT 1) ELSE '' END
    FROM claimed c JOIN LATERAL (SELECT id,body,role FROM support_ticket_messages
        WHERE ticket_id=c.id ORDER BY id DESC LIMIT 1) m ON true`).
		Scan(&j.id, &j.ownerID, &j.subject, &j.requestID, &j.attempt, &j.messageID, &j.body, &j.role, &j.chat, &j.route, &j.initialBody)
	return j, err
}

func (s *SupportTicketAI) reserve(ctx context.Context, ownerID int64) (bool, error) {
	// A limit only pauses automation. It must never prevent talking to staff.
	result, err := s.db.ExecContext(ctx, `INSERT INTO support_ticket_ai_limits AS l
        (user_id,minute_start,day_start,minute_count,day_count) VALUES ($1,now(),now(),1,1)
        ON CONFLICT (user_id) DO UPDATE SET
          minute_start=CASE WHEN l.minute_start<=now()-interval '1 minute' THEN now() ELSE l.minute_start END,
          minute_count=CASE WHEN l.minute_start<=now()-interval '1 minute' THEN 1 ELSE l.minute_count+1 END,
          day_start=CASE WHEN l.day_start<=now()-interval '24 hours' THEN now() ELSE l.day_start END,
          day_count=CASE WHEN l.day_start<=now()-interval '24 hours' THEN 1 ELSE l.day_count+1 END
        WHERE (l.minute_start<=now()-interval '1 minute' OR l.minute_count<6)
          AND (l.day_start<=now()-interval '24 hours' OR l.day_count<60)`, ownerID)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

func (s *SupportTicketAI) processNext(ctx context.Context) (bool, error) {
	jobCtx, cancel := context.WithTimeout(ctx, 55*time.Second)
	defer cancel()
	job, err := s.claim(jobCtx)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	answer, err := s.diagnose(jobCtx, job)
	if ctx.Err() != nil {
		return true, ctx.Err()
	} // a replacement worker can recover the lease
	if err != nil {
		slog.Warn("Support AI unavailable, leaving ticket open for staff", "ticket_id", job.id)
		answer = ticketAIAnswer{Handoff: true, route: answer.route}
	}
	saveCtx, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	return true, s.finish(saveCtx, job, answer)
}

func (s *SupportTicketAI) diagnose(ctx context.Context, j ticketAIJob) (ticketAIAnswer, error) {
	manual := ticketAIAnswer{Handoff: true}
	if j.attempt > 2 || j.role != "user" || RequestsTicketHandoff(j.body) ||
		RequestsTicketHandoff(j.initialBody) || RequestsTicketHandoff(j.subject) {
		return manual, nil
	}
	ok, err := s.reserve(ctx, j.ownerID)
	if !ok || err != nil {
		return manual, err
	}
	// Classification determines the label and diagnostic scope, never whether
	// the customer gets an answer. Follow-ups reuse the original route.
	if j.route == "pending" {
		j.route = s.routeTicket(ctx, j)
		manual.route = j.route
	}
	if !j.chat {
		return manual, nil
	}
	answer, err := s.diagnoseChat(ctx, j)
	answer.route = manual.route
	return answer, err
}

// Recheck the lease immediately before each external call. Staff takeover,
// closing a ticket or posting a newer message supersedes the old job.
func (s *SupportTicketAI) current(ctx context.Context, j ticketAIJob) (bool, error) {
	var current bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM support_tickets WHERE id=$1 AND user_id=$2
        AND status='open' AND (ai_state='pending' OR ai_route='pending') AND ai_attempts=$3 AND
        (SELECT max(id) FROM support_ticket_messages WHERE ticket_id=$1)=$4)`, j.id, j.ownerID, j.attempt, j.messageID).Scan(&current)
	return current, err
}

func (s *SupportTicketAI) routeTicket(ctx context.Context, j ticketAIJob) string {
	c, err := s.routingConfig(ctx)
	if err != nil || !c.Enabled {
		return "failed"
	}
	if current, err := s.current(ctx, j); err != nil || !current {
		return "failed"
	}
	result, err := s.classify(ctx, c, ticketRouteText(j))
	if err != nil {
		return "failed"
	}
	if latest, err := s.routingConfig(ctx); err != nil || latest != c {
		return "failed"
	}
	return result.staffRoute()
}

func (s *SupportTicketAI) diagnoseChat(ctx context.Context, j ticketAIJob) (ticketAIAnswer, error) {
	manual := ticketAIAnswer{Handoff: true}
	c, err := s.config(ctx)
	if err != nil || !c.Enabled {
		return manual, err
	}
	question, err := s.question(ctx, j)
	if err != nil {
		return manual, err
	}
	if current, err := s.current(ctx, j); err != nil || !current {
		return manual, err
	}
	content, err := s.complete(ctx, c, ticketAIInstructions, question)
	if err != nil {
		return manual, err
	}
	latest, err := s.config(ctx)
	if err != nil || latest != c {
		return manual, err
	}
	return parseTicketAIAnswer(content)
}

func parseTicketAIAnswer(content string) (ticketAIAnswer, error) {
	var answer ticketAIAnswer
	if json.Unmarshal([]byte(extractTranslationJSON(content)), &answer) != nil {
		return ticketAIAnswer{}, errTicketAIProvider
	}
	answer.Reply = strings.TrimSpace(answer.Reply)
	if answer.Reply == "" || utf8.RuneCountInString(answer.Reply) > 3000 || strings.ContainsRune(answer.Reply, 0) ||
		strings.Contains(strings.ToLower(answer.Reply), "<think") || ticketSensitiveText.MatchString(answer.Reply) ||
		strings.Contains(strings.ToLower(answer.Reply), "://") {
		return ticketAIAnswer{}, errTicketAIProvider
	}
	return answer, nil
}

func (s *SupportTicketAI) finish(ctx context.Context, j ticketAIJob, answer ticketAIAnswer) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// Same lock order as a staff reply or a user closing the conversation.
	var locked, latest int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM support_tickets WHERE id=$1 AND user_id=$2
        AND status='open' AND (ai_state='pending' OR ai_route='pending') AND ai_attempts=$3 FOR UPDATE`, j.id, j.ownerID, j.attempt).Scan(&locked)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err = tx.QueryRowContext(ctx, `SELECT id FROM support_ticket_messages WHERE ticket_id=$1
        ORDER BY id DESC LIMIT 1`, j.id).Scan(&latest); err != nil {
		return err
	}
	if latest != j.messageID {
		return nil
	}

	if answer.Reply != "" {
		_, err = tx.ExecContext(ctx, `WITH reply AS (
            INSERT INTO support_ticket_messages(ticket_id,role,body,created_at) VALUES ($1,'ai',$2,clock_timestamp()) RETURNING id
        ) INSERT INTO support_ticket_email_outbox(message_id,event) SELECT id,'ai_reply' FROM reply`, j.id, answer.Reply)
		if err != nil {
			return err
		}
	}
	state, status := "replied", SupportTicketAnswered
	if answer.Handoff || answer.Reply == "" {
		state, status = "human", SupportTicketOpen
	}
	if !j.chat {
		state = "off"
	}
	_, err = tx.ExecContext(ctx, `UPDATE support_tickets SET status=$2,ai_state=$3,ai_due_at=NULL,
        ai_route=CASE WHEN ai_route='pending' THEN COALESCE(NULLIF($4,''),'failed') ELSE ai_route END,
        updated_at=clock_timestamp() WHERE id=$1`, j.id, status, state, answer.route)
	if err != nil {
		return err
	}
	return tx.Commit()
}
