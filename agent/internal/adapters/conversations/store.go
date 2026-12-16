package conversations

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/matheusrochame/finance-agent/agent/internal/domain"
)

// PostgresStore persists multi-turn sessions in conversas.sessions (PostgreSQL 19).
type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) GetActive(ctx context.Context, threadID string, now time.Time) (*domain.ConversationSession, error) {
	sess, err := s.Get(ctx, threadID)
	if err != nil || sess == nil {
		return nil, err
	}
	if sess.Status != domain.SessionAwaitingInfo || !sess.ExpiresAt.After(now) {
		return nil, nil
	}
	return sess, nil
}

func (s *PostgresStore) Get(ctx context.Context, threadID string) (*domain.ConversationSession, error) {
	if s.pool == nil || threadID == "" {
		return nil, nil
	}
	const q = `
		SELECT thread_id, canal, remetente_id, solicitante_area, status, turn_count,
		       accumulated_intent::text, candidate_protocols, last_id_pedido,
		       created_at, updated_at, expires_at
		FROM conversas.sessions
		WHERE thread_id = $1`

	var (
		sess          domain.ConversationSession
		canal, status string
		intentJSON    string
	)
	err := s.pool.QueryRow(ctx, q, threadID).Scan(
		&sess.ThreadID, &canal, &sess.RemetenteID, &sess.SolicitanteArea, &status, &sess.TurnCount,
		&intentJSON, &sess.CandidateProtocols, &sess.LastIDPedido,
		&sess.CreatedAt, &sess.UpdatedAt, &sess.ExpiresAt,
	)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get conversation session: %w", err)
	}
	sess.Canal = domain.Channel(canal)
	sess.Status = domain.SessionStatus(status)
	_ = json.Unmarshal([]byte(intentJSON), &sess.AccumulatedIntent)
	if sess.CandidateProtocols == nil {
		sess.CandidateProtocols = []string{}
	}
	return &sess, nil
}

func (s *PostgresStore) Upsert(ctx context.Context, sess domain.ConversationSession) error {
	if s.pool == nil || sess.ThreadID == "" {
		return nil
	}
	intentBytes, err := json.Marshal(sess.AccumulatedIntent)
	if err != nil {
		return fmt.Errorf("marshal accumulated intent: %w", err)
	}
	if sess.CandidateProtocols == nil {
		sess.CandidateProtocols = []string{}
	}
	const q = `
		INSERT INTO conversas.sessions (
			thread_id, canal, remetente_id, solicitante_area, status, turn_count,
			accumulated_intent, candidate_protocols, last_id_pedido, created_at, updated_at, expires_at
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7::jsonb, $8, $9, NOW(), NOW(), $10
		)
		ON CONFLICT (thread_id) DO UPDATE SET
			status = EXCLUDED.status,
			turn_count = EXCLUDED.turn_count,
			accumulated_intent = EXCLUDED.accumulated_intent,
			candidate_protocols = EXCLUDED.candidate_protocols,
			last_id_pedido = EXCLUDED.last_id_pedido,
			updated_at = NOW(),
			expires_at = EXCLUDED.expires_at`

	_, err = s.pool.Exec(ctx, q,
		sess.ThreadID, string(sess.Canal), sess.RemetenteID, sess.SolicitanteArea,
		string(sess.Status), sess.TurnCount, string(intentBytes),
		sess.CandidateProtocols, sess.LastIDPedido, sess.ExpiresAt,
	)
	return err
}

// MemoryStore is a thread-safe in-memory ConversationStore for deterministic unit testing.
type MemoryStore struct {
	mu       sync.RWMutex
	sessions map[string]domain.ConversationSession
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{sessions: make(map[string]domain.ConversationSession)}
}

func (m *MemoryStore) GetActive(_ context.Context, threadID string, now time.Time) (*domain.ConversationSession, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	sess, ok := m.sessions[threadID]
	if !ok || sess.Status != domain.SessionAwaitingInfo || !sess.ExpiresAt.After(now) {
		return nil, nil
	}
	cp := sess
	return &cp, nil
}

func (m *MemoryStore) Get(_ context.Context, threadID string) (*domain.ConversationSession, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	sess, ok := m.sessions[threadID]
	if !ok {
		return nil, nil
	}
	cp := sess
	return &cp, nil
}

func (m *MemoryStore) Upsert(_ context.Context, sess domain.ConversationSession) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if prev, ok := m.sessions[sess.ThreadID]; ok {
		sess.CreatedAt = prev.CreatedAt
	} else if sess.CreatedAt.IsZero() {
		sess.CreatedAt = time.Now()
	}
	sess.UpdatedAt = time.Now()
	m.sessions[sess.ThreadID] = sess
	return nil
}
