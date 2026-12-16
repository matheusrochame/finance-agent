package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/matheusrochame/finance-agent/agent/internal/domain"
)

// AsyncPostgresSink persists immutable audit events in background batches into auditoria.audit_events.
// By design, Record() NEVER blocks the caller and NEVER fails the primary agent flow:
// if the buffer fills or PostgreSQL is unreachable, pre-sanitized events spill over to a local JSONL fallback file.
type AsyncPostgresSink struct {
	pool         *pgxpool.Pool
	ch           chan domain.AuditEvent
	fallbackPath string
	batchSize    int
	flushEvery   time.Duration

	wg         sync.WaitGroup
	fallbackMu sync.Mutex
	closeOnce  sync.Once
}

func NewAsyncPostgresSink(ctx context.Context, dsn string, fallbackPath string, bufferSize int) (*AsyncPostgresSink, error) {
	if bufferSize <= 0 {
		bufferSize = 16384
	}
	var pool *pgxpool.Pool
	if dsn != "" {
		cfg, err := pgxpool.ParseConfig(dsn)
		if err == nil {
			cfg.MaxConns = 8
			cfg.MinConns = 1
			if p, err := pgxpool.NewWithConfig(ctx, cfg); err == nil {
				if err := p.Ping(ctx); err == nil {
					pool = p
				} else {
					slog.Warn("audit postgres unavailable at startup; using local JSONL fallback", "err", err)
					p.Close()
				}
			}
		}
	}

	s := &AsyncPostgresSink{
		pool:         pool,
		ch:           make(chan domain.AuditEvent, bufferSize),
		fallbackPath: fallbackPath,
		batchSize:    100,
		flushEvery:   250 * time.Millisecond,
	}
	s.wg.Add(1)
	go s.runWorker()
	return s, nil
}

// Record enqueues an audit event without blocking the HTTP handler / primary agent flow.
func (s *AsyncPostgresSink) Record(event domain.AuditEvent) {
	select {
	case s.ch <- event:
	default:
		// Channel full -> spill immediately to local fallback JSONL so we never block the agent or lose audit data.
		s.writeFallback([]domain.AuditEvent{event})
	}
}

// Close drains all buffered audit events cleanly before shutdown.
func (s *AsyncPostgresSink) Close(ctx context.Context) error {
	s.closeOnce.Do(func() {
		close(s.ch)
	})
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
		return ctx.Err()
	}
	if s.pool != nil {
		s.pool.Close()
	}
	return nil
}

func (s *AsyncPostgresSink) runWorker() {
	defer s.wg.Done()
	ticker := time.NewTicker(s.flushEvery)
	defer ticker.Stop()

	batch := make([]domain.AuditEvent, 0, s.batchSize)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		if err := s.insertBatch(batch); err != nil {
			slog.Warn("audit batch insert failed; spilling to JSONL fallback", "count", len(batch), "err", err)
			s.writeFallback(batch)
		}
		batch = batch[:0]
	}

	for {
		select {
		case ev, ok := <-s.ch:
			if !ok {
				flush()
				return
			}
			batch = append(batch, ev)
			if len(batch) >= s.batchSize {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

const insertAuditSQL = `
INSERT INTO auditoria.audit_events (
	event_id, id_pedido, thread_id, turn_number, canal, remetente_id, solicitante_area, recebido_em, concluido_em,
	qualidade_mensagem, escopo, campos_identificados, campos_faltantes,
	tentativa_acesso_indevido, tipo_ocorrencia_seguranca, mascaramento_bancario_aplicado,
	duracao_total_ms, duracao_etapas_ms, ia_acionada, modelo_ia, tokens_entrada, tokens_saida, custo_estimado_usd,
	acao, regra_principal, protocolo, arquivo, justificativa, mensagem_entrada_sanitizada, resposta_saida_sanitizada
) VALUES (
	$1, $2, $3, $4, $5, $6, $7, $8, $9,
	$10, $11, $12::jsonb, $13::jsonb,
	$14, $15, $16,
	$17, $18::jsonb, $19, $20, $21, $22, $23,
	$24, $25, $26, $27, $28, $29, $30
) ON CONFLICT (event_id) DO NOTHING`

func (s *AsyncPostgresSink) insertBatch(events []domain.AuditEvent) error {
	if s.pool == nil {
		return fmt.Errorf("audit postgres pool not connected")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pgBatch := &pgx.Batch{}
	for _, ev := range events {
		identJSON, _ := json.Marshal(ev.CamposIdentificados)
		missJSON, _ := json.Marshal(ev.CamposFaltantes)
		stagesJSON, _ := json.Marshal(ev.DuracaoEtapasMs)
		turn := ev.TurnNumber
		if turn <= 0 {
			turn = 1
		}
		pgBatch.Queue(
			insertAuditSQL,
			ev.EventID, ev.IDPedido, ev.ThreadID, turn, string(ev.Canal), ev.RemetenteID, ev.SolicitanteArea, ev.RecebidoEm, ev.ConcluidoEm,
			string(ev.QualidadeMensagem), string(ev.Escopo), string(identJSON), string(missJSON),
			ev.TentativaAcessoIndevido, string(ev.TipoOcorrenciaSeguranca), ev.MascaramentoBancarioAplicado,
			ev.DuracaoTotalMs, string(stagesJSON), ev.IAAcionada, ev.ModeloIA, ev.TokensEntrada, ev.TokensSaida, ev.CustoEstimadoUSD,
			string(ev.Acao), ev.RegraPrincipal, ev.Protocolo, ev.Arquivo, ev.Justificativa, ev.MensagemEntradaSanitizada, ev.RespostaSaidaSanitizada,
		)
	}
	br := s.pool.SendBatch(ctx, pgBatch)
	defer br.Close()
	for range events {
		if _, err := br.Exec(); err != nil {
			return err
		}
	}
	return nil
}

func (s *AsyncPostgresSink) writeFallback(events []domain.AuditEvent) {
	if s.fallbackPath == "" {
		return
	}
	s.fallbackMu.Lock()
	defer s.fallbackMu.Unlock()

	if err := os.MkdirAll(filepath.Dir(s.fallbackPath), 0o755); err != nil {
		slog.Error("audit fallback mkdir failed", "err", err)
		return
	}
	f, err := os.OpenFile(s.fallbackPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		slog.Error("audit fallback open failed", "err", err)
		return
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	for _, ev := range events {
		_ = enc.Encode(ev)
	}
}
