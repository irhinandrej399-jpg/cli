package main

import (
	"fmt"
	"io"
	"os"

	audit "testovoe/internal/audit"
	"testovoe/internal/report"
	"testovoe/internal/server"

	"github.com/spf13/cobra"
)

func main() {
	if err := newRootCmd().Execute(); err != nil {
		os.Exit(1)
	}
}

// Root команда
func newRootCmd() *cobra.Command {
	var (
		silent    bool
		fromStdin bool
		recursive bool
		outputFmt string
	)

	cmd := &cobra.Command{
		Use:   "configaudit [flags] [file-or-directory]",
		Short: "Аудит безопасности конфигурационных файлов",
		Long: `configaudit — утилита для анализа конфигурационных файлов веб-приложений
и выявления потенциально опасных настроек.

Поддерживаемые форматы: YAML, JSON

Правила проверки:
  • DEBUG_MODE      — логирование в debug-режиме
  • PLAIN_PASSWORD  — пароль/секрет в открытом виде
  • BIND_ALL        — прослушивание на 0.0.0.0
  • TLS_DISABLED    — отключённый TLS/SSL или проверка сертификата
  • WEAK_ALGORITHM  — устаревший/небезопасный алгоритм (MD5, SHA1, DES...)
  • FILE_PERMISSIONS — слишком широкие права доступа

Примеры:
  configaudit config.yaml
  configaudit --stdin < config.json
  configaudit -r ./configs/
  configaudit --output json config.yaml`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAudit(args, fromStdin, silent, recursive, report.Format(outputFmt))
		},
	}

	flags := cmd.Flags()
	flags.BoolVarP(&silent, "silent", "s", false, "не завершать с ошибкой при наличии проблем")
	flags.BoolVar(&fromStdin, "stdin", false, "читать конфигурацию из стандартного потока ввода")
	flags.BoolVarP(&recursive, "recursive", "r", false, "рекурсивно анализировать директорию")
	flags.StringVarP(&outputFmt, "output", "o", "text", "формат вывода: text или json")

	// Подкоманды
	cmd.AddCommand(newServeHTTPCmd())
	cmd.AddCommand(newServeGRPCCmd())

	return cmd
}

// Логика аудита

func runAudit(args []string, fromStdin, silent, recursive bool, outputFmt report.Format) error {
	auditor := audit.NewAuditor()
	var results []report.FileResult
	hasIssues := false

	switch {
	case fromStdin:
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			return fmt.Errorf("ошибка чтения stdin: %w", err)
		}
		issues, err := auditor.AuditBytes(data)
		if err != nil {
			return fmt.Errorf("ошибка парсинга конфигурации: %w", err)
		}
		results = []report.FileResult{{File: "<stdin>", Issues: issues}}

	case recursive && len(args) == 1:
		var err error
		results, err = auditor.AuditDir(args[0])
		if err != nil {
			return fmt.Errorf("ошибка обхода директории: %w", err)
		}

	case len(args) == 1:
		info, err := os.Stat(args[0])
		if err != nil {
			return fmt.Errorf("не удалось получить информацию о файле: %w", err)
		}
		if info.IsDir() {
			return fmt.Errorf("'%s' является директорией, используйте флаг -r для рекурсивного анализа:\n  configaudit -r %s", args[0], args[0])
		}
		res, err := auditor.AuditFile(args[0])
		if err != nil {
			return fmt.Errorf("ошибка аудита файла: %w", err)
		}
		results = []report.FileResult{res}

	default:
		return fmt.Errorf("укажите путь к файлу или флаг --stdin\n\nИспользование:\n  configaudit [flags] <file>\n  configaudit --stdin < file\n  configaudit -r <directory>")
	}

	for _, r := range results {
		if len(r.Issues) > 0 {
			hasIssues = true
			break
		}
	}

	report.Print(os.Stdout, results, outputFmt)

	if hasIssues && !silent {
		os.Exit(1)
	}
	return nil
}

// Подкоманда: serve-http
func newServeHTTPCmd() *cobra.Command {
	var addr string

	cmd := &cobra.Command{
		Use:   "serve-http",
		Short: "Запустить HTTP REST-сервер",
		RunE: func(cmd *cobra.Command, args []string) error {

			aud := audit.NewAuditor()

			srv := server.NewHTTPServer(addr, aud)
			return srv.Run()
		},
	}

	cmd.Flags().StringVar(&addr, "addr", ":8080", "адрес для прослушивания")
	return cmd
}

// Подкоманда: serve-grpc
func newServeGRPCCmd() *cobra.Command {
	var addr string

	cmd := &cobra.Command{
		Use:   "serve-grpc",
		Short: "Запустить gRPC сервер",
		RunE: func(cmd *cobra.Command, args []string) error {
			return server.RunGRPC(addr)
		},
	}

	cmd.Flags().StringVar(&addr, "addr", ":50051", "адрес gRPC сервера")
	return cmd
}
