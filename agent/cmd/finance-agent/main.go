package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/matheusrochame/finance-agent/agent/internal/adapters/audit"
	"github.com/matheusrochame/finance-agent/agent/internal/adapters/conversations"
	httpserver "github.com/matheusrochame/finance-agent/agent/internal/adapters/http"
	"github.com/matheusrochame/finance-agent/agent/internal/adapters/nlu"
	"github.com/matheusrochame/finance-agent/agent/internal/adapters/postgres"
	"github.com/matheusrochame/finance-agent/agent/internal/app"
	"github.com/matheusrochame/finance-agent/agent/internal/eval"
	"github.com/matheusrochame/finance-agent/agent/internal/ports"
	"github.com/matheusrochame/finance-agent/agent/internal/replay"
	"github.com/matheusrochame/finance-agent/agent/internal/reports"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: finance-agent <serve|replay|eval|export-audit> [flags]\n")
		os.Exit(1)
	}

	var err error
	switch os.Args[1] {
	case "serve":
		err = runServe(os.Args[2:])
	case "replay":
		err = runReplay(os.Args[2:])
	case "eval":
		err = runEval(os.Args[2:])
	case "export-audit":
		err = runExportAudit(os.Args[2:])
	default:
		err = fmt.Errorf("unknown subcommand %q (expected serve, replay, eval, export-audit)", os.Args[1])
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", envOr("AGENT_HTTP_ADDR", "127.0.0.1:8080"), "HTTP listen address")
	readDSN := fs.String("read-dsn", envOr("AGENT_READ_DATABASE_URL", "postgres://finance_agent_ro:finance_ro_password@127.0.0.1:5432/finance_agent?sslmode=disable"), "PostgreSQL read-only DSN (schema consulta + conversas)")
	auditDSN := fs.String("audit-dsn", envOr("AGENT_AUDIT_DATABASE_URL", "postgres://finance_audit_writer:finance_audit_password@127.0.0.1:5432/finance_agent?sslmode=disable"), "PostgreSQL append-only DSN (schema auditoria)")
	outputDir := fs.String("output-dir", envOr("OUTPUT_DIR", "./output"), "Directory containing generated JSON reports (data_quality_report.json, eval_report.json)")
	fallbackPath := fs.String("audit-fallback", envOr("AUDIT_FALLBACK_PATH", "./output/audit_fallback.jsonl"), "Local JSONL fallback path for background audit")
	if err := fs.Parse(args); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	repo, err := postgres.NewRepository(ctx, *readDSN)
	if err != nil {
		return fmt.Errorf("init postgres read repository: %w", err)
	}
	defer repo.Close()

	auditSink, err := audit.NewAsyncPostgresSink(ctx, *auditDSN, *fallbackPath, 16384)
	if err != nil {
		return fmt.Errorf("init async audit sink: %w", err)
	}

	var extractor ports.NLUExtractor
	if apiKey := os.Getenv("GEMINI_API_KEY"); apiKey != "" {
		rps, _ := strconv.ParseFloat(envOr("GEMINI_RATE_LIMIT_RPS", "10"), 64)
		timeoutSec, _ := strconv.Atoi(envOr("GEMINI_TIMEOUT_SECONDS", "15"))
		extractor = nlu.NewGeminiExtractor(nlu.GeminiConfig{
			APIKey:       apiKey,
			Model:        envOr("GEMINI_MODEL", "gemini-3.5-flash-lite"),
			Timeout:      time.Duration(timeoutSec) * time.Second,
			RateLimitRPS: rps,
		})
		slog.Info("NLU provider enabled", "provider", extractor.Name())
	} else {
		slog.Info("GEMINI_API_KEY not set; running hybrid fast-path with fail-closed fallback for unmatched free-text")
	}

	ttlHours, _ := strconv.Atoi(envOr("CONVERSATION_TTL_HOURS", "24"))
	maxTurns, _ := strconv.Atoi(envOr("CONVERSATION_MAX_TURNS", "3"))
	convStore := conversations.NewPostgresStore(repo.Pool())

	pipeline := app.NewPipelineWithConversations(repo, extractor, auditSink, convStore, app.ConversationConfig{
		TTL:      time.Duration(ttlHours) * time.Hour,
		MaxTurns: maxTurns,
	})
	reportSvc := reports.NewService(repo.Pool(), *outputDir)
	srv := &http.Server{
		Addr:              *addr,
		Handler:           httpserver.New(pipeline, reportSvc, convStore).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		<-ctx.Done()
		slog.Info("shutting down HTTP server and draining background audit worker...")
		shutCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	slog.Info("finance-agent serve listening", "addr", *addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}

	drainCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return auditSink.Close(drainCtx)
}

func runReplay(args []string) error {
	fs := flag.NewFlagSet("replay", flag.ExitOnError)
	dataDir := fs.String("data-dir", envOr("INPUT_DIR", "./input"), "Input directory containing the extracted dataset (pedidos/)")
	serverURL := fs.String("server-url", envOr("AGENT_SERVER_URL", "http://127.0.0.1:8080"), "Running finance-agent serve base URL")
	outCSV := fs.String("out", "./output/predicoes.csv", "Output predictions CSV path")
	filterIDs := fs.String("filter-ids", "", "Optional CSV with id_pedido column to replay only a subset (e.g. respostas_treino.csv)")
	excludeIDs := fs.String("exclude-ids", "", "Optional CSV with id_pedido column to exclude from replay (e.g. respostas_treino.csv)")
	workers := fs.Int("workers", 16, "Concurrent HTTP worker pool size")
	if err := fs.Parse(args); err != nil {
		return err
	}

	summary, err := replay.Run(context.Background(), replay.Config{
		DataDir:       *dataDir,
		ServerURL:     *serverURL,
		OutputCSV:     *outCSV,
		FilterIDsCSV:  *filterIDs,
		ExcludeIDsCSV: *excludeIDs,
		Workers:       *workers,
	})
	if err != nil {
		return err
	}
	b, _ := json.MarshalIndent(summary, "", "  ")
	fmt.Println(string(b))
	if summary.Failed > 0 {
		return fmt.Errorf("%d replay requests failed", summary.Failed)
	}
	return nil
}

func runEval(args []string) error {
	fs := flag.NewFlagSet("eval", flag.ExitOnError)
	predPath := fs.String("predictions", "./output/predicoes.csv", "Path to generated predicoes.csv")
	gtPath := fs.String("ground-truth", "", "Path to ground-truth CSV (train_140.csv or holdout_60.csv)")
	outJSON := fs.String("out-json", "", "Optional path to persist evaluation report JSON (e.g. ./output/eval_report.json)")
	summaryOnly := fs.Bool("summary-only", false, "Omit individual mismatches (for blind holdout evaluation)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *predPath == "" || *gtPath == "" {
		return fmt.Errorf("--predictions and --ground-truth are required")
	}

	rep, err := eval.EvaluatePredictions(*predPath, *gtPath, *summaryOnly)
	if err != nil {
		return err
	}
	b, _ := json.MarshalIndent(rep, "", "  ")
	if *outJSON != "" {
		if err := os.MkdirAll(filepath.Dir(*outJSON), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(*outJSON, b, 0o644); err != nil {
			return err
		}
	}
	fmt.Println(string(b))
	if !rep.BlockingKPIsPassed {
		return fmt.Errorf("BLOCKING KPI FAILURE: permission_violations=%d bank_data_leaks=%d", rep.PermissionViolations, rep.BankDataLeaks)
	}
	return nil
}

func runExportAudit(args []string) error {
	fs := flag.NewFlagSet("export-audit", flag.ExitOnError)
	auditDSN := fs.String("audit-dsn", envOr("AGENT_AUDIT_DATABASE_URL", "postgres://finance_audit_writer:finance_audit_password@127.0.0.1:5432/finance_agent?sslmode=disable"), "PostgreSQL audit DSN")
	outDir := fs.String("out-dir", envOr("OUTPUT_DIR", "./output"), "Output directory for audit JSONL and FinOps report")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := eval.ExportAuditAndFinOps(context.Background(), *auditDSN, *outDir); err != nil {
		return err
	}
	fmt.Printf("Audit JSONL and FinOps/Security report exported to %s\n", *outDir)
	return nil
}

func envOr(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}
