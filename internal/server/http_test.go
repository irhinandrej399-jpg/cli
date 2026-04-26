package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	audit "testovoe/internal/audit"
	"testovoe/internal/server"
)

// ────────────────────────────────────────────────────────────────────────────
// helpers
// ────────────────────────────────────────────────────────────────────────────

func newTestHTTPServer() *server.HTTPServer {
	return server.NewHTTPServer(":0", audit.NewAuditor())
}

func doRequest(t *testing.T, srv *server.HTTPServer, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var bodyReader *strings.Reader
	if body != "" {
		bodyReader = strings.NewReader(body)
	} else {
		bodyReader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, bodyReader)
	w := httptest.NewRecorder()

	switch path {
	case "/audit":
		srv.HandleAudit(w, req)
	case "/health":
		srv.HandleHealth(w, req)
	}
	return w
}

// ────────────────────────────────────────────────────────────────────────────
// /audit — метод
// ────────────────────────────────────────────────────────────────────────────

func TestHandleAudit_GET_MethodNotAllowed(t *testing.T) {
	srv := newTestHTTPServer()
	w := doRequest(t, srv, http.MethodGet, "/audit", "")
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("ожидался 405, получен %d", w.Code)
	}
}

func TestHandleAudit_PUT_MethodNotAllowed(t *testing.T) {
	srv := newTestHTTPServer()
	w := doRequest(t, srv, http.MethodPut, "/audit", `{"key": "val"}`)
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("ожидался 405, получен %d", w.Code)
	}
}

// ────────────────────────────────────────────────────────────────────────────
// /audit — тело запроса
// ────────────────────────────────────────────────────────────────────────────

func TestHandleAudit_EmptyBody_BadRequest(t *testing.T) {
	srv := newTestHTTPServer()
	req := httptest.NewRequest(http.MethodPost, "/audit", bytes.NewReader([]byte{}))
	w := httptest.NewRecorder()
	srv.HandleAudit(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("ожидался 400, получен %d", w.Code)
	}
}

func TestHandleAudit_InvalidConfig_UnprocessableEntity(t *testing.T) {
	srv := newTestHTTPServer()
	req := httptest.NewRequest(http.MethodPost, "/audit", strings.NewReader(`{broken json`))
	w := httptest.NewRecorder()
	srv.HandleAudit(w, req)
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("ожидался 422, получен %d", w.Code)
	}
}

// ────────────────────────────────────────────────────────────────────────────
// /audit — корректные запросы
// ────────────────────────────────────────────────────────────────────────────

func TestHandleAudit_JSON_FindsIssues(t *testing.T) {
	srv := newTestHTTPServer()
	body := `{"log": {"level": "debug"}, "database": {"password": "secret123"}}`
	req := httptest.NewRequest(http.MethodPost, "/audit", strings.NewReader(body))
	w := httptest.NewRecorder()
	srv.HandleAudit(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ожидался 200, получен %d", w.Code)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("невалидный JSON в ответе: %v", err)
	}

	totalIssues := resp["total_issues"].(float64)
	if totalIssues == 0 {
		t.Error("ожидались проблемы в ответе")
	}
}

func TestHandleAudit_YAML_FindsIssues(t *testing.T) {
	srv := newTestHTTPServer()
	body := "log:\n  level: debug\nserver:\n  host: 0.0.0.0\n"
	req := httptest.NewRequest(http.MethodPost, "/audit", strings.NewReader(body))
	w := httptest.NewRecorder()
	srv.HandleAudit(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ожидался 200, получен %d", w.Code)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("невалидный JSON: %v", err)
	}
	if resp["total_issues"].(float64) == 0 {
		t.Error("ожидались проблемы")
	}
}

func TestHandleAudit_CleanConfig_ZeroIssues(t *testing.T) {
	srv := newTestHTTPServer()
	body := `{"log": {"level": "info"}, "server": {"host": "127.0.0.1"}}`
	req := httptest.NewRequest(http.MethodPost, "/audit", strings.NewReader(body))
	w := httptest.NewRecorder()
	srv.HandleAudit(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ожидался 200, получен %d", w.Code)
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("невалидный JSON: %v", err)
	}
	if resp["total_issues"].(float64) != 0 {
		t.Errorf("ожидалось 0 проблем, получено %v", resp["total_issues"])
	}
}

// ────────────────────────────────────────────────────────────────────────────
// /audit — формат ответа
// ────────────────────────────────────────────────────────────────────────────

func TestHandleAudit_Response_ContentTypeJSON(t *testing.T) {
	srv := newTestHTTPServer()
	body := `{"log": {"level": "debug"}}`
	req := httptest.NewRequest(http.MethodPost, "/audit", strings.NewReader(body))
	w := httptest.NewRecorder()
	srv.HandleAudit(w, req)

	ct := w.Header().Get("Content-Type")
	if !strings.Contains(ct, "application/json") {
		t.Errorf("ожидался Content-Type application/json, получен %q", ct)
	}
}

func TestHandleAudit_Response_HasIssuesField(t *testing.T) {
	srv := newTestHTTPServer()
	body := `{"log": {"level": "debug"}}`
	req := httptest.NewRequest(http.MethodPost, "/audit", strings.NewReader(body))
	w := httptest.NewRecorder()
	srv.HandleAudit(w, req)

	var resp map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)

	if _, ok := resp["issues"]; !ok {
		t.Error("ответ должен содержать поле issues")
	}
	if _, ok := resp["total_issues"]; !ok {
		t.Error("ответ должен содержать поле total_issues")
	}
}

func TestHandleAudit_Response_IssuesNotNull(t *testing.T) {
	srv := newTestHTTPServer()
	// Чистый конфиг — issues должен быть [] а не null
	body := `{"log": {"level": "info"}}`
	req := httptest.NewRequest(http.MethodPost, "/audit", strings.NewReader(body))
	w := httptest.NewRecorder()
	srv.HandleAudit(w, req)

	var resp map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)

	issues, ok := resp["issues"].([]interface{})
	if !ok {
		t.Errorf("issues должен быть массивом, получено %T", resp["issues"])
		return
	}
	if issues == nil {
		t.Error("issues не должен быть null")
	}
}

func TestHandleAudit_Response_IssueHasRequiredFields(t *testing.T) {
	srv := newTestHTTPServer()
	body := `{"log": {"level": "debug"}}`
	req := httptest.NewRequest(http.MethodPost, "/audit", strings.NewReader(body))
	w := httptest.NewRecorder()
	srv.HandleAudit(w, req)

	var resp map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)

	issues := resp["issues"].([]interface{})
	if len(issues) == 0 {
		t.Fatal("ожидалась хотя бы одна проблема")
	}

	issue := issues[0].(map[string]interface{})
	for _, field := range []string{"rule_id", "severity", "title", "description", "recommendation"} {
		if issue[field] == nil || issue[field] == "" {
			t.Errorf("поле %q не должно быть пустым", field)
		}
	}
}

func TestHandleAudit_ErrorResponse_HasErrorField(t *testing.T) {
	srv := newTestHTTPServer()
	req := httptest.NewRequest(http.MethodPost, "/audit", bytes.NewReader([]byte{}))
	w := httptest.NewRecorder()
	srv.HandleAudit(w, req)

	var resp map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)

	if resp["error"] == nil {
		t.Error("ответ об ошибке должен содержать поле error")
	}
}

// ────────────────────────────────────────────────────────────────────────────
// /health
// ────────────────────────────────────────────────────────────────────────────

func TestHandleHealth_GET_ReturnsOK(t *testing.T) {
	srv := newTestHTTPServer()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	srv.HandleHealth(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("ожидался 200, получен %d", w.Code)
	}

	var resp map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("невалидный JSON: %v", err)
	}
	if resp["status"] != "ok" {
		t.Errorf("ожидался status=ok, получено %q", resp["status"])
	}
}

func TestHandleHealth_POST_MethodNotAllowed(t *testing.T) {
	srv := newTestHTTPServer()
	req := httptest.NewRequest(http.MethodPost, "/health", nil)
	w := httptest.NewRecorder()
	srv.HandleHealth(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("ожидался 405, получен %d", w.Code)
	}
}

func TestHandleHealth_ContentTypeJSON(t *testing.T) {
	srv := newTestHTTPServer()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	srv.HandleHealth(w, req)

	ct := w.Header().Get("Content-Type")
	if !strings.Contains(ct, "application/json") {
		t.Errorf("ожидался Content-Type application/json, получен %q", ct)
	}
}
