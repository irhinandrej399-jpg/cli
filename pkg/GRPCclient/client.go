package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	pb "testovoe/pkg/proto"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func main() {
	// ── флаги ────────────────────────────────────────────────────────────────
	addr := flag.String("addr", "localhost:50051", "адрес gRPC сервера")
	file := flag.String("file", "", "путь к файлу конфигурации")
	stdin := flag.Bool("stdin", false, "читать конфиг из stdin")
	output := flag.String("output", "text", "формат вывода: text или json")
	timeout := flag.Duration("timeout", 10*time.Second, "таймаут запроса")
	flag.Parse()

	// ── читаем конфиг ────────────────────────────────────────────────────────
	content, filename, err := readContent(*file, *stdin)
	if err != nil {
		fatalf("ошибка чтения: %v", err)
	}

	// ── подключаемся к серверу ───────────────────────────────────────────────
	conn, err := grpc.NewClient(
		*addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		fatalf("не удалось подключиться к %s: %v", *addr, err)
	}
	defer conn.Close()

	client := pb.NewConfigAuditClient(conn)

	// ── отправляем запрос ────────────────────────────────────────────────────
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	resp, err := client.Audit(ctx, &pb.AuditRequest{
		Content:  content,
		Filename: filename,
	})
	if err != nil {
		fatalf("ошибка запроса: %v", err)
	}

	// ── выводим результат ────────────────────────────────────────────────────
	switch *output {
	case "json":
		printJSON(resp)
	default:
		printText(resp, filename)
	}

	// выходим с кодом 1 если есть проблемы
	if resp.TotalIssues > 0 {
		os.Exit(1)
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// Чтение контента
// ─────────────────────────────────────────────────────────────────────────────

func readContent(file string, fromStdin bool) (content, filename string, err error) {
	var data []byte

	switch {
	case fromStdin:
		data, err = io.ReadAll(os.Stdin)
		if err != nil {
			return "", "", fmt.Errorf("ошибка чтения stdin: %w", err)
		}
		filename = "<stdin>"

	case file != "":
		data, err = os.ReadFile(file)
		if err != nil {
			return "", "", fmt.Errorf("не удалось прочитать файл %q: %w", file, err)
		}
		filename = file

	default:
		return "", "", fmt.Errorf(
			"укажите --file или --stdin\n\nПримеры:\n  grpc-client --file config.yaml\n  grpc-client --stdin < config.json",
		)
	}

	return string(data), filename, nil
}

// ─────────────────────────────────────────────────────────────────────────────
// Форматы вывода
// ─────────────────────────────────────────────────────────────────────────────

func printText(resp *pb.AuditResponse, filename string) {
	fmt.Printf("\n📄 Файл: %s\n", filename)
	fmt.Println("────────────────────────────────────────────────────────────")

	if resp.TotalIssues == 0 {
		fmt.Println("✅ Проблем не найдено.")
		return
	}

	for i, issue := range resp.Issues {
		icon := severityIcon(issue.Severity)
		fmt.Printf("\n%d. %s %s: %s\n", i+1, icon, issue.Severity, issue.Title)
		fmt.Printf("   Описание:     %s\n", issue.Description)
		fmt.Printf("   Рекомендация: %s\n", issue.Recommendation)
		if issue.Path != "" {
			fmt.Printf("   Путь:         %s\n", issue.Path)
		}
	}

	// итоговая статистика
	counts := map[string]int{}
	for _, issue := range resp.Issues {
		counts[issue.Severity]++
	}

	fmt.Printf("\n┌─────────────────────────────────────┐\n")
	fmt.Printf("│  Итого:  %3d проблем(ы)             │\n", resp.TotalIssues)
	fmt.Printf("│  🔴 HIGH:   %3d                      │\n", counts["HIGH"])
	fmt.Printf("│  🟡 MEDIUM: %3d                      │\n", counts["MEDIUM"])
	fmt.Printf("│  🔵 LOW:    %3d                      │\n", counts["LOW"])
	fmt.Printf("└─────────────────────────────────────┘\n")
}

func printJSON(resp *pb.AuditResponse) {
	type issueJSON struct {
		RuleID         string `json:"rule_id"`
		Severity       string `json:"severity"`
		Title          string `json:"title"`
		Description    string `json:"description"`
		Recommendation string `json:"recommendation"`
		Path           string `json:"path,omitempty"`
	}

	type responseJSON struct {
		TotalIssues int32       `json:"total_issues"`
		Issues      []issueJSON `json:"issues"`
	}

	issues := make([]issueJSON, 0, len(resp.Issues))
	for _, i := range resp.Issues {
		issues = append(issues, issueJSON{
			RuleID:         i.RuleId,
			Severity:       i.Severity,
			Title:          i.Title,
			Description:    i.Description,
			Recommendation: i.Recommendation,
			Path:           i.Path,
		})
	}

	out := responseJSON{
		TotalIssues: resp.TotalIssues,
		Issues:      issues,
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		fatalf("ошибка сериализации: %v", err)
	}
}

func severityIcon(s string) string {
	switch s {
	case "HIGH":
		return "🔴"
	case "MEDIUM":
		return "🟡"
	case "LOW":
		return "🔵"
	default:
		return "⚪"
	}
}

func fatalf(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, "❌ "+format+"\n", args...)
	os.Exit(1)
}
