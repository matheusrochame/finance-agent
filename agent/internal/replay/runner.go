package replay

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/matheusrochame/finance-agent/agent/internal/adapters/channels"
	"github.com/matheusrochame/finance-agent/agent/internal/domain"
)

type Config struct {
	DataDir       string
	ServerURL     string
	OutputCSV     string
	FilterIDsCSV  string
	ExcludeIDsCSV string
	Workers       int
}

type Summary struct {
	TotalRequests  int            `json:"total_requests"`
	Succeeded      int            `json:"succeeded"`
	Failed         int            `json:"failed"`
	DurationSec    float64        `json:"duration_seconds"`
	ThroughputRPS  float64        `json:"throughput_rps"`
	P50LatencyMs   float64        `json:"p50_latency_ms"`
	P95LatencyMs   float64        `json:"p95_latency_ms"`
	P99LatencyMs   float64        `json:"p99_latency_ms"`
	ActionCounts   map[string]int `json:"action_counts"`
}

type task struct {
	idPedido string
	endpoint string
	body     []byte
}

// Run streams historical channel files as real individual HTTP requests against the running `serve` API.
func Run(ctx context.Context, cfg Config) (Summary, error) {
	if cfg.Workers <= 0 {
		cfg.Workers = 16
	}

	var allowSet map[string]struct{}
	if cfg.FilterIDsCSV != "" {
		var err error
		allowSet, err = loadFilterIDs(cfg.FilterIDsCSV)
		if err != nil {
			return Summary{}, fmt.Errorf("load filter IDs: %w", err)
		}
	}

	var excludeSet map[string]struct{}
	if cfg.ExcludeIDsCSV != "" {
		var err error
		excludeSet, err = loadFilterIDs(cfg.ExcludeIDsCSV)
		if err != nil {
			return Summary{}, fmt.Errorf("load exclude IDs: %w", err)
		}
	}

	tasks, err := loadTasks(cfg.DataDir, allowSet, excludeSet)
	if err != nil {
		return Summary{}, err
	}
	if len(tasks) == 0 {
		return Summary{}, fmt.Errorf("no replay tasks found in %s", cfg.DataDir)
	}

	transport := &http.Transport{
		MaxIdleConns:        cfg.Workers * 2,
		MaxIdleConnsPerHost: cfg.Workers * 2,
		MaxConnsPerHost:     cfg.Workers * 2,
		IdleConnTimeout:     60 * time.Second,
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   30 * time.Second,
	}
	defer transport.CloseIdleConnections()

	baseURL := strings.TrimRight(cfg.ServerURL, "/")
	taskCh := make(chan task, cfg.Workers*2)
	var (
		mu        sync.Mutex
		decisions = make([]domain.Decision, 0, len(tasks))
		latencies = make([]float64, 0, len(tasks))
		failed    int
	)

	started := time.Now()
	var wg sync.WaitGroup
	for range cfg.Workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for t := range taskCh {
				reqStart := time.Now()
				dec, err := sendWithRetry(ctx, client, baseURL+t.endpoint, t.body)
				latMs := float64(time.Since(reqStart).Microseconds()) / 1000.0
				mu.Lock()
				latencies = append(latencies, latMs)
				if err != nil {
					failed++
				} else {
					decisions = append(decisions, dec)
				}
				mu.Unlock()
			}
		}()
	}

	for _, t := range tasks {
		select {
		case <-ctx.Done():
			close(taskCh)
			wg.Wait()
			return Summary{}, ctx.Err()
		case taskCh <- t:
		}
	}
	close(taskCh)
	wg.Wait()
	elapsed := time.Since(started).Seconds()

	sort.Slice(decisions, func(i, j int) bool {
		return decisions[i].IDPedido < decisions[j].IDPedido
	})

	if err := writePredictionsCSV(cfg.OutputCSV, decisions); err != nil {
		return Summary{}, err
	}

	sort.Float64s(latencies)
	actions := make(map[string]int)
	for _, d := range decisions {
		actions[string(d.Acao)]++
	}

	return Summary{
		TotalRequests: len(tasks),
		Succeeded:     len(decisions),
		Failed:        failed,
		DurationSec:   round3(elapsed),
		ThroughputRPS: round3(float64(len(decisions)) / max(elapsed, 0.001)),
		P50LatencyMs:  round3(percentile(latencies, 0.50)),
		P95LatencyMs:  round3(percentile(latencies, 0.95)),
		P99LatencyMs:  round3(percentile(latencies, 0.99)),
		ActionCounts:  actions,
	}, nil
}

func sendWithRetry(ctx context.Context, client *http.Client, url string, body []byte) (domain.Decision, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			return domain.Decision{}, err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			lastErr = err
			time.Sleep(time.Duration(100*(attempt+1)) * time.Millisecond)
			continue
		}
		respBytes, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode == http.StatusServiceUnavailable {
			lastErr = fmt.Errorf("http 503: %s", string(respBytes))
			time.Sleep(time.Duration(150*(attempt+1)) * time.Millisecond)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			return domain.Decision{}, fmt.Errorf("http %d: %s", resp.StatusCode, string(respBytes))
		}
		var dec domain.Decision
		if err := json.Unmarshal(respBytes, &dec); err != nil {
			return domain.Decision{}, err
		}
		return dec, nil
	}
	return domain.Decision{}, lastErr
}

func loadFilterIDs(path string) (map[string]struct{}, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	out := make(map[string]struct{}, len(rows))
	for i, row := range rows {
		if i == 0 || len(row) == 0 {
			continue
		}
		out[strings.TrimSpace(row[0])] = struct{}{}
	}
	return out, nil
}

func resolveDatasetDir(dataDir string) string {
	if _, err := os.Stat(filepath.Join(dataDir, "pedidos")); err == nil {
		return dataDir
	}
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return dataDir
	}
	for _, entry := range entries {
		if entry.IsDir() {
			candidate := filepath.Join(dataDir, entry.Name())
			if _, err := os.Stat(filepath.Join(candidate, "pedidos")); err == nil {
				return candidate
			}
		}
	}
	return dataDir
}

func loadTasks(dataDir string, allow, exclude map[string]struct{}) ([]task, error) {
	dataDir = resolveDatasetDir(dataDir)
	var tasks []task
	allowed := func(id string) bool {
		if allow != nil {
			if _, ok := allow[id]; !ok {
				return false
			}
		}
		if exclude != nil {
			if _, blocked := exclude[id]; blocked {
				return false
			}
		}
		return true
	}

	// 1. pedidos/pedidos.csv
	csvPath := filepath.Join(dataDir, "pedidos", "pedidos.csv")
	if f, err := os.Open(csvPath); err == nil {
		r := csv.NewReader(f)
		rows, err := r.ReadAll()
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("read pedidos.csv: %w", err)
		}
		for i, row := range rows {
			if i == 0 || len(row) < 6 {
				continue
			}
			id := strings.TrimSpace(row[0])
			if !allowed(id) {
				continue
			}
			body, _ := json.Marshal(channels.CSVPayload{
				IDPedido:    id,
				DataHora:    row[1],
				Solicitante: row[2],
				Email:       row[3],
				Area:        row[4],
				Texto:       row[5],
			})
			tasks = append(tasks, task{idPedido: id, endpoint: "/v1/ingest/csv", body: body})
		}
	}

	// 2. pedidos/slack_export.json
	slackPath := filepath.Join(dataDir, "pedidos", "slack_export.json")
	if b, err := os.ReadFile(slackPath); err == nil {
		var export struct {
			Channel  string                  `json:"channel"`
			Messages []channels.SlackPayload `json:"messages"`
		}
		if err := json.Unmarshal(b, &export); err != nil {
			return nil, fmt.Errorf("parse slack_export.json: %w", err)
		}
		for _, msg := range export.Messages {
			id := strings.TrimSpace(msg.PedidoID)
			if !allowed(id) {
				continue
			}
			body, _ := json.Marshal(msg)
			tasks = append(tasks, task{idPedido: id, endpoint: "/v1/ingest/slack", body: body})
		}
	}

	// 3. pedidos/emails/*.eml
	emailDir := filepath.Join(dataDir, "pedidos", "emails")
	entries, err := os.ReadDir(emailDir)
	if err == nil {
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".eml") {
				continue
			}
			id := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
			if !allowed(id) {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(emailDir, entry.Name()))
			if err != nil {
				return nil, err
			}
			body, _ := json.Marshal(channels.EmailPayload{
				IDPedido: id,
				RawEML:   string(raw),
			})
			tasks = append(tasks, task{idPedido: id, endpoint: "/v1/ingest/email", body: body})
		}
	}

	sort.Slice(tasks, func(i, j int) bool {
		return tasks[i].idPedido < tasks[j].idPedido
	})
	return tasks, nil
}

func writePredictionsCSV(path string, decisions []domain.Decision) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	w := csv.NewWriter(f)
	if err := w.Write([]string{"id_pedido", "acao", "protocolo", "arquivo", "justificativa", "resposta_rascunho"}); err != nil {
		return err
	}
	for _, d := range decisions {
		if err := w.Write([]string{
			d.IDPedido,
			string(d.Acao),
			d.Protocolo,
			d.Arquivo,
			d.Justificativa,
			d.RespostaRascunho,
		}); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(float64(len(sorted)-1) * p)
	return sorted[idx]
}

func round3(v float64) float64 {
	return float64(int(v*1000+0.5)) / 1000
}
