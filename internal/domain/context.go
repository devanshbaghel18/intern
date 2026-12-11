package domain

import (
	"context"

	"github.com/google/uuid"
)

type tenantCtxKey struct{}

// ContextWithTenant attaches the verified server-side tenant_id to ctx.
func ContextWithTenant(ctx context.Context, tenantID uuid.UUID) context.Context {
	if tenantID == uuid.Nil {
		return ctx
	}
	return context.WithValue(ctx, tenantCtxKey{}, tenantID)
}

// TenantFromContext retrieves the verified server-side tenant_id from ctx.
func TenantFromContext(ctx context.Context) (uuid.UUID, bool) {
	if ctx == nil {
		return uuid.Nil, false
	}
	id, ok := ctx.Value(tenantCtxKey{}).(uuid.UUID)
	return id, ok && id != uuid.Nil
}
