package service

import (
	"context"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	SupportTicketOpen     = "open"
	SupportTicketAnswered = "answered"
	SupportTicketClosed   = "closed"
)

var (
	ErrSupportTicketNotFound = infraerrors.NotFound("SUPPORT_TICKET_NOT_FOUND", "Ticket not found")
	ErrSupportTicketClosed   = infraerrors.Conflict("SUPPORT_TICKET_CLOSED", "This ticket is closed")
	ErrTicketImageNotFound   = infraerrors.NotFound("SUPPORT_TICKET_IMAGE_NOT_FOUND", "Ticket image not found")
)

type SupportTicket struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Subject   string    `json:"subject"`
	RequestID string    `json:"request_id"`
	Status    string    `json:"status"`
	AIState   string    `json:"ai_state"`
	AIRoute   string    `json:"ai_route,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type SupportTicketMessage struct {
	ID          int64                     `json:"id"`
	Role        string                    `json:"role"`
	Body        string                    `json:"body"`
	CreatedAt   time.Time                 `json:"created_at"`
	Attachments []SupportTicketAttachment `json:"attachments,omitempty"`
}

type SupportTicketAttachment struct {
	ID          int64  `json:"id"`
	FileName    string `json:"file_name"`
	ContentType string `json:"content_type"`
	Size        int    `json:"size"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
}

type SupportTicketImage struct {
	SupportTicketAttachment
	Data []byte `json:"-"`
}

type SupportTicketDetail struct {
	Ticket   SupportTicket          `json:"ticket"`
	Messages []SupportTicketMessage `json:"messages"`
}

type NewSupportTicket struct {
	UseAI      bool   `json:"use_ai"`
	UseRouting bool   `json:"use_routing"`
	Subject    string `json:"subject"`
	RequestID  string `json:"request_id"`
	NewSupportTicketMessage
}

type NewSupportTicketMessage struct {
	Body   string               `json:"body"`
	Images []SupportTicketImage `json:"-"`
}

type SupportTicketActor struct {
	UserID     int64
	Staff      bool
	RecordRead bool
}

type SupportTicketRepository interface {
	List(ctx context.Context, actor SupportTicketActor, status, route string, offset int64, limit int) ([]SupportTicket, int64, error)
	Get(ctx context.Context, actor SupportTicketActor, id int64) (*SupportTicketDetail, error)
	Create(ctx context.Context, userID int64, input NewSupportTicket) (*SupportTicketDetail, error)
	Reply(ctx context.Context, actor SupportTicketActor, id int64, input NewSupportTicketMessage) (*SupportTicketDetail, error)
	Handoff(ctx context.Context, actor SupportTicketActor, id int64) (*SupportTicketDetail, error)
	Close(ctx context.Context, actor SupportTicketActor, id int64) (*SupportTicketDetail, error)
	GetAttachment(ctx context.Context, actor SupportTicketActor, ticketID, attachmentID int64) (*SupportTicketImage, error)
}
