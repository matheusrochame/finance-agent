package replay

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadTasksFilterAndExcludeIDs(t *testing.T) {
	dir := t.TempDir()
	pedidosDir := filepath.Join(dir, "pedidos")
	emailsDir := filepath.Join(pedidosDir, "emails")
	if err := os.MkdirAll(emailsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	csvData := "id_pedido,data_hora,solicitante,email,area,texto\n" +
		"PED-0001,2026-06-01 10:00:00,Ana,ana@example.com,Tecnologia,Comprovante A\n" +
		"PED-0002,2026-06-01 10:01:00,Bruno,bruno@example.com,Marketing,Comprovante B\n"
	if err := os.WriteFile(filepath.Join(pedidosDir, "pedidos.csv"), []byte(csvData), 0o644); err != nil {
		t.Fatal(err)
	}

	slackData := `{"channel":"financeiro","messages":[{"pedido_id":"PED-0003","ts":"1780308000.000100","user":"U01","user_name":"Ana","text":"Comprovante C"}]}`
	if err := os.WriteFile(filepath.Join(pedidosDir, "slack_export.json"), []byte(slackData), 0o644); err != nil {
		t.Fatal(err)
	}

	emlData := "From: Ana <ana@example.com>\r\nSubject: Pedido\r\nDate: Mon, 01 Jun 2026 10:00:00 -0300\r\n\r\nComprovante D\r\n"
	if err := os.WriteFile(filepath.Join(emailsDir, "PED-0004.eml"), []byte(emlData), 0o644); err != nil {
		t.Fatal(err)
	}

	// Exclude eval IDs (PED-0002 and PED-0004) -> leaves only PED-0001 and PED-0003
	exclude := map[string]struct{}{"PED-0002": {}, "PED-0004": {}}
	tasks, err := loadTasks(dir, nil, exclude)
	if err != nil {
		t.Fatalf("loadTasks exclude error: %v", err)
	}
	if len(tasks) != 2 || tasks[0].idPedido != "PED-0001" || tasks[1].idPedido != "PED-0003" {
		t.Fatalf("expected [PED-0001 PED-0003], got %+v", tasks)
	}

	// Allow only eval IDs (PED-0002 and PED-0004) -> leaves only PED-0002 and PED-0004
	allow := map[string]struct{}{"PED-0002": {}, "PED-0004": {}}
	evalTasks, err := loadTasks(dir, allow, nil)
	if err != nil {
		t.Fatalf("loadTasks allow error: %v", err)
	}
	if len(evalTasks) != 2 || evalTasks[0].idPedido != "PED-0002" || evalTasks[1].idPedido != "PED-0004" {
		t.Fatalf("expected [PED-0002 PED-0004], got %+v", evalTasks)
	}
}
