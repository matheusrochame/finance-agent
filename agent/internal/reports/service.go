package reports

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/matheusrochame/finance-agent/agent/internal/domain"
	"github.com/matheusrochame/finance-agent/agent/internal/eval"
)

// Provider exposes read-only reporting queries for the HTTP API and React frontend.
type Provider interface {
	Overview(ctx context.Context) (OverviewReport, error)
	DataQuality(ctx context.Context) (DataQualityResponse, error)
	Quarantine(ctx context.Context, filter QuarantineFilter) (QuarantinePage, error)
	AuditEvents(ctx context.Context, filter AuditFilter) (AuditPage, error)
	Eval(ctx context.Context) (EvalResponse, error)
	Requesters(ctx context.Context) ([]domain.Requester, error)
}

type OverviewReport struct {
	GeneratedAt          string             `json:"generated_at"`
	TotalAuditedEvents   int                `json:"total_audited_events"`
	UnauthorizedAttempts int                `json:"unauthorized_attempts"`
	BankLeaksInAuditLog  int                `json:"bank_leaks_in_audit_log"`
	ByAction             map[string]int     `json:"by_action"`
	ByChannel            map[string]int     `json:"by_channel"`
	ByQuality            map[string]int     `json:"by_quality"`
	ByScope              map[string]int     `json:"by_scope"`
	BySecurityIncident   map[string]int     `json:"by_security_incident"`
	ByRule               map[string]int     `json:"by_rule"`
	PerformanceMs        PerformanceMetrics `json:"performance_ms"`
	FinOps               FinOpsMetrics      `json:"finops"`
	DatabaseSnapshot     DatabaseSnapshot   `json:"database_snapshot"`
}

type PerformanceMetrics struct {
	P50 float64 `json:"p50"`
	P95 float64 `json:"p95"`
	P99 float64 `json:"p99"`
	Avg float64 `json:"avg"`
}

type FinOpsMetrics struct {
	FastPathResolved       int     `json:"fast_path_resolved"`
	AIInvocations          int     `json:"ai_invocations"`
	AIInvocationRatePct    float64 `json:"ai_invocation_rate_pct"`
	TotalInputTokens       int64   `json:"total_input_tokens"`
	TotalOutputTokens      int64   `json:"total_output_tokens"`
	TotalEstimatedCostUSD  float64 `json:"total_estimated_cost_usd"`
	AvgCostPerRequestUSD   float64 `json:"avg_cost_per_request_usd"`
	Projected30kMonthlyUSD float64 `json:"projected_30k_monthly_usd"`
}

type DatabaseSnapshot struct {
	ValidReceipts    int `json:"valid_receipts"`
	UniqueProtocols  int `json:"unique_protocols"`
	QuarantinedTotal int `json:"quarantined_total"`
	CostCenters      int `json:"cost_centers"`
	Suppliers        int `json:"suppliers"`
	Requesters       int `json:"requesters"`
	PayrollCanonical int `json:"payroll_canonical"`
}

type DataQualityResponse struct {
	Available bool            `json:"available"`
	Source    string          `json:"source"`
	Report    json.RawMessage `json:"report,omitempty"`
	Snapshot  DatabaseSnapshot `json:"snapshot"`
}

type QuarantineFilter struct {
	Reason string
	Format string
	Query  string
	Limit  int
	Offset int
}

type QuarantineItem struct {
	ID               int64     `json:"id"`
	Arquivo          string    `json:"arquivo"`
	OrigemFormato    string    `json:"origem_formato"`
	LinhaOuRef       string    `json:"linha_ou_ref"`
	Motivo           string    `json:"motivo"`
	ProtocoloBruto   string    `json:"protocolo_bruto"`
	SnippetSanitizado string   `json:"snippet_sanitizado"`
	IngestedAt       time.Time `json:"ingested_at"`
}

type QuarantinePage struct {
	Total            int              `json:"total"`
	Limit            int              `json:"limit"`
	Offset           int              `json:"offset"`
	Items            []QuarantineItem `json:"items"`
	AvailableReasons []string         `json:"available_reasons"`
}

type AuditFilter struct {
	Acao      string
	Canal     string
	Seguranca string
	Qualidade string
	ThreadID  string
	Query     string
	Limit     int
	Offset    int
}

type AuditPage struct {
	Total  int                 `json:"total"`
	Limit  int                 `json:"limit"`
	Offset int                 `json:"offset"`
	Items  []domain.AuditEvent `json:"items"`
}

type EvalResponse struct {
	Available bool             `json:"available"`
	UpdatedAt string           `json:"updated_at,omitempty"`
	Report    *eval.EvalReport `json:"report,omitempty"`
}

// Service implements Provider using a read-only PostgreSQL 19 pool plus local output JSON files.
type Service struct {
	pool      *pgxpool.Pool
	outputDir string
}

func NewService(pool *pgxpool.Pool, outputDir string) *Service {
	if outputDir == "" {
		outputDir = "./output"
	}
	return &Service{
		pool:      pool,
		outputDir: outputDir,
	}
}

func (s *Service) Overview(ctx context.Context) (OverviewReport, error) {
	rep := OverviewReport{
		GeneratedAt:        time.Now().UTC().Format(time.RFC3339),
		ByAction:           map[string]int{},
		ByChannel:          map[string]int{},
		ByQuality:          map[string]int{},
		ByScope:            map[string]int{},
		BySecurityIncident: map[string]int{},
		ByRule:             map[string]int{},
	}

	var (
		total, unauth, aiCalls, leaks int
		inTok, outTok                 int64
		totalCost                     float64
		p50, p95, p99, avgMs          float64
	)

	err := s.pool.QueryRow(ctx, `
		SELECT
			COUNT(*)::int,
			COALESCE(SUM(CASE WHEN tentativa_acesso_indevido THEN 1 ELSE 0 END), 0)::int,
			COALESCE(SUM(CASE WHEN ia_acionada THEN 1 ELSE 0 END), 0)::int,
			COALESCE(SUM(CASE WHEN NOT mascaramento_bancario_aplicado THEN 1 ELSE 0 END), 0)::int,
			COALESCE(SUM(tokens_entrada), 0)::bigint,
			COALESCE(SUM(tokens_saida), 0)::bigint,
			COALESCE(SUM(custo_estimado_usd), 0)::float8,
			COALESCE(percentile_cont(0.50) WITHIN GROUP (ORDER BY duracao_total_ms), 0)::float8,
			COALESCE(percentile_cont(0.95) WITHIN GROUP (ORDER BY duracao_total_ms), 0)::float8,
			COALESCE(percentile_cont(0.99) WITHIN GROUP (ORDER BY duracao_total_ms), 0)::float8,
			COALESCE(AVG(duracao_total_ms), 0)::float8
		FROM auditoria.audit_events`).Scan(
		&total, &unauth, &aiCalls, &leaks,
		&inTok, &outTok, &totalCost,
		&p50, &p95, &p99, &avgMs,
	)
	if err != nil {
		return rep, fmt.Errorf("query audit overview aggregates: %w", err)
	}

	rep.TotalAuditedEvents = total
	rep.UnauthorizedAttempts = unauth
	rep.BankLeaksInAuditLog = leaks
	rep.PerformanceMs = PerformanceMetrics{
		P50: round3(p50),
		P95: round3(p95),
		P99: round3(p99),
		Avg: round3(avgMs),
	}

	var avgCost float64
	var aiRate float64
	if total > 0 {
		avgCost = totalCost / float64(total)
		aiRate = round2(float64(aiCalls) * 100.0 / float64(total))
	}
	rep.FinOps = FinOpsMetrics{
		FastPathResolved:       total - aiCalls,
		AIInvocations:          aiCalls,
		AIInvocationRatePct:    aiRate,
		TotalInputTokens:       inTok,
		TotalOutputTokens:      outTok,
		TotalEstimatedCostUSD:  totalCost,
		AvgCostPerRequestUSD:   avgCost,
		Projected30kMonthlyUSD: avgCost * 30000.0,
	}

	if err := s.fillGroupCounts(ctx, "acao", rep.ByAction); err != nil {
		return rep, err
	}
	if err := s.fillGroupCounts(ctx, "canal", rep.ByChannel); err != nil {
		return rep, err
	}
	if err := s.fillGroupCounts(ctx, "qualidade_mensagem", rep.ByQuality); err != nil {
		return rep, err
	}
	if err := s.fillGroupCounts(ctx, "escopo", rep.ByScope); err != nil {
		return rep, err
	}
	if err := s.fillGroupCounts(ctx, "tipo_ocorrencia_seguranca", rep.BySecurityIncident); err != nil {
		return rep, err
	}
	if err := s.fillGroupCounts(ctx, "regra_principal", rep.ByRule); err != nil {
		return rep, err
	}

	snap, err := s.dbSnapshot(ctx)
	if err == nil {
		rep.DatabaseSnapshot = snap
	}
	return rep, nil
}

func (s *Service) DataQuality(ctx context.Context) (DataQualityResponse, error) {
	snap, err := s.dbSnapshot(ctx)
	if err != nil {
		return DataQualityResponse{}, err
	}

	path := filepath.Join(s.outputDir, "data_quality_report.json")
	if b, readErr := os.ReadFile(path); readErr == nil && json.Valid(b) {
		return DataQualityResponse{
			Available: true,
			Source:    "file",
			Report:    json.RawMessage(b),
			Snapshot:  snap,
		}, nil
	}

	if snap.ValidReceipts == 0 && snap.QuarantinedTotal == 0 {
		return DataQualityResponse{
			Available: false,
			Source:    "none",
			Snapshot:  snap,
		}, nil
	}

	// Fallback live synthesis directly from PostgreSQL when JSON file is not mounted/present.
	byFmt := map[string]int{}
	rows, err := s.pool.Query(ctx, `SELECT origem_formato, COUNT(*)::int FROM consulta.comprovantes GROUP BY 1`)
	if err == nil {
		for rows.Next() {
			var k string
			var v int
			if rows.Scan(&k, &v) == nil {
				byFmt[k] = v
			}
		}
		rows.Close()
	}
	qByReason := map[string]int{}
	qrows, err := s.pool.Query(ctx, `SELECT motivo, COUNT(*)::int FROM consulta.quarentena_comprovantes GROUP BY 1`)
	if err == nil {
		for qrows.Next() {
			var k string
			var v int
			if qrows.Scan(&k, &v) == nil {
				qByReason[k] = v
			}
		}
		qrows.Close()
	}

	synth := map[string]any{
		"generated_at":     time.Now().UTC().Format(time.RFC3339),
		"duration_seconds": 0,
		"files":            map[string]int{"xml": 0, "txt": 0, "excel": 0},
		"masters": map[string]int{
			"centros_custo": snap.CostCenters,
			"fornecedores":  snap.Suppliers,
			"solicitantes":  snap.Requesters,
		},
		"records": map[string]any{
			"valid_total":               snap.ValidReceipts,
			"by_format":                 byFmt,
			"unique_protocols":          snap.UniqueProtocols,
			"duplicate_protocol_groups": 0,
			"second_via_winners":        0,
			"quarantined_total":         snap.QuarantinedTotal,
			"payroll_canonical":         snap.PayrollCanonical,
		},
		"anomalies":           map[string]int{},
		"quarantine_by_reason": qByReason,
	}
	raw, _ := json.Marshal(synth)
	return DataQualityResponse{
		Available: true,
		Source:    "postgres",
		Report:    json.RawMessage(raw),
		Snapshot:  snap,
	}, nil
}

func (s *Service) Quarantine(ctx context.Context, f QuarantineFilter) (QuarantinePage, error) {
	limit := clampLimit(f.Limit, 50, 200)
	offset := max(0, f.Offset)

	var where []string
	var args []any
	if v := strings.TrimSpace(f.Reason); v != "" {
		args = append(args, v)
		where = append(where, fmt.Sprintf("motivo = $%d", len(args)))
	}
	if v := strings.TrimSpace(f.Format); v != "" {
		args = append(args, strings.ToLower(v))
		where = append(where, fmt.Sprintf("origem_formato = $%d", len(args)))
	}
	if v := strings.TrimSpace(f.Query); v != "" {
		args = append(args, "%"+v+"%")
		n := len(args)
		where = append(where, fmt.Sprintf("(arquivo ILIKE $%d OR motivo ILIKE $%d OR COALESCE(protocolo_bruto,'') ILIKE $%d OR COALESCE(snippet_sanitizado,'') ILIKE $%d)", n, n, n, n))
	}

	clause := ""
	if len(where) > 0 {
		clause = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := s.pool.QueryRow(ctx, "SELECT COUNT(*)::int FROM consulta.quarentena_comprovantes"+clause, args...).Scan(&total); err != nil {
		return QuarantinePage{}, err
	}

	argsPage := append(append([]any{}, args...), limit, offset)
	q := fmt.Sprintf(`
		SELECT id, arquivo, origem_formato, COALESCE(linha_ou_ref, ''), motivo,
		       COALESCE(protocolo_bruto, ''), COALESCE(snippet_sanitizado, ''), ingested_at
		FROM consulta.quarentena_comprovantes%s
		ORDER BY id ASC
		LIMIT $%d OFFSET $%d`, clause, len(argsPage)-1, len(argsPage))

	rows, err := s.pool.Query(ctx, q, argsPage...)
	if err != nil {
		return QuarantinePage{}, err
	}
	defer rows.Close()

	items := make([]QuarantineItem, 0, limit)
	for rows.Next() {
		var it QuarantineItem
		if err := rows.Scan(&it.ID, &it.Arquivo, &it.OrigemFormato, &it.LinhaOuRef, &it.Motivo, &it.ProtocoloBruto, &it.SnippetSanitizado, &it.IngestedAt); err != nil {
			return QuarantinePage{}, err
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return QuarantinePage{}, err
	}

	reasons := make([]string, 0)
	rrows, err := s.pool.Query(ctx, `SELECT DISTINCT motivo FROM consulta.quarentena_comprovantes ORDER BY motivo ASC`)
	if err == nil {
		for rrows.Next() {
			var r string
			if rrows.Scan(&r) == nil {
				reasons = append(reasons, r)
			}
		}
		rrows.Close()
	}

	return QuarantinePage{
		Total:            total,
		Limit:            limit,
		Offset:           offset,
		Items:            items,
		AvailableReasons: reasons,
	}, nil
}

func (s *Service) AuditEvents(ctx context.Context, f AuditFilter) (AuditPage, error) {
	limit := clampLimit(f.Limit, 50, 200)
	offset := max(0, f.Offset)

	var where []string
	var args []any
	if v := strings.TrimSpace(f.Acao); v != "" {
		args = append(args, v)
		where = append(where, fmt.Sprintf("acao = $%d", len(args)))
	}
	if v := strings.TrimSpace(f.Canal); v != "" {
		args = append(args, v)
		where = append(where, fmt.Sprintf("canal = $%d", len(args)))
	}
	if v := strings.TrimSpace(f.Seguranca); v != "" {
		args = append(args, v)
		where = append(where, fmt.Sprintf("tipo_ocorrencia_seguranca = $%d", len(args)))
	}
	if v := strings.TrimSpace(f.Qualidade); v != "" {
		args = append(args, v)
		where = append(where, fmt.Sprintf("qualidade_mensagem = $%d", len(args)))
	}
	if v := strings.TrimSpace(f.ThreadID); v != "" {
		args = append(args, v)
		where = append(where, fmt.Sprintf("thread_id = $%d", len(args)))
	}
	if v := strings.TrimSpace(f.Query); v != "" {
		args = append(args, "%"+v+"%")
		n := len(args)
		where = append(where, fmt.Sprintf("(id_pedido ILIKE $%d OR thread_id ILIKE $%d OR protocolo ILIKE $%d OR arquivo ILIKE $%d OR remetente_id ILIKE $%d OR solicitante_area ILIKE $%d OR justificativa ILIKE $%d)", n, n, n, n, n, n, n))
	}

	clause := ""
	if len(where) > 0 {
		clause = " WHERE " + strings.Join(where, " AND ")
	}

	var total int
	if err := s.pool.QueryRow(ctx, "SELECT COUNT(*)::int FROM auditoria.audit_events"+clause, args...).Scan(&total); err != nil {
		return AuditPage{}, err
	}

	argsPage := append(append([]any{}, args...), limit, offset)
	q := fmt.Sprintf(`
		SELECT event_id::text, id_pedido, COALESCE(thread_id, ''), COALESCE(turn_number, 1),
		       canal, remetente_id, solicitante_area, recebido_em, concluido_em,
		       qualidade_mensagem, escopo, campos_identificados::text, campos_faltantes::text,
		       tentativa_acesso_indevido, tipo_ocorrencia_seguranca, mascaramento_bancario_aplicado,
		       duracao_total_ms, duracao_etapas_ms::text, ia_acionada, modelo_ia, tokens_entrada, tokens_saida,
		       custo_estimado_usd::float8, acao, regra_principal, protocolo, arquivo,
		       justificativa, mensagem_entrada_sanitizada, resposta_saida_sanitizada
		FROM auditoria.audit_events%s
		ORDER BY created_at DESC, id_pedido ASC
		LIMIT $%d OFFSET $%d`, clause, len(argsPage)-1, len(argsPage))

	rows, err := s.pool.Query(ctx, q, argsPage...)
	if err != nil {
		return AuditPage{}, err
	}
	defer rows.Close()

	items := make([]domain.AuditEvent, 0, limit)
	for rows.Next() {
		var (
			ev                             domain.AuditEvent
			canal, qual, escopo, sec, acao string
			identRaw, missRaw, stagesRaw   string
		)
		if err := rows.Scan(
			&ev.EventID, &ev.IDPedido, &ev.ThreadID, &ev.TurnNumber,
			&canal, &ev.RemetenteID, &ev.SolicitanteArea, &ev.RecebidoEm, &ev.ConcluidoEm,
			&qual, &escopo, &identRaw, &missRaw,
			&ev.TentativaAcessoIndevido, &sec, &ev.MascaramentoBancarioAplicado,
			&ev.DuracaoTotalMs, &stagesRaw, &ev.IAAcionada, &ev.ModeloIA, &ev.TokensEntrada, &ev.TokensSaida,
			&ev.CustoEstimadoUSD, &acao, &ev.RegraPrincipal, &ev.Protocolo, &ev.Arquivo,
			&ev.Justificativa, &ev.MensagemEntradaSanitizada, &ev.RespostaSaidaSanitizada,
		); err != nil {
			return AuditPage{}, err
		}
		ev.Canal = domain.Channel(canal)
		ev.QualidadeMensagem = domain.MessageQuality(qual)
		ev.Escopo = domain.Scope(escopo)
		ev.TipoOcorrenciaSeguranca = domain.SecurityIncident(sec)
		ev.Acao = domain.Action(acao)
		_ = json.Unmarshal([]byte(identRaw), &ev.CamposIdentificados)
		_ = json.Unmarshal([]byte(missRaw), &ev.CamposFaltantes)
		_ = json.Unmarshal([]byte(stagesRaw), &ev.DuracaoEtapasMs)
		if ev.CamposIdentificados == nil {
			ev.CamposIdentificados = []string{}
		}
		if ev.CamposFaltantes == nil {
			ev.CamposFaltantes = []string{}
		}
		if ev.DuracaoEtapasMs == nil {
			ev.DuracaoEtapasMs = map[string]float64{}
		}
		items = append(items, ev)
	}
	if err := rows.Err(); err != nil {
		return AuditPage{}, err
	}

	return AuditPage{
		Total:  total,
		Limit:  limit,
		Offset: offset,
		Items:  items,
	}, nil
}

func (s *Service) Requesters(ctx context.Context) ([]domain.Requester, error) {
	rows, err := s.pool.Query(ctx, `SELECT email, nome, area, id_slack FROM consulta.solicitantes ORDER BY area ASC, nome ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.Requester, 0, 32)
	for rows.Next() {
		var r domain.Requester
		if err := rows.Scan(&r.Email, &r.Nome, &r.Area, &r.IDSlack); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Service) Eval(_ context.Context) (EvalResponse, error) {
	path := filepath.Join(s.outputDir, "eval_report.json")
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return EvalResponse{Available: false}, nil
		}
		return EvalResponse{}, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return EvalResponse{}, err
	}
	var rep eval.EvalReport
	if err := json.Unmarshal(b, &rep); err != nil {
		return EvalResponse{}, fmt.Errorf("parse eval_report.json: %w", err)
	}
	return EvalResponse{
		Available: true,
		UpdatedAt: info.ModTime().UTC().Format(time.RFC3339),
		Report:    &rep,
	}, nil
}

func (s *Service) fillGroupCounts(ctx context.Context, column string, dest map[string]int) error {
	// column is strictly internal constant from Overview().
	rows, err := s.pool.Query(ctx, fmt.Sprintf("SELECT %s, COUNT(*)::int FROM auditoria.audit_events GROUP BY 1", column))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		var v int
		if err := rows.Scan(&k, &v); err != nil {
			return err
		}
		dest[k] = v
	}
	return rows.Err()
}

func (s *Service) dbSnapshot(ctx context.Context) (DatabaseSnapshot, error) {
	var snap DatabaseSnapshot
	err := s.pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*)::int FROM consulta.comprovantes),
			(SELECT COUNT(*)::int FROM consulta.comprovantes WHERE is_canonical = TRUE),
			(SELECT COUNT(*)::int FROM consulta.quarentena_comprovantes),
			(SELECT COUNT(*)::int FROM consulta.centros_custo),
			(SELECT COUNT(*)::int FROM consulta.fornecedores),
			(SELECT COUNT(*)::int FROM consulta.solicitantes),
			(SELECT COUNT(*)::int FROM consulta.comprovantes WHERE is_canonical = TRUE AND is_folha = TRUE)
	`).Scan(
		&snap.ValidReceipts,
		&snap.UniqueProtocols,
		&snap.QuarantinedTotal,
		&snap.CostCenters,
		&snap.Suppliers,
		&snap.Requesters,
		&snap.PayrollCanonical,
	)
	return snap, err
}

func clampLimit(v, def, maxVal int) int {
	if v <= 0 {
		return def
	}
	if v > maxVal {
		return maxVal
	}
	return v
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}

func round3(v float64) float64 {
	return float64(int(v*1000+0.5)) / 1000
}
