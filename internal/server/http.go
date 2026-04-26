package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	audit "testovoe/internal/audit"
	"testovoe/internal/rules"
	"testovoe/pkg/logger"
)

// responseWriter — обёртка над http.ResponseWriter для перехвата статус-кода
// нужна middleware чтобы знать какой код был записан хендлером
type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func newResponseWriter(w http.ResponseWriter) *responseWriter {
	return &responseWriter{
		ResponseWriter: w,
		statusCode:     http.StatusOK,
	}
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

// Middleware
// loggingMiddleware логирует каждый входящий запрос и его результат.
func loggingMiddleware(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		log.Info("request started",
			"method", r.Method,
			"path", r.URL.Path,
			"remote", r.RemoteAddr,
		)

		wrapped := newResponseWriter(w)

		next.ServeHTTP(wrapped, r)

		log.Info("request completed",
			"method", r.Method,
			"path", r.URL.Path,
			"status", wrapped.statusCode,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

// HTTPServer
type HTTPServer struct {
	auditor *audit.Auditor
	addr    string
	log     *slog.Logger
}

func NewHTTPServer(addr string, auditor *audit.Auditor) *HTTPServer {
	return &HTTPServer{
		auditor: auditor,
		addr:    addr,
		log:     logger.New(slog.LevelInfo),
	}
}

// Run запускает HTTP сервер с graceful shutdown
func (s *HTTPServer) Run() error {
	mux := http.NewServeMux()
	mux.HandleFunc("/audit", s.HandleAudit)
	mux.HandleFunc("/health", s.HandleHealth)

	handler := loggingMiddleware(s.log, mux)

	httpServer := &http.Server{
		Addr:    s.addr,
		Handler: handler,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	go func() {
		s.log.Info("HTTP-server started", "addr", s.addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			s.log.Error("server error", "err", err)
		}
	}()

	<-stop
	s.log.Info("shutdown signal received")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := httpServer.Shutdown(ctx); err != nil {
		s.log.Error("graceful shutdown failed", "err", err)
		return err
	}

	s.log.Info("HTTP-server stopped gracefully")
	return nil
}

// /audit

// HandleAudit принимает конфиг (YAML или JSON) и возвращает список проблем.
//
// POST /audit
// Body: содержимое конфигурационного файла
// Response 200: {"total_issues": N, "issues": [...]}
// Response 400: пустое тело или ошибка чтения
// Response 405: неверный метод
// Response 422: не удалось распарсить конфиг
func (s *HTTPServer) HandleAudit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, "use POST method", http.StatusMethodNotAllowed)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 10<<20)) // лимит 10 MB
	if err != nil {
		writeJSONError(w, "read error: "+err.Error(), http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	if len(body) == 0 {
		writeJSONError(w, "empty body", http.StatusBadRequest)
		return
	}

	issues, err := s.auditor.AuditBytes(body)
	if err != nil {
		writeJSONError(w, "parse error: "+err.Error(), http.StatusUnprocessableEntity)
		return
	}

	resp := struct {
		TotalIssues int           `json:"total_issues"`
		Issues      []rules.Issue `json:"issues"`
	}{
		TotalIssues: len(issues),
		Issues:      issues,
	}

	if resp.Issues == nil {
		resp.Issues = []rules.Issue{}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(resp); err != nil {
		s.log.Error("failed to encode response", "err", err)
	}
}

// /health
// HandleHealth проверяет работоспособность сервера.
//
// GET /health
// Response 200: {"status": "ok"}
// Response 405: неверный метод
func (s *HTTPServer) HandleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, "use GET method", http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]string{"status": "ok"}); err != nil {
		s.log.Error("health encode failed", "err", err)
	}
}

// helpers
func writeJSONError(w http.ResponseWriter, msg string, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
