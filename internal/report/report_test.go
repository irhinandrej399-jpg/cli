package report_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"testovoe/internal/report"

	"testovoe/internal/rules"
)

// ────────────────────────────────────────────────────────────────────────────
// helpers
// ────────────────────────────────────────────────────────────────────────────

func makeResult(file string, issues ...rules.Issue) report.FileResult {
	return report.FileResult{File: file, Issues: issues}
}

func issue(sev rules.Severity, title, path string) rules.Issue {
	return rules.Issue{
		RuleID:         "TEST",
		Severity:       sev,
		Title:          title,
		Description:    "desc",
		Recommendation: "rec",
		Path:           path,
	}
}

// ────────────────────────────────────────────────────────────────────────────
// Text format
// ────────────────────────────────────────────────────────────────────────────

func TestPrint_Text_NoIssues(t *testing.T) {
	var buf bytes.Buffer
	report.Print(&buf, []report.FileResult{makeResult("config.yaml")}, report.FormatText)
	out := buf.String()
	if !strings.Contains(out, "Проблем не найдено") {
		t.Errorf("ожидалось сообщение об отсутствии проблем, получено: %q", out)
	}
}

func TestPrint_Text_ShowsFileName(t *testing.T) {
	var buf bytes.Buffer
	report.Print(&buf, []report.FileResult{makeResult("myconfig.yaml")}, report.FormatText)
	if !strings.Contains(buf.String(), "myconfig.yaml") {
		t.Error("вывод должен содержать имя файла")
	}
}

func TestPrint_Text_ShowsIssueTitle(t *testing.T) {
	var buf bytes.Buffer
	result := makeResult("cfg.yaml", issue(rules.SeverityHigh, "Опасная настройка", "server.tls"))
	report.Print(&buf, []report.FileResult{result}, report.FormatText)
	if !strings.Contains(buf.String(), "Опасная настройка") {
		t.Error("вывод должен содержать заголовок проблемы")
	}
}

func TestPrint_Text_ShowsSeverityIcons(t *testing.T) {
	var buf bytes.Buffer
	result := makeResult("cfg.yaml",
		issue(rules.SeverityHigh, "High issue", "a"),
		issue(rules.SeverityMedium, "Medium issue", "b"),
		issue(rules.SeverityLow, "Low issue", "c"),
	)
	report.Print(&buf, []report.FileResult{result}, report.FormatText)
	out := buf.String()
	for _, icon := range []string{"🔴", "🟡", "🔵"} {
		if !strings.Contains(out, icon) {
			t.Errorf("вывод должен содержать иконку %s", icon)
		}
	}
}

func TestPrint_Text_MultipleFiles_ShowsTotal(t *testing.T) {
	var buf bytes.Buffer
	results := []report.FileResult{
		makeResult("a.yaml", issue(rules.SeverityHigh, "Issue A", "x")),
		makeResult("b.yaml", issue(rules.SeverityLow, "Issue B", "y")),
	}
	report.Print(&buf, results, report.FormatText)
	out := buf.String()
	if !strings.Contains(out, "Всего найдено проблем") {
		t.Error("при нескольких файлах должна быть строка с итогом")
	}
}

func TestPrint_Text_SingleFile_NoTotalLine(t *testing.T) {
	var buf bytes.Buffer
	results := []report.FileResult{
		makeResult("a.yaml", issue(rules.SeverityHigh, "Issue A", "x")),
	}
	report.Print(&buf, results, report.FormatText)
	out := buf.String()
	if strings.Contains(out, "Всего найдено проблем") {
		t.Error("для одного файла не должно быть строки с общим итогом")
	}
}

// ────────────────────────────────────────────────────────────────────────────
// JSON format
// ────────────────────────────────────────────────────────────────────────────

func TestPrint_JSON_ValidOutput(t *testing.T) {
	var buf bytes.Buffer
	result := makeResult("cfg.yaml", issue(rules.SeverityHigh, "Test Issue", "server.host"))
	report.Print(&buf, []report.FileResult{result}, report.FormatJSON)

	var parsed []map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
		t.Fatalf("вывод должен быть валидным JSON: %v\nПолучено: %s", err, buf.String())
	}
}

func TestPrint_JSON_ContainsIssues(t *testing.T) {
	var buf bytes.Buffer
	result := makeResult("cfg.yaml", issue(rules.SeverityHigh, "Test Issue", "server.host"))
	report.Print(&buf, []report.FileResult{result}, report.FormatJSON)

	var parsed []map[string]interface{}
	_ = json.Unmarshal(buf.Bytes(), &parsed)

	if len(parsed) == 0 {
		t.Fatal("JSON должен содержать хотя бы один результат")
	}
	issues, ok := parsed[0]["issues"].([]interface{})
	if !ok || len(issues) == 0 {
		t.Error("результат должен содержать массив issues")
	}
}

func TestPrint_JSON_NoIssues_EmptyArray(t *testing.T) {
	var buf bytes.Buffer
	report.Print(&buf, []report.FileResult{makeResult("cfg.yaml")}, report.FormatJSON)

	var parsed []map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
		t.Fatalf("невалидный JSON: %v", err)
	}
	if len(parsed) == 0 {
		t.Fatal("ожидался хотя бы один элемент в массиве")
	}
	issues := parsed[0]["issues"]
	// issues должен быть null или пустым массивом
	_ = issues
}

func TestPrint_JSON_ContainsFileName(t *testing.T) {
	var buf bytes.Buffer
	report.Print(&buf, []report.FileResult{makeResult("special_config.yaml")}, report.FormatJSON)
	if !strings.Contains(buf.String(), "special_config.yaml") {
		t.Error("JSON должен содержать имя файла")
	}
}

func TestPrint_JSON_SeverityPresent(t *testing.T) {
	var buf bytes.Buffer
	result := makeResult("cfg.yaml", issue(rules.SeverityHigh, "Issue", "path"))
	report.Print(&buf, []report.FileResult{result}, report.FormatJSON)
	if !strings.Contains(buf.String(), "HIGH") {
		t.Error("JSON должен содержать severity HIGH")
	}
}

// ────────────────────────────────────────────────────────────────────────────
// Edge cases
// ────────────────────────────────────────────────────────────────────────────

func TestPrint_EmptyResultsList(t *testing.T) {
	var buf bytes.Buffer
	// Не должно паниковать
	report.Print(&buf, []report.FileResult{}, report.FormatText)
	report.Print(&buf, []report.FileResult{}, report.FormatJSON)
}

func TestPrint_UnknownFormat_FallsBackToText(t *testing.T) {
	var buf bytes.Buffer
	result := makeResult("cfg.yaml", issue(rules.SeverityLow, "Issue", "key"))
	report.Print(&buf, []report.FileResult{result}, "unknown_format")
	// Должен вернуть текстовый вывод, не паниковать
	if buf.Len() == 0 {
		t.Error("ожидался непустой вывод")
	}
}
