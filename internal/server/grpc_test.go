package server_test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"testing"

	audit "testovoe/internal/audit"
	"testovoe/internal/server"
	pb "testovoe/pkg/proto"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

// ────────────────────────────────────────────────────────────────────────────
// helpers — поднимаем настоящий gRPC сервер на случайном порту
// ────────────────────────────────────────────────────────────────────────────

func startGRPCServer(t *testing.T) pb.ConfigAuditClient {
	t.Helper()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("не удалось запустить listener: %v", err)
	}

	s := grpc.NewServer()

	// ← используем io.Discard вместо nil — логи просто выбрасываются
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	grpcSrv := server.NewGRPCServer(log, audit.NewAuditor())
	pb.RegisterConfigAuditServer(s, grpcSrv)

	go func() {
		_ = s.Serve(lis)
	}()

	t.Cleanup(func() {
		s.GracefulStop()
	})

	conn, err := grpc.NewClient(
		lis.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("не удалось подключиться: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	return pb.NewConfigAuditClient(conn)
}

// ────────────────────────────────────────────────────────────────────────────
// Audit — корректные запросы
// ────────────────────────────────────────────────────────────────────────────

func TestGRPC_Audit_JSON_FindsIssues(t *testing.T) {
	client := startGRPCServer(t)

	resp, err := client.Audit(context.Background(), &pb.AuditRequest{
		Content: `{"log": {"level": "debug"}, "database": {"password": "secret123"}}`,
	})
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if resp.TotalIssues == 0 {
		t.Error("ожидались проблемы в конфиге с debug и паролем")
	}
}

func TestGRPC_Audit_YAML_FindsIssues(t *testing.T) {
	client := startGRPCServer(t)

	resp, err := client.Audit(context.Background(), &pb.AuditRequest{
		Content: "log:\n  level: debug\nserver:\n  host: 0.0.0.0\n",
	})
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if resp.TotalIssues == 0 {
		t.Error("ожидались проблемы в YAML конфиге")
	}
}

func TestGRPC_Audit_CleanConfig_ZeroIssues(t *testing.T) {
	client := startGRPCServer(t)

	resp, err := client.Audit(context.Background(), &pb.AuditRequest{
		Content: `{"log": {"level": "info"}, "server": {"host": "127.0.0.1"}}`,
	})
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if resp.TotalIssues != 0 {
		t.Errorf("чистый конфиг не должен давать проблем, найдено %d", resp.TotalIssues)
	}
}

// ────────────────────────────────────────────────────────────────────────────
// Audit — формат ответа
// ────────────────────────────────────────────────────────────────────────────

func TestGRPC_Audit_TotalIssues_MatchesIssuesLen(t *testing.T) {
	client := startGRPCServer(t)

	resp, err := client.Audit(context.Background(), &pb.AuditRequest{
		Content: `{"log": {"level": "debug"}, "database": {"password": "secret"}}`,
	})
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if int(resp.TotalIssues) != len(resp.Issues) {
		t.Errorf("total_issues=%d не совпадает с len(issues)=%d", resp.TotalIssues, len(resp.Issues))
	}
}

func TestGRPC_Audit_Issue_HasRequiredFields(t *testing.T) {
	client := startGRPCServer(t)

	resp, err := client.Audit(context.Background(), &pb.AuditRequest{
		Content: `{"log": {"level": "debug"}}`,
	})
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if len(resp.Issues) == 0 {
		t.Fatal("ожидалась хотя бы одна проблема")
	}

	issue := resp.Issues[0]
	if issue.RuleId == "" {
		t.Error("rule_id не должен быть пустым")
	}
	if issue.Severity == "" {
		t.Error("severity не должен быть пустым")
	}
	if issue.Title == "" {
		t.Error("title не должен быть пустым")
	}
	if issue.Description == "" {
		t.Error("description не должен быть пустым")
	}
	if issue.Recommendation == "" {
		t.Error("recommendation не должен быть пустым")
	}
}

func TestGRPC_Audit_Issue_SeverityValues(t *testing.T) {
	client := startGRPCServer(t)

	resp, err := client.Audit(context.Background(), &pb.AuditRequest{
		Content: `{
			"log": {"level": "debug"},
			"server": {"host": "0.0.0.0"},
			"database": {"password": "secret"}
		}`,
	})
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}

	validSeverities := map[string]bool{"LOW": true, "MEDIUM": true, "HIGH": true}
	for _, issue := range resp.Issues {
		if !validSeverities[issue.Severity] {
			t.Errorf("недопустимый severity %q для правила %s", issue.Severity, issue.RuleId)
		}
	}
}

func TestGRPC_Audit_DebugMode_RuleID(t *testing.T) {
	client := startGRPCServer(t)

	resp, err := client.Audit(context.Background(), &pb.AuditRequest{
		Content: `{"log": {"level": "debug"}}`,
	})
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}

	found := false
	for _, issue := range resp.Issues {
		if issue.RuleId == "DEBUG_MODE" {
			found = true
			break
		}
	}
	if !found {
		t.Error("ожидалась проблема с rule_id=DEBUG_MODE")
	}
}

func TestGRPC_Audit_WeakAlgo_RuleID(t *testing.T) {
	client := startGRPCServer(t)

	resp, err := client.Audit(context.Background(), &pb.AuditRequest{
		Content: "storage:\n  digest-algorithm: MD5\n",
	})
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}

	found := false
	for _, issue := range resp.Issues {
		if issue.RuleId == "WEAK_ALGORITHM" {
			found = true
			break
		}
	}
	if !found {
		t.Error("ожидалась проблема с rule_id=WEAK_ALGORITHM")
	}
}

// ────────────────────────────────────────────────────────────────────────────
// Audit — невалидный ввод
// ────────────────────────────────────────────────────────────────────────────

func TestGRPC_Audit_InvalidJSON_ReturnsError(t *testing.T) {
	client := startGRPCServer(t)

	_, err := client.Audit(context.Background(), &pb.AuditRequest{
		Content: `{broken json`,
	})
	if err == nil {
		t.Error("ожидалась ошибка для невалидного JSON")
	}
}

func TestGRPC_Audit_InvalidJSON_StatusCode(t *testing.T) {
	client := startGRPCServer(t)

	_, err := client.Audit(context.Background(), &pb.AuditRequest{
		Content: `{broken`,
	})

	st, ok := status.FromError(err)
	if !ok {
		t.Fatalf("ожидалась gRPC ошибка, получено: %v", err)
	}
	// Ожидаем Unknown или Internal — парсер вернул ошибку
	if st.Code() == codes.OK {
		t.Error("ожидался ненулевой код ошибки")
	}
}

func TestGRPC_Audit_EmptyContent_NoError(t *testing.T) {
	client := startGRPCServer(t)

	// Пустой контент — валидный пустой YAML, не ошибка
	resp, err := client.Audit(context.Background(), &pb.AuditRequest{
		Content: "",
	})
	if err != nil {
		t.Fatalf("пустой контент не должен давать ошибку: %v", err)
	}
	if resp.TotalIssues != 0 {
		t.Errorf("пустой конфиг не должен давать проблем, найдено %d", resp.TotalIssues)
	}
}

func TestGRPC_Audit_WithFilename_NoError(t *testing.T) {
	client := startGRPCServer(t)

	resp, err := client.Audit(context.Background(), &pb.AuditRequest{
		Content:  `{"log": {"level": "debug"}}`,
		Filename: "test-config.yaml",
	})
	if err != nil {
		t.Fatalf("неожиданная ошибка: %v", err)
	}
	if resp.TotalIssues == 0 {
		t.Error("ожидались проблемы")
	}
}

// ────────────────────────────────────────────────────────────────────────────
// Множественные вызовы
// ────────────────────────────────────────────────────────────────────────────

func TestGRPC_Audit_MultipleRequests(t *testing.T) {
	client := startGRPCServer(t)

	requests := []struct {
		name       string
		content    string
		wantIssues bool
	}{
		{"debug config", `{"log": {"level": "debug"}}`, true},
		{"clean config", `{"log": {"level": "info"}}`, false},
		{"password config", `{"db": {"password": "secret"}}`, true},
	}

	for _, tc := range requests {
		t.Run(tc.name, func(t *testing.T) {
			resp, err := client.Audit(context.Background(), &pb.AuditRequest{
				Content: tc.content,
			})
			if err != nil {
				t.Fatalf("неожиданная ошибка: %v", err)
			}
			hasIssues := resp.TotalIssues > 0
			if hasIssues != tc.wantIssues {
				t.Errorf("ожидалось hasIssues=%v, получено total_issues=%d", tc.wantIssues, resp.TotalIssues)
			}
		})
	}
}
