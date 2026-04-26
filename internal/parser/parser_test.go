package parser_test

import (
	"os"
	"path/filepath"
	"testing"

	"testovoe/internal/parser"
)

// ────────────────────────────────────────────────────────────────────────────
// Parse — JSON
// ────────────────────────────────────────────────────────────────────────────

func TestParse_JSON_FlatKeys(t *testing.T) {
	data := []byte(`{"server": {"host": "localhost", "port": 8080}}`)
	result, err := parser.Parse(data, "json")
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	server, ok := result["server"].(map[string]interface{})
	if !ok {
		t.Fatal("ожидался объект server")
	}
	if server["host"] != "localhost" {
		t.Errorf("ожидался host=localhost, получено %v", server["host"])
	}
}

func TestParse_JSON_NestedStructure(t *testing.T) {
	data := []byte(`{"a": {"b": {"c": "deep"}}}`)
	result, err := parser.Parse(data, "json")
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	a := result["a"].(map[string]interface{})
	b := a["b"].(map[string]interface{})
	if b["c"] != "deep" {
		t.Errorf("ожидалось deep, получено %v", b["c"])
	}
}

func TestParse_JSON_InvalidInput(t *testing.T) {
	_, err := parser.Parse([]byte(`{invalid json}`), "json")
	if err == nil {
		t.Error("ожидалась ошибка для невалидного JSON")
	}
}

func TestParse_JSON_EmptyObject(t *testing.T) {
	result, err := parser.Parse([]byte(`{}`), "json")
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(result) != 0 {
		t.Errorf("ожидался пустой map, получено %v", result)
	}
}

// ────────────────────────────────────────────────────────────────────────────
// Parse — YAML
// ────────────────────────────────────────────────────────────────────────────

func TestParse_YAML_Basic(t *testing.T) {
	data := []byte("server:\n  host: localhost\n  port: 8080\n")
	result, err := parser.Parse(data, "yaml")
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	server, ok := result["server"].(map[string]interface{})
	if !ok {
		t.Fatalf("ожидался объект server, получено %T", result["server"])
	}
	if server["host"] != "localhost" {
		t.Errorf("ожидался host=localhost, получено %v", server["host"])
	}
}

func TestParse_YAML_BooleanValues(t *testing.T) {
	data := []byte("tls:\n  enabled: false\n  verify: true\n")
	result, err := parser.Parse(data, "yaml")
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	tls := result["tls"].(map[string]interface{})
	if tls["enabled"] != false {
		t.Errorf("ожидалось enabled=false, получено %v", tls["enabled"])
	}
}

func TestParse_YAML_EmptyDocument(t *testing.T) {
	result, err := parser.Parse([]byte(""), "yaml")
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if result == nil {
		t.Error("результат не должен быть nil для пустого документа")
	}
}

func TestParse_YAML_InvalidInput(t *testing.T) {
	_, err := parser.Parse([]byte("key: [unclosed"), "yaml")
	if err == nil {
		t.Error("ожидалась ошибка для невалидного YAML")
	}
}

// ────────────────────────────────────────────────────────────────────────────
// Parse — автодетект формата
// ────────────────────────────────────────────────────────────────────────────

func TestParse_AutoDetect_JSON(t *testing.T) {
	data := []byte(`{"version": "1.0"}`)
	result, err := parser.Parse(data, "")
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if result["version"] != "1.0" {
		t.Errorf("ожидалась version=1.0, получено %v", result["version"])
	}
}

func TestParse_AutoDetect_YAML(t *testing.T) {
	data := []byte("version: \"1.0\"\nlog:\n  level: info\n")
	result, err := parser.Parse(data, "")
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if result["version"] != "1.0" {
		t.Errorf("ожидалась version=1.0, получено %v", result["version"])
	}
}

func TestParse_AutoDetect_JSONArray(t *testing.T) {
	// JSON-массив в корне — тоже детектируется как JSON (и вернёт ошибку т.к. не объект)
	_, err := parser.Parse([]byte(`[1, 2, 3]`), "")
	// Ожидаем либо ошибку (не объект), либо nil — главное что не паникует
	_ = err
}

// ────────────────────────────────────────────────────────────────────────────
// ParseFile
// ────────────────────────────────────────────────────────────────────────────

func TestParseFile_YAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := "server:\n  host: 127.0.0.1\n  port: 8080\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("не удалось создать файл: %v", err)
	}

	result, err := parser.ParseFile(path)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	server := result["server"].(map[string]interface{})
	if server["host"] != "127.0.0.1" {
		t.Errorf("ожидался host=127.0.0.1, получено %v", server["host"])
	}
}

func TestParseFile_JSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{"version": "2.0", "debug": false}`
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("не удалось создать файл: %v", err)
	}

	result, err := parser.ParseFile(path)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if result["version"] != "2.0" {
		t.Errorf("ожидалась version=2.0, получено %v", result["version"])
	}
}

func TestParseFile_YML_Extension(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yml")
	if err := os.WriteFile(path, []byte("key: value\n"), 0644); err != nil {
		t.Fatalf("не удалось создать файл: %v", err)
	}
	result, err := parser.ParseFile(path)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if result["key"] != "value" {
		t.Errorf("ожидался key=value, получено %v", result["key"])
	}
}

func TestParseFile_NotFound(t *testing.T) {
	_, err := parser.ParseFile("/nonexistent/path/config.yaml")
	if err == nil {
		t.Error("ожидалась ошибка для несуществующего файла")
	}
}

func TestParseFile_InvalidContent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "broken.json")
	if err := os.WriteFile(path, []byte(`{broken`), 0644); err != nil {
		t.Fatalf("не удалось создать файл: %v", err)
	}
	_, err := parser.ParseFile(path)
	if err == nil {
		t.Error("ожидалась ошибка для невалидного JSON")
	}
}

// ────────────────────────────────────────────────────────────────────────────
// WalkDir
// ────────────────────────────────────────────────────────────────────────────

func TestWalkDir_FindsConfigFiles(t *testing.T) {
	dir := t.TempDir()

	files := map[string]string{
		"app.yaml":           "version: 1\n",
		"db.json":            `{"host": "localhost"}`,
		"readme.txt":         "ignore me",
		"subdir/cache.yaml":  "cache:\n  ttl: 60\n",
		"subdir/ignore.html": "<html/>",
	}

	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatalf("не удалось создать директорию: %v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatalf("не удалось создать файл %s: %v", name, err)
		}
	}

	entries, err := parser.WalkDir(dir)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}

	// Должны найти: app.yaml, db.json, subdir/cache.yaml (3 файла)
	if len(entries) != 3 {
		t.Errorf("ожидалось 3 файла конфига, найдено %d", len(entries))
	}
}

func TestWalkDir_NonexistentDir(t *testing.T) {
	_, err := parser.WalkDir("/nonexistent/directory")
	if err == nil {
		t.Error("ожидалась ошибка для несуществующей директории")
	}
}

func TestWalkDir_EmptyDir(t *testing.T) {
	dir := t.TempDir()
	entries, err := parser.WalkDir(dir)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("ожидалось 0 файлов в пустой директории, найдено %d", len(entries))
	}
}

func TestWalkDir_EntryHasPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("key: val\n"), 0644); err != nil {
		t.Fatalf("не удалось создать файл: %v", err)
	}

	entries, err := parser.WalkDir(dir)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("ожидался 1 файл, найдено %d", len(entries))
	}
	if entries[0].Path != path {
		t.Errorf("ожидался путь %q, получен %q", path, entries[0].Path)
	}
}

func TestWalkDir_SkipsBrokenFiles(t *testing.T) {
	dir := t.TempDir()

	// Один валидный и один битый файл
	if err := os.WriteFile(filepath.Join(dir, "good.yaml"), []byte("key: val\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte(`{broken`), 0644); err != nil {
		t.Fatal(err)
	}

	entries, err := parser.WalkDir(dir)
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	// Битый файл пропускается, валидный остаётся
	if len(entries) != 1 {
		t.Errorf("ожидался 1 файл (битый пропущен), найдено %d", len(entries))
	}
}
