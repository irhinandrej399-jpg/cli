package parser

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Format описывает формат конфигурационного файла
type Format string

const (
	FormatYAML    Format = "yaml"
	FormatJSON    Format = "json"
	FormatUnknown Format = "unknown"
)

// Parse разбирает содержимое конфига в формате YAML или JSON.
func Parse(data []byte, format Format) (map[string]interface{}, error) {
	if format == FormatUnknown || format == "" {
		format = detect(data)
	}
	switch format {
	case FormatJSON:
		return parseJSON(data)
	case FormatYAML:
		return parseYAML(data)
	default:
		return nil, fmt.Errorf("неподдерживаемый формат конфигурации: %q", format)
	}
}

// ParseFile читает файл с диска и разбирает его.
func ParseFile(path string) (map[string]interface{}, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("не удалось прочитать файл %q: %w", path, err)
	}
	format := formatFromExt(filepath.Ext(path))
	return Parse(data, format)
}

// formatFromExt определяет формат по расширению файла
func formatFromExt(ext string) Format {
	switch strings.ToLower(ext) {
	case ".json":
		return FormatJSON
	case ".yaml", ".yml":
		return FormatYAML
	default:
		return FormatUnknown
	}
}

// detect пытается определить формат по содержимому
func detect(data []byte) Format {
	trimmed := strings.TrimSpace(string(data))
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		return FormatJSON
	}
	return FormatYAML
}

func parseJSON(data []byte) (map[string]interface{}, error) {
	var result map[string]interface{}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("ошибка парсинга JSON: %w", err)
	}
	return result, nil
}

func parseYAML(data []byte) (map[string]interface{}, error) {
	var result map[string]interface{}
	if err := yaml.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("ошибка парсинга YAML: %w", err)
	}
	if result == nil {
		return make(map[string]interface{}), nil
	}
	// yaml.v3 может вернуть map[interface{}]interface{} во вложенных структурах
	return normalizeYAML(result), nil
}

// normalizeYAML рекурсивно приводит ключи к string
func normalizeYAML(m map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{})
	for k, val := range m {
		switch inner := val.(type) {
		case map[string]interface{}:
			result[k] = normalizeYAML(inner)
		default:
			result[k] = val
		}
	}
	return result
}
