package notification

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

// NotificationRepository defines the interface for notification data access
type NotificationRepository interface {
	Create(ctx context.Context, notif *Notification) error
	Update(ctx context.Context, notif *Notification) error
	GetByID(ctx context.Context, id string) (*Notification, error)
	GetByUserID(ctx context.Context, userID string, limit int) ([]*Notification, error)
}

// UserPreferencesRepository defines the interface for user preferences
type UserPreferencesRepository interface {
	Create(ctx context.Context, prefs *UserPreferences) error
	Update(ctx context.Context, prefs *UserPreferences) error
	GetByUserID(ctx context.Context, userID string) (*UserPreferences, error)
}

// TemplateRepository defines the interface for template management
type TemplateRepository interface {
	Create(ctx context.Context, template *NotificationTemplate) error
	Update(ctx context.Context, template *NotificationTemplate) error
	GetByID(ctx context.Context, id string) (*NotificationTemplate, error)
	GetByName(ctx context.Context, name string) (*NotificationTemplate, error)
}

// AuditRepository defines the interface for audit logs
type AuditRepository interface {
	Create(ctx context.Context, log *AuditLog) error
	CreateBatch(ctx context.Context, logs []*AuditLog) error
	Query(ctx context.Context, filter AuditFilter) ([]*AuditLog, error)
	GetByID(ctx context.Context, id string) (*AuditLog, error)
	DeleteBefore(ctx context.Context, cutoff time.Time) (int64, error)
}

// notificationRepository implements NotificationRepository
type notificationRepository struct {
	db *sqlx.DB
}

// NewNotificationRepository creates a new notification repository
func NewNotificationRepository(db *sqlx.DB) NotificationRepository {
	return &notificationRepository{db: db}
}

func (r *notificationRepository) Create(ctx context.Context, notif *Notification) error {
	if notif.ID == "" {
		notif.ID = uuid.New().String()
	}
	
	query := `
		INSERT INTO notifications (
			id, user_id, type, provider, category, priority,
			subject, body, data, status, retry_count, max_retries,
			metadata, created_at, updated_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15
		)
	`
	
	data, _ := json.Marshal(notif.Data)
	metadata, _ := json.Marshal(notif.Metadata)
	
	_, err := r.db.ExecContext(ctx, query,
		notif.ID, notif.UserID, notif.Type, notif.Provider,
		notif.Category, notif.Priority, notif.Subject, notif.Body,
		data, notif.Status, notif.RetryCount, notif.MaxRetries,
		metadata, time.Now(), time.Now(),
	)
	
	return err
}

func (r *notificationRepository) Update(ctx context.Context, notif *Notification) error {
	query := `
		UPDATE notifications SET
			status = $2, sent_at = $3, failed_at = $4,
			error_message = $5, retry_count = $6, updated_at = $7
		WHERE id = $1
	`
	
	_, err := r.db.ExecContext(ctx, query,
		notif.ID, notif.Status, notif.SentAt, notif.FailedAt,
		notif.ErrorMessage, notif.RetryCount, time.Now(),
	)
	
	return err
}

func (r *notificationRepository) GetByID(ctx context.Context, id string) (*Notification, error) {
	query := `
		SELECT id, user_id, type, provider, category, priority,
			   subject, body, status, created_at, updated_at
		FROM notifications WHERE id = $1
	`
	
	var notif Notification
	err := r.db.GetContext(ctx, &notif, query, id)
	if err == sql.ErrNoRows {
		return nil, ErrNotificationNotFound
	}
	
	return &notif, err
}

func (r *notificationRepository) GetByUserID(ctx context.Context, userID string, limit int) ([]*Notification, error) {
	query := `
		SELECT id, user_id, type, provider, category, priority,
			   subject, body, status, created_at, updated_at
		FROM notifications
		WHERE user_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`
	
	var notifications []*Notification
	err := r.db.SelectContext(ctx, &notifications, query, userID, limit)
	
	return notifications, err
}

// userPreferencesRepository implements UserPreferencesRepository
type userPreferencesRepository struct {
	db *sqlx.DB
}

// NewUserPreferencesRepository creates a new user preferences repository
func NewUserPreferencesRepository(db *sqlx.DB) UserPreferencesRepository {
	return &userPreferencesRepository{db: db}
}

func (r *userPreferencesRepository) Create(ctx context.Context, prefs *UserPreferences) error {
	query := `
		INSERT INTO user_preferences (
			user_id, enable_push, enable_email, enable_sms, enable_in_app,
			language, timezone, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`
	
	_, err := r.db.ExecContext(ctx, query,
		prefs.UserID, prefs.EnablePush, prefs.EnableEmail,
		prefs.EnableSMS, prefs.EnableInApp, prefs.Language,
		prefs.Timezone, time.Now(), time.Now(),
	)
	
	return err
}

func (r *userPreferencesRepository) Update(ctx context.Context, prefs *UserPreferences) error {
	query := `
		UPDATE user_preferences SET
			enable_push = $2, enable_email = $3, enable_sms = $4,
			enable_in_app = $5, language = $6, timezone = $7, updated_at = $8
		WHERE user_id = $1
	`
	
	_, err := r.db.ExecContext(ctx, query,
		prefs.UserID, prefs.EnablePush, prefs.EnableEmail,
		prefs.EnableSMS, prefs.EnableInApp, prefs.Language,
		prefs.Timezone, time.Now(),
	)
	
	return err
}

func (r *userPreferencesRepository) GetByUserID(ctx context.Context, userID string) (*UserPreferences, error) {
	query := `
		SELECT user_id, enable_push, enable_email, enable_sms, enable_in_app,
			   language, timezone, created_at, updated_at
		FROM user_preferences WHERE user_id = $1
	`
	
	var prefs UserPreferences
	err := r.db.GetContext(ctx, &prefs, query, userID)
	if err == sql.ErrNoRows {
		return nil, ErrPreferencesNotFound
	}
	
	return &prefs, err
}

// templateRepository implements TemplateRepository
type templateRepository struct {
	db *sqlx.DB
}

// NewTemplateRepository creates a new template repository
func NewTemplateRepository(db *sqlx.DB) TemplateRepository {
	return &templateRepository{db: db}
}

func (r *templateRepository) Create(ctx context.Context, template *NotificationTemplate) error {
	if template.ID == "" {
		template.ID = uuid.New().String()
	}
	
	query := `
		INSERT INTO notification_templates (
			id, name, description, type, category, subject, body,
			active, version, created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	`
	
	_, err := r.db.ExecContext(ctx, query,
		template.ID, template.Name, template.Description,
		template.Type, template.Category, template.Subject,
		template.Body, template.Active, template.Version,
		time.Now(), time.Now(),
	)
	
	return err
}

func (r *templateRepository) Update(ctx context.Context, template *NotificationTemplate) error {
	query := `
		UPDATE notification_templates SET
			subject = $2, body = $3, active = $4, updated_at = $5
		WHERE id = $1
	`
	
	_, err := r.db.ExecContext(ctx, query,
		template.ID, template.Subject, template.Body,
		template.Active, time.Now(),
	)
	
	return err
}

func (r *templateRepository) GetByID(ctx context.Context, id string) (*NotificationTemplate, error) {
	query := `
		SELECT id, name, description, type, category, subject, body,
			   active, version, created_at, updated_at
		FROM notification_templates WHERE id = $1
	`
	
	var template NotificationTemplate
	err := r.db.GetContext(ctx, &template, query, id)
	if err == sql.ErrNoRows {
		return nil, ErrTemplateNotFound
	}
	
	return &template, err
}

func (r *templateRepository) GetByName(ctx context.Context, name string) (*NotificationTemplate, error) {
	query := `
		SELECT id, name, description, type, category, subject, body,
			   active, version, created_at, updated_at
		FROM notification_templates WHERE name = $1
	`
	
	var template NotificationTemplate
	err := r.db.GetContext(ctx, &template, query, name)
	if err == sql.ErrNoRows {
		return nil, ErrTemplateNotFound
	}
	
	return &template, err
}

// auditRepository implements AuditRepository
type auditRepository struct {
	db *sqlx.DB
}

// NewAuditRepository creates a new audit repository
func NewAuditRepository(db *sqlx.DB) AuditRepository {
	return &auditRepository{db: db}
}

func (r *auditRepository) Create(ctx context.Context, log *AuditLog) error {
	if log.ID == "" {
		log.ID = uuid.New().String()
	}
	
	query := `
		INSERT INTO audit_logs (
			id, timestamp, action, actor_id, actor_type,
			resource_type, resource_id, status, details
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`
	
	details, _ := json.Marshal(log.Details)
	
	_, err := r.db.ExecContext(ctx, query,
		log.ID, time.Now(), log.Action, log.ActorID,
		log.ActorType, log.ResourceType, log.ResourceID,
		log.Status, details,
	)
	
	return err
}

func (r *auditRepository) CreateBatch(ctx context.Context, logs []*AuditLog) error {
	for _, log := range logs {
		if err := r.Create(ctx, log); err != nil {
			return err
		}
	}
	return nil
}

func (r *auditRepository) Query(ctx context.Context, filter AuditFilter) ([]*AuditLog, error) {
	query := `SELECT * FROM audit_logs WHERE 1=1`
	args := []interface{}{}
	
	if filter.ResourceType != "" {
		query += " AND resource_type = $" + string(rune(len(args)+1))
		args = append(args, filter.ResourceType)
	}
	
	query += " ORDER BY timestamp DESC LIMIT 100"
	
	var logs []*AuditLog
	err := r.db.SelectContext(ctx, &logs, query, args...)
	
	return logs, err
}

func (r *auditRepository) GetByID(ctx context.Context, id string) (*AuditLog, error) {
	var log AuditLog
	err := r.db.GetContext(ctx, &log, "SELECT * FROM audit_logs WHERE id = $1", id)
	return &log, err
}

func (r *auditRepository) DeleteBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	result, err := r.db.ExecContext(ctx, "DELETE FROM audit_logs WHERE timestamp < $1", cutoff)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
