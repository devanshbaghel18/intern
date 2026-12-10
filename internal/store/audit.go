package store

import (
	"context"
	"fmt"

	"github.com/devansh/internpilot/internal/domain"
	"github.com/google/uuid"
)

type auditStore struct {
	db DBTX
}

var _ domain.AuditStore = (*auditStore)(nil)

func (s *auditStore) Record(ctx context.Context, entry *domain.AuditLog) error {
	if entry == nil {
		return fmt.Errorf("%w: audit log entry must not be nil", domain.ErrInvalidInput)
	}
	if entry.ID == uuid.Nil {
		entry.ID = uuid.New()
	}
	entry.Details = defaultJSON(entry.Details, "{}")

	err := s.db.QueryRow(ctx, `
		INSERT INTO audit_logs (
			id, actor_type, actor_id, action, resource_type,
			resource_id, request_id, ip_address, details
		) VALUES (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9
		)
		RETURNING created_at
	`,
		entry.ID, entry.ActorType, entry.ActorID, entry.Action, entry.ResourceType,
		entry.ResourceID, entry.RequestID, entry.IPAddress, entry.Details,
	).Scan(&entry.CreatedAt)
	return mapDBError(err)
}

func (s *auditStore) ListRecent(ctx context.Context, limit int) ([]domain.AuditLog, error) {
	limit = clampLimit(limit, 50, 500)
	rows, err := s.db.Query(ctx, `
		SELECT id, actor_type, actor_id, action, resource_type,
		       resource_id, request_id, ip_address, details, created_at
		FROM audit_logs
		ORDER BY created_at DESC, id DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, mapDBError(err)
	}
	defer rows.Close()

	logs := []domain.AuditLog{}
	for rows.Next() {
		var l domain.AuditLog
		var detailsRaw []byte
		if err := rows.Scan(
			&l.ID, &l.ActorType, &l.ActorID, &l.Action, &l.ResourceType,
			&l.ResourceID, &l.RequestID, &l.IPAddress, &detailsRaw, &l.CreatedAt,
		); err != nil {
			return nil, mapDBError(err)
		}
		l.Details = defaultJSON(detailsRaw, "{}")
		logs = append(logs, l)
	}
	if err := rows.Err(); err != nil {
		return nil, mapDBError(err)
	}
	return logs, nil
}
