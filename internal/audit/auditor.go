package auditor

import (
	"testovoe/internal/parser"
	"testovoe/internal/report"
	"testovoe/internal/rules"
)

// Auditor выполняет аудит конфигураций
type Auditor struct {
	registry *rules.Registry
}

// NewAuditor создаёт новый аудитор с реестром правил по умолчанию
func NewAuditor() *Auditor {
	return &Auditor{registry: rules.NewRegistry()}
}

// AuditBytes проверяет конфигурацию из байтового среза
func (a *Auditor) AuditBytes(data []byte) ([]rules.Issue, error) {
	config, err := parser.Parse(data, "")
	if err != nil {
		return nil, err
	}
	return a.registry.Run(config), nil
}

// AuditFile проверяет конфигурацию из файла
func (a *Auditor) AuditFile(path string) (report.FileResult, error) {
	config, err := parser.ParseFile(path)
	if err != nil {
		return report.FileResult{}, err
	}
	issues := a.registry.Run(config)
	warn := parser.CheckFilePermissions(path)
	return report.FileResult{File: path, Issues: issues, Warn: warn}, nil
}

// AuditDir рекурсивно проверяет все конфиги в директории
func (a *Auditor) AuditDir(root string) ([]report.FileResult, error) {
	entries, err := parser.WalkDir(root)
	if err != nil {
		return nil, err
	}

	var results []report.FileResult
	for _, entry := range entries {
		issues := a.registry.Run(entry.Data)
		result := report.FileResult{
			File:   entry.Path,
			Warn:   entry.Warn,
			Issues: issues,
		}
		results = append(results, result)
	}
	return results, nil
}
