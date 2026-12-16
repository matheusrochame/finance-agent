package postgres

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/matheusrochame/finance-agent/agent/internal/domain"
)

// Repository implements ports.ReceiptRepository backed by PostgreSQL 19 (schema consulta, read-only).
type Repository struct {
	pool *pgxpool.Pool

	mu           sync.RWMutex
	byEmail      map[string]domain.Requester
	bySlack      map[string]domain.Requester
	cacheLoaded  bool
}

func NewRepository(ctx context.Context, dsn string) (*Repository, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse postgres dsn: %w", err)
	}
	cfg.MaxConns = 32
	cfg.MinConns = 4
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping postgres: %w", err)
	}
	repo := &Repository{
		pool:    pool,
		byEmail: make(map[string]domain.Requester),
		bySlack: make(map[string]domain.Requester),
	}
	if err := repo.warmRequesterCache(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return repo, nil
}

func (r *Repository) Close() {
	if r.pool != nil {
		r.pool.Close()
	}
}

func (r *Repository) Pool() *pgxpool.Pool {
	return r.pool
}

func (r *Repository) warmRequesterCache(ctx context.Context) error {
	rows, err := r.pool.Query(ctx, `SELECT email, nome, area, id_slack FROM consulta.solicitantes`)
	if err != nil {
		return fmt.Errorf("warm solicitantes cache: %w", err)
	}
	defer rows.Close()

	byEmail := make(map[string]domain.Requester)
	bySlack := make(map[string]domain.Requester)
	for rows.Next() {
		var req domain.Requester
		if err := rows.Scan(&req.Email, &req.Nome, &req.Area, &req.IDSlack); err != nil {
			return fmt.Errorf("scan solicitante: %w", err)
		}
		byEmail[strings.ToLower(strings.TrimSpace(req.Email))] = req
		bySlack[strings.TrimSpace(req.IDSlack)] = req
	}
	if err := rows.Err(); err != nil {
		return err
	}

	r.mu.Lock()
	r.byEmail = byEmail
	r.bySlack = bySlack
	r.cacheLoaded = len(byEmail) > 0
	r.mu.Unlock()
	return nil
}

func (r *Repository) FindRequester(ctx context.Context, canal domain.Channel, senderID string) (*domain.Requester, error) {
	id := strings.TrimSpace(senderID)
	if id == "" {
		return nil, nil
	}
	r.mu.RLock()
	if r.cacheLoaded {
		var req domain.Requester
		var ok bool
		if canal == domain.ChannelSlack {
			req, ok = r.bySlack[id]
		} else {
			req, ok = r.byEmail[strings.ToLower(id)]
		}
		r.mu.RUnlock()
		if ok {
			return &req, nil
		}
	} else {
		r.mu.RUnlock()
	}

	var query string
	var arg string
	if canal == domain.ChannelSlack {
		query = `SELECT email, nome, area, id_slack FROM consulta.solicitantes WHERE id_slack = $1 LIMIT 1`
		arg = id
	} else {
		query = `SELECT email, nome, area, id_slack FROM consulta.solicitantes WHERE lower(email) = $1 LIMIT 1`
		arg = strings.ToLower(id)
	}
	var req domain.Requester
	err := r.pool.QueryRow(ctx, query, arg).Scan(&req.Email, &req.Nome, &req.Area, &req.IDSlack)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// Warm full cache asynchronously/lazily after ETL populates solicitantes while agent is already running.
	_ = r.warmRequesterCache(ctx)
	return &req, nil
}

func (r *Repository) FindByProtocol(ctx context.Context, protocolo string) ([]domain.Receipt, error) {
	const q = `
		SELECT protocolo, arquivo, data_pagamento, valor_centavos, favorecido, favorecido_normalizado,
		       COALESCE(cnpj, ''), COALESCE(centro_custo, ''), COALESCE(area_dona, ''), is_folha,
		       COALESCE(forma_pagamento, ''), COALESCE(conta_destino_mascarada, ''), via
		FROM consulta.comprovantes
		WHERE is_canonical = TRUE AND protocolo = $1
		LIMIT 5`
	return r.queryReceipts(ctx, q, strings.ToUpper(strings.TrimSpace(protocolo)))
}

func (r *Repository) SearchReceipts(ctx context.Context, c domain.SearchCriteria) ([]domain.Receipt, error) {
	// Path 1: Payroll receipts (CC-RH-02 / is_folha = TRUE)
	if c.IsPayroll {
		return r.searchPayroll(ctx, c)
	}

	// Path 2: Resolve supplier CNPJs via exact normalized match first, then pg_trgm similarity.
	cnpjs, err := r.resolveSupplierCNPJs(ctx, c.CNPJ, c.FornecedorNormalizado)
	if err != nil {
		return nil, err
	}

	// Strict query with matched supplier(s) + date + value (and optional forma when exact)
	if len(cnpjs) > 0 {
		recs, err := r.queryBySuppliersAndFilters(ctx, cnpjs, c)
		if err != nil {
			return nil, err
		}
		if len(recs) > 0 {
			return recs, nil
		}
	}

	// Fallback: direct pg_trgm match on consulta.comprovantes.favorecido_normalizado
	// (handles receipts whose favorecido wasn't linked to a master CNPJ)
	if c.FornecedorNormalizado != "" {
		return r.queryDirectFuzzy(ctx, c)
	}
	return nil, nil
}

func (r *Repository) searchPayroll(ctx context.Context, c domain.SearchCriteria) ([]domain.Receipt, error) {
	var where []string
	var args []any
	where = append(where, "is_canonical = TRUE", "is_folha = TRUE")

	args = appendTimeAndValueFilters(&where, args, c)

	q := baseSelect + " WHERE " + strings.Join(where, " AND ") + " ORDER BY protocolo ASC LIMIT 50"
	return r.queryReceipts(ctx, q, args...)
}

func (r *Repository) resolveSupplierCNPJs(ctx context.Context, cnpj string, normName string) ([]string, error) {
	if strings.TrimSpace(cnpj) != "" {
		return []string{strings.TrimSpace(cnpj)}, nil
	}
	if normName == "" {
		return nil, nil
	}

	// 1. Exact normalized match on master fornecedores
	rows, err := r.pool.Query(ctx, `SELECT cnpj FROM consulta.fornecedores WHERE razao_social_normalizada = $1`, normName)
	if err != nil {
		return nil, err
	}
	var exact []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			rows.Close()
			return nil, err
		}
		exact = append(exact, s)
	}
	rows.Close()
	if len(exact) > 0 {
		return exact, nil
	}

	// 2. Fuzzy pg_trgm match (handles typos like "Pama Engenharia ME" -> "Pampa Engenharia ME", "Savna" -> "Savana")
	// Guarded by full similarity >= 0.65 AND first-word similarity >= 0.30 to prevent false matches on non-existent suppliers.
	type cand struct {
		cnpj         string
		sim          float64
		firstWordSim float64
	}
	frows, err := r.pool.Query(ctx, `
		SELECT cnpj,
		       similarity(razao_social_normalizada, $1) AS sim,
		       similarity(split_part(razao_social_normalizada, ' ', 1), split_part($1, ' ', 1)) AS first_sim
		FROM consulta.fornecedores
		WHERE razao_social_normalizada % $1
		ORDER BY sim DESC
		LIMIT 5`, normName)
	if err != nil {
		return nil, err
	}
	defer frows.Close()

	var cands []cand
	for frows.Next() {
		var item cand
		if err := frows.Scan(&item.cnpj, &item.sim, &item.firstWordSim); err != nil {
			return nil, err
		}
		if item.sim >= 0.65 && item.firstWordSim >= 0.30 {
			cands = append(cands, item)
		}
	}
	if len(cands) == 0 {
		return nil, nil
	}
	// Keep top candidate and any near-ties within 0.06 similarity (date + value will disambiguate cleanly).
	topSim := cands[0].sim
	var out []string
	for _, item := range cands {
		if topSim-item.sim <= 0.06 {
			out = append(out, item.cnpj)
		}
	}
	return out, nil
}

func (r *Repository) queryBySuppliersAndFilters(ctx context.Context, cnpjs []string, c domain.SearchCriteria) ([]domain.Receipt, error) {
	var where []string
	var args []any
	where = append(where, "is_canonical = TRUE")

	args = append(args, cnpjs)
	where = append(where, fmt.Sprintf("cnpj = ANY($%d)", len(args)))

	args = appendTimeAndValueFilters(&where, args, c)

	q := baseSelect + " WHERE " + strings.Join(where, " AND ") + " ORDER BY protocolo ASC LIMIT 50"
	recs, err := r.queryReceipts(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	if len(recs) > 1 && c.FormaPagamento != "" {
		filtered := filterByForma(recs, c.FormaPagamento)
		if len(filtered) > 0 {
			return filtered, nil
		}
	}
	return recs, nil
}

func (r *Repository) queryDirectFuzzy(ctx context.Context, c domain.SearchCriteria) ([]domain.Receipt, error) {
	var where []string
	var args []any
	where = append(where, "is_canonical = TRUE")

	args = append(args, c.FornecedorNormalizado)
	where = append(where, fmt.Sprintf("favorecido_normalizado %% $%d AND similarity(favorecido_normalizado, $%d) >= 0.68 AND similarity(split_part(favorecido_normalizado, ' ', 1), split_part($%d, ' ', 1)) >= 0.30", len(args), len(args), len(args)))

	args = appendTimeAndValueFilters(&where, args, c)

	q := baseSelect + " WHERE " + strings.Join(where, " AND ") + " ORDER BY protocolo ASC LIMIT 50"
	return r.queryReceipts(ctx, q, args...)
}

func appendTimeAndValueFilters(where *[]string, args []any, c domain.SearchCriteria) []any {
	if c.DataExata != nil {
		args = append(args, c.DataExata.Format("2006-01-02"))
		*where = append(*where, fmt.Sprintf("data_pagamento = $%d::date", len(args)))
	} else if c.DataInicio != nil && c.DataFim != nil {
		args = append(args, c.DataInicio.Format("2006-01-02"), c.DataFim.Format("2006-01-02"))
		*where = append(*where, fmt.Sprintf("data_pagamento BETWEEN $%d::date AND $%d::date", len(args)-1, len(args)))
	}

	if c.ValorCentavos != nil {
		if c.ValorAproximado && c.ValorToleranciaCentavos > 0 {
			lo := *c.ValorCentavos - c.ValorToleranciaCentavos
			hi := *c.ValorCentavos + c.ValorToleranciaCentavos
			args = append(args, lo, hi)
			*where = append(*where, fmt.Sprintf("valor_centavos BETWEEN $%d AND $%d", len(args)-1, len(args)))
		} else {
			args = append(args, *c.ValorCentavos)
			*where = append(*where, fmt.Sprintf("valor_centavos = $%d", len(args)))
		}
	}
	return args
}

func filterByForma(recs []domain.Receipt, forma string) []domain.Receipt {
	var out []domain.Receipt
	for _, rec := range recs {
		if strings.EqualFold(rec.FormaPagamento, forma) {
			out = append(out, rec)
		}
	}
	return out
}

const baseSelect = `
	SELECT protocolo, arquivo, data_pagamento, valor_centavos, favorecido, favorecido_normalizado,
	       COALESCE(cnpj, ''), COALESCE(centro_custo, ''), COALESCE(area_dona, ''), is_folha,
	       COALESCE(forma_pagamento, ''), COALESCE(conta_destino_mascarada, ''), via
	FROM consulta.comprovantes`

func (r *Repository) queryReceipts(ctx context.Context, query string, args ...any) ([]domain.Receipt, error) {
	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Receipt
	for rows.Next() {
		var rec domain.Receipt
		var dt *time.Time
		var val *int64
		if err := rows.Scan(
			&rec.Protocolo,
			&rec.Arquivo,
			&dt,
			&val,
			&rec.Favorecido,
			&rec.FavorecidoNormalizado,
			&rec.CNPJ,
			&rec.CentroCusto,
			&rec.AreaDona,
			&rec.IsFolha,
			&rec.FormaPagamento,
			&rec.ContaDestinoMascarada,
			&rec.Via,
		); err != nil {
			return nil, err
		}
		rec.DataPagamento = dt
		rec.ValorCentavos = val
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
