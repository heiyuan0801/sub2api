package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

const supportTicketColumns = `id, user_id, subject, request_id, status, ai_state, ai_route, created_at, updated_at`
const supportTicketListScope = ` FROM support_tickets WHERE ($1 OR user_id = $2) AND ($3 = '' OR status = $3) AND ($4 = '' OR ai_route = $4)`
const supportTicketDetailScope = ` FROM support_tickets WHERE id = $1 AND ($2 OR user_id = $3)`

type supportTicketRepository struct {
	db *sql.DB
}

func NewSupportTicketRepository(db *sql.DB) service.SupportTicketRepository {
	return &supportTicketRepository{db: db}
}

func (r *supportTicketRepository) List(ctx context.Context, actor service.SupportTicketActor, status, route string, offset int64, limit int) ([]service.SupportTicket, int64, error) {
	var total int64
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*)`+supportTicketListScope, actor.Staff, actor.UserID, status, route).Scan(&total); err != nil {
		return nil, 0, err
	}
	items := make([]service.SupportTicket, 0, limit)
	if offset >= total {
		return items, total, nil
	}
	rows, err := r.db.QueryContext(ctx, `SELECT `+supportTicketColumns+supportTicketListScope+
		` ORDER BY updated_at DESC, id DESC LIMIT $5 OFFSET $6`, actor.Staff, actor.UserID, status, route, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		item, err := scanSupportTicket(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	return items, total, rows.Err()
}

func (r *supportTicketRepository) Get(ctx context.Context, actor service.SupportTicketActor, id int64) (*service.SupportTicketDetail, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	detail, err := loadSupportTicket(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if actor.RecordRead && actor.UserID > 0 {
		if actor.Staff {
			_, _ = r.db.ExecContext(ctx, `UPDATE support_tickets SET staff_last_read_at = clock_timestamp() WHERE id = $1`, id)
		} else {
			_, _ = r.db.ExecContext(ctx, `UPDATE support_tickets SET user_last_read_at = clock_timestamp() WHERE id = $1 AND user_id = $2`, id, actor.UserID)
		}
	}
	return detail, nil
}

func (r *supportTicketRepository) Create(ctx context.Context, userID int64, input service.NewSupportTicket) (*service.SupportTicketDetail, error) {
	actor := service.SupportTicketActor{UserID: userID}
	return r.mutate(ctx, actor, func(tx *sql.Tx) (int64, error) {
		manual := (input.UseAI || input.UseRouting) &&
			(service.RequestsTicketHandoff(input.Subject) || service.RequestsTicketHandoff(input.Body))
		var id int64
		err := tx.QueryRowContext(ctx, `INSERT INTO support_tickets
            (user_id, subject, request_id, user_last_read_at, ai_state, ai_route, ai_due_at)
            VALUES ($1, $2, $3, clock_timestamp(), CASE WHEN $6 THEN 'human' WHEN $4 THEN 'pending' ELSE 'off' END,
                CASE WHEN $5 THEN 'pending' ELSE '' END,
                CASE WHEN $4 OR $5 THEN clock_timestamp() + interval '1 second' END) RETURNING id`,
			userID, input.Subject, input.RequestID, input.UseAI && !manual, input.UseRouting && !manual, manual).Scan(&id)
		if err != nil {
			return 0, err
		}
		err = insertSupportTicketMessage(ctx, tx, id, userID, "user", service.SupportTicketEmailCreated, input.NewSupportTicketMessage)
		return id, err
	})
}

func (r *supportTicketRepository) Reply(ctx context.Context, actor service.SupportTicketActor, id int64, input service.NewSupportTicketMessage) (*service.SupportTicketDetail, error) {
	return r.mutate(ctx, actor, func(tx *sql.Tx) (int64, error) {
		var status string
		// Serialize replies and closes for this ticket before writing a message.
		if err := tx.QueryRowContext(ctx, `SELECT status`+supportTicketDetailScope+` FOR UPDATE`, id, actor.Staff, actor.UserID).Scan(&status); err != nil {
			return 0, supportTicketLookupError(err)
		}
		if status == service.SupportTicketClosed {
			return 0, service.ErrSupportTicketClosed
		}
		role, newStatus, emailEvent := "user", service.SupportTicketOpen, service.SupportTicketEmailUserReply
		if actor.Staff {
			role, newStatus, emailEvent = "staff", service.SupportTicketAnswered, service.SupportTicketEmailStaffReply
		}
		if err := insertSupportTicketMessage(ctx, tx, id, actor.UserID, role, emailEvent, input); err != nil {
			return 0, err
		}
		stopAI := actor.Staff || service.RequestsTicketHandoff(input.Body)
		_, err := tx.ExecContext(ctx, `UPDATE support_tickets SET status = $2, updated_at = clock_timestamp(),
            user_last_read_at = CASE WHEN NOT $4 THEN clock_timestamp() ELSE user_last_read_at END,
            staff_last_read_at = CASE WHEN $4 THEN clock_timestamp() ELSE staff_last_read_at END,
            ai_state = CASE WHEN $3 AND ai_route = 'pending' THEN 'human'
                WHEN ai_state NOT IN ('pending','replied') THEN ai_state
                WHEN $3 THEN 'human' ELSE 'pending' END,
            ai_route = CASE WHEN $3 AND ai_route = 'pending' THEN '' ELSE ai_route END,
            ai_due_at = CASE WHEN NOT $3 AND (ai_state IN ('pending','replied') OR ai_route = 'pending')
                THEN clock_timestamp() + interval '1 second' END,
            ai_attempts = 0 WHERE id = $1`, id, newStatus, stopAI, actor.Staff)
		return id, err
	})
}

// Handoff cancels the current lease and keeps all subsequent messages with staff.
func (r *supportTicketRepository) Handoff(ctx context.Context, actor service.SupportTicketActor, id int64) (*service.SupportTicketDetail, error) {
	return r.mutate(ctx, actor, func(tx *sql.Tx) (int64, error) {
		var status string
		err := tx.QueryRowContext(ctx, `SELECT status`+supportTicketDetailScope+` FOR UPDATE`, id, actor.Staff, actor.UserID).Scan(&status)
		if err != nil {
			return 0, supportTicketLookupError(err)
		}
		if status == service.SupportTicketClosed {
			return 0, service.ErrSupportTicketClosed
		}
		_, err = tx.ExecContext(ctx, `UPDATE support_tickets SET ai_state='human', ai_due_at=NULL,
            ai_route=CASE WHEN ai_route='pending' THEN '' ELSE ai_route END,
            status='open', updated_at=clock_timestamp() WHERE id=$1 AND (ai_state IN ('pending','replied') OR ai_route='pending')`, id)
		return id, err
	})
}

func (r *supportTicketRepository) Close(ctx context.Context, actor service.SupportTicketActor, id int64) (*service.SupportTicketDetail, error) {
	return r.mutate(ctx, actor, func(tx *sql.Tx) (int64, error) {
		var closedID int64
		err := tx.QueryRowContext(ctx, `UPDATE support_tickets SET status = 'closed', ai_state = 'off', ai_due_at = NULL,
            ai_route = CASE WHEN ai_route='pending' THEN '' ELSE ai_route END, updated_at = CASE
			WHEN status = 'closed' THEN updated_at ELSE clock_timestamp() END
			WHERE id = $1 AND ($2 OR user_id = $3) RETURNING id`, id, actor.Staff, actor.UserID).Scan(&closedID)
		return closedID, supportTicketLookupError(err)
	})
}

func insertSupportTicketMessage(ctx context.Context, tx *sql.Tx, ticketID, authorID int64, role, emailEvent string, input service.NewSupportTicketMessage) error {
	var messageID int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO support_ticket_messages (ticket_id, author_id, role, body, created_at)
		VALUES ($1, $2, $3, $4, clock_timestamp()) RETURNING id`, ticketID, authorID, role, input.Body).Scan(&messageID); err != nil {
		return err
	}
	for _, image := range input.Images {
		if _, err := tx.ExecContext(ctx, `INSERT INTO support_ticket_attachments (message_id, file_name, content_type, width, height, data)
			VALUES ($1, $2, $3, $4, $5, $6)`, messageID, image.FileName, image.ContentType, image.Width, image.Height, image.Data); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO support_ticket_email_outbox (message_id, event) VALUES ($1, $2)`, messageID, emailEvent)
	return err
}

func (r *supportTicketRepository) GetAttachment(ctx context.Context, actor service.SupportTicketActor, ticketID, attachmentID int64) (*service.SupportTicketImage, error) {
	var image service.SupportTicketImage
	err := r.db.QueryRowContext(ctx, `
		SELECT a.id, a.file_name, a.content_type, a.size, a.width, a.height, a.data
		FROM support_ticket_attachments AS a
		JOIN support_ticket_messages AS m ON m.id = a.message_id
		JOIN support_tickets AS t ON t.id = m.ticket_id
		WHERE a.id = $1 AND t.id = $2 AND ($3 OR t.user_id = $4)`,
		attachmentID, ticketID, actor.Staff, actor.UserID).Scan(&image.ID, &image.FileName, &image.ContentType, &image.Size, &image.Width, &image.Height, &image.Data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrTicketImageNotFound
	}
	if err != nil {
		return nil, err
	}
	return &image, nil
}

func (r *supportTicketRepository) mutate(ctx context.Context, actor service.SupportTicketActor, write func(*sql.Tx) (int64, error)) (*service.SupportTicketDetail, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	id, err := write(tx)
	if err != nil {
		return nil, err
	}
	detail, err := loadSupportTicket(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return detail, nil
}

func loadSupportTicket(ctx context.Context, tx *sql.Tx, actor service.SupportTicketActor, id int64) (*service.SupportTicketDetail, error) {
	ticket, err := scanSupportTicket(tx.QueryRowContext(ctx, `SELECT `+supportTicketColumns+supportTicketDetailScope, id, actor.Staff, actor.UserID))
	if err != nil {
		return nil, supportTicketLookupError(err)
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, role, body, created_at FROM support_ticket_messages WHERE ticket_id = $1 ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	messages := []service.SupportTicketMessage{}
	messageIndexes := make(map[int64]int)
	for rows.Next() {
		var message service.SupportTicketMessage
		if err := rows.Scan(&message.ID, &message.Role, &message.Body, &message.CreatedAt); err != nil {
			return nil, err
		}
		messageIndexes[message.ID] = len(messages)
		messages = append(messages, message)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(messages) > 0 {
		if err := loadSupportTicketAttachments(ctx, tx, id, messages, messageIndexes); err != nil {
			return nil, err
		}
	}
	return &service.SupportTicketDetail{Ticket: ticket, Messages: messages}, nil
}

func loadSupportTicketAttachments(ctx context.Context, tx *sql.Tx, ticketID int64, messages []service.SupportTicketMessage, indexes map[int64]int) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT a.message_id, a.id, a.file_name, a.content_type, a.size, a.width, a.height
		FROM support_ticket_attachments AS a
		JOIN support_ticket_messages AS m ON m.id = a.message_id
		WHERE m.ticket_id = $1 ORDER BY a.message_id, a.id`, ticketID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var messageID int64
		var attachment service.SupportTicketAttachment
		if err := rows.Scan(&messageID, &attachment.ID, &attachment.FileName, &attachment.ContentType, &attachment.Size, &attachment.Width, &attachment.Height); err != nil {
			return err
		}
		message := &messages[indexes[messageID]]
		message.Attachments = append(message.Attachments, attachment)
	}
	return rows.Err()
}

func scanSupportTicket(row interface{ Scan(...any) error }) (service.SupportTicket, error) {
	var ticket service.SupportTicket
	err := row.Scan(&ticket.ID, &ticket.UserID, &ticket.Subject, &ticket.RequestID, &ticket.Status, &ticket.AIState, &ticket.AIRoute, &ticket.CreatedAt, &ticket.UpdatedAt)
	return ticket, err
}

func supportTicketLookupError(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrSupportTicketNotFound
	}
	return err
}
