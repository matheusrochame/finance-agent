package ports

import (
	"context"
	"time"

	"github.com/matheusrochame/finance-agent/agent/internal/domain"
)

// ReceiptRepository is the read-only query port backed by PostgreSQL 19 (schema consulta).
type ReceiptRepository interface {
	FindRequester(ctx context.Context, canal domain.Channel, senderID string) (*domain.Requester, error)
	FindByProtocol(ctx context.Context, protocolo string) ([]domain.Receipt, error)
	SearchReceipts(ctx context.Context, criteria domain.SearchCriteria) ([]domain.Receipt, error)
}

// NLUExtractor is the strictly decoupled LLM/NLU port so switching models/providers
// never impacts business rules, policies, or search logic.
type NLUExtractor interface {
	Name() string
	Extract(ctx context.Context, req domain.NormalizedRequest) (domain.ExtractedIntent, domain.TokenUsage, error)
}

// ConversationStore persists sanitized multi-turn session state (PostgreSQL 19 or Redis)
// behind a hexagonal port without leaking storage concerns into the domain.
type ConversationStore interface {
	GetActive(ctx context.Context, threadID string, now time.Time) (*domain.ConversationSession, error)
	Get(ctx context.Context, threadID string) (*domain.ConversationSession, error)
	Upsert(ctx context.Context, session domain.ConversationSession) error
}

// AuditSink records immutable pre-sanitized audit events asynchronously without ever
// blocking or failing the primary agent flow.
type AuditSink interface {
	Record(event domain.AuditEvent)
	Close(ctx context.Context) error
}
