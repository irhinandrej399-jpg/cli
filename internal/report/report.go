package report

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"testovoe/internal/rules"
)

// Format формат вывода
type Format string

const (
	FormatText Format = "text"
	FormatJSON Format = "json"
)

// FileResult результат проверки одного файла
type FileResult struct {
	File   string        `json:"file,omitempty"`
	Warn   string        `json:"warn,omitempty"`
	Issues []rules.Issue `json:"issues"`
}

// Print выводит результаты в заданном формате
func Print(w io.Writer, results []FileResult, format Format) {
	switch format {
	case FormatJSON:
		printJSON(w, results)
	default:
		printText(w, results)
	}
}

func printText(w io.Writer, results []FileResult) {
	total := 0
	for _, r := range results {
		if r.File != "" {
			fmt.Fprintf(w, "\n📄 Файл: %s\n", r.File)
			fmt.Fprintln(w, strings.Repeat("─", 60))
		}
		if r.Warn != "" {
			fmt.Fprintf(w, "⚠ %s\n", r.Warn)
		}
		if len(r.Issues) == 0 {
			fmt.Fprintln(w, "✅ Проблем не найдено.")
			continue
		}
		for i, issue := range r.Issues {
			icon := severityIcon(issue.Severity)
			fmt.Fprintf(w, "\n%d. %s %s\n", i+1, icon, issue)
		}
		total += len(r.Issues)
	}
	if total > 0 {
		counts := map[rules.Severity]int{
			rules.SeverityHigh:   0,
			rules.SeverityMedium: 0,
			rules.SeverityLow:    0,
		}
		for _, r := range results {
			for _, issue := range r.Issues {
				counts[issue.Severity]++
			}
		}
		fmt.Fprintf(w, "\n%s\n", strings.Repeat("═", 60))
		fmt.Fprintf(w, "┌─────────────────────────────────────┐\n")
		fmt.Fprintf(w, "│  Всего найдено проблем: %3d          │\n", total)
		fmt.Fprintf(w, "│  🔴 HIGH:   %3d                      │\n", counts[rules.SeverityHigh])
		fmt.Fprintf(w, "│  🟡 MEDIUM: %3d                      │\n", counts[rules.SeverityMedium])
		fmt.Fprintf(w, "│  🔵 LOW:    %3d                      │\n", counts[rules.SeverityLow])
		fmt.Fprintf(w, "└─────────────────────────────────────┘\n")
	}
}

func printJSON(w io.Writer, results []FileResult) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(results)
}

func severityIcon(s rules.Severity) string {
	switch s {
	case rules.SeverityHigh:
		return "🔴"
	case rules.SeverityMedium:
		return "🟡"
	case rules.SeverityLow:
		return "🔵"
	default:
		return "⚪"
	}
}
