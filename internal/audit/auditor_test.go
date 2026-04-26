package auditor_test

import (
	"os"
	"path/filepath"
	"testing"
	audit "testovoe/internal/audit"
)

func newAuditor() *audit.Auditor {
	return audit.NewAuditor()
}

// ────────────────────────────────────────────────────────────────────────────
// AuditBytes
// ────────────────────────────────────────────────────────────────────────────

func TestAuditBytes_JSON_FindsIssues(t *testing.T) {
	a := newAuditor()
	data := []byte(`{"log": {"level": "debug"}, "database": {"password": "secret123"}}`)
	issues, err := a.AuditBytes(data)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(issues) == 0 {
		t.Error("ожидались проблемы в конфиге с debug и паролем")
	}
}

func TestAuditBytes_YAML_FindsIssues(t *testing.T) {
	a := newAuditor()
	data := []byte("log:\n  level: debug\ndatabase:\n  password: secret123\n")
	issues, err := a.AuditBytes(data)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(issues) == 0 {
		t.Error("ожидались проблемы в YAML-конфиге")
	}
}

func TestAuditBytes_CleanConfig_NoIssues(t *testing.T) {
	a := newAuditor()
	data := []byte(`{
		"log": {"level": "info"},
		"database": {"password": "${DB_PASS}", "tls_verify": true},
		"server": {"host": "127.0.0.1"},
		"storage": {"digest-algorithm": "SHA-256"}
	}`)
	issues, err := a.AuditBytes(data)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(issues) != 0 {
		t.Errorf("чистый конфиг не должен давать проблем, найдено %d", len(issues))
	}
}

func TestAuditBytes_InvalidInput(t *testing.T) {
	a := newAuditor()
	_, err := a.AuditBytes([]byte(`{broken json`))
	if err == nil {
		t.Error("ожидалась ошибка для невалидного JSON")
	}
}

func TestAuditBytes_EmptyInput(t *testing.T) {
	a := newAuditor()
	// Пустой YAML — валидный пустой документ
	issues, err := a.AuditBytes([]byte(""))
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(issues) != 0 {
		t.Errorf("пустой конфиг не должен давать проблем, найдено %d", len(issues))
	}
}

func TestAuditBytes_ReturnsRuleID(t *testing.T) {
	a := newAuditor()
	issues, err := a.AuditBytes([]byte(`{"log": {"level": "debug"}}`))
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	found := false
	for _, i := range issues {
		if i.RuleID == "DEBUG_MODE" {
			found = true
		}
	}
	if !found {
		t.Error("ожидалась проблема с rule_id=DEBUG_MODE")
	}
}

// ────────────────────────────────────────────────────────────────────────────
// AuditFile
// ────────────────────────────────────────────────────────────────────────────

func TestAuditFile_YAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := "log:\n  level: debug\nserver:\n  host: 0.0.0.0\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("не удалось создать файл: %v", err)
	}

	a := newAuditor()
	result, err := a.AuditFile(path)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if result.File != path {
		t.Errorf("ожидался путь %q, получен %q", path, result.File)
	}
	if len(result.Issues) == 0 {
		t.Error("ожидались проблемы")
	}
}

func TestAuditFile_JSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{"database": {"password": "secret", "tls_verify": false}}`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("не удалось создать файл: %v", err)
	}

	a := newAuditor()
	result, err := a.AuditFile(path)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(result.Issues) == 0 {
		t.Error("ожидались проблемы")
	}
}

func TestAuditFile_NotFound(t *testing.T) {
	a := newAuditor()
	_, err := a.AuditFile("/nonexistent/config.yaml")
	if err == nil {
		t.Error("ожидалась ошибка для несуществующего файла")
	}
}

func TestAuditFile_CleanConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "clean.json")
	content := `{"log": {"level": "info"}, "server": {"host": "127.0.0.1"}}`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("не удалось создать файл: %v", err)
	}

	a := newAuditor()
	result, err := a.AuditFile(path)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(result.Issues) != 0 {
		t.Errorf("чистый конфиг не должен давать проблем, найдено %d", len(result.Issues))
	}
}

// ────────────────────────────────────────────────────────────────────────────
// AuditDir
// ────────────────────────────────────────────────────────────────────────────

func TestAuditDir_FindsAllConfigs(t *testing.T) {
	dir := t.TempDir()

	configs := map[string]string{
		"app.yaml":       "log:\n  level: debug\n",
		"db.json":        `{"database": {"password": "secret"}}`,
		"sub/cache.yaml": "server:\n  host: 0.0.0.0\n",
		"ignore.txt":     "not a config",
	}

	for name, content := range configs {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatalf("не удалось создать %s: %v", name, err)
		}
	}

	a := newAuditor()
	results, err := a.AuditDir(dir)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}

	// Должны быть обработаны 3 конфига (txt пропущен)
	if len(results) != 3 {
		t.Errorf("ожидалось 3 результата, получено %d", len(results))
	}

	// Каждый результат должен содержать хотя бы одну проблему
	for _, r := range results {
		if len(r.Issues) == 0 {
			t.Errorf("файл %q должен содержать проблемы", r.File)
		}
	}
}

func TestAuditDir_NonexistentDir(t *testing.T) {
	a := newAuditor()
	_, err := a.AuditDir("/nonexistent/directory")
	if err == nil {
		t.Error("ожидалась ошибка для несуществующей директории")
	}
}

func TestAuditDir_EmptyDir(t *testing.T) {
	dir := t.TempDir()
	a := newAuditor()
	results, err := a.AuditDir(dir)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(results) != 0 {
		t.Errorf("пустая директория должна давать 0 результатов, получено %d", len(results))
	}
}

func TestAuditDir_ResultsHavePaths(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("key: val\n"), 0644); err != nil {
		t.Fatal(err)
	}

	a := newAuditor()
	results, err := a.AuditDir(dir)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("ожидался 1 результат, получено %d", len(results))
	}
	if results[0].File == "" {
		t.Error("результат должен содержать путь к файлу")
	}
}
