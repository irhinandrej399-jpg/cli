package rules

import (
	"fmt"
	"regexp"
	"strings"
)

// 1. Debug mode
type DebugModeRule struct{}

func (r *DebugModeRule) ID() string { return "DEBUG_MODE" }

func (r *DebugModeRule) Check(config map[string]interface{}) []Issue {
	var issues []Issue
	walkFlat(config, func(key, val string) {
		keyLower := strings.ToLower(key)
		if containsAny(keyLower, "debug", "log.level", "logging.level", "log_level") {
			if val == "true" || val == "debug" || val == "verbose" || val == "trace" {
				issues = append(issues, Issue{
					RuleID:         r.ID(),
					Severity:       SeverityLow,
					Title:          "Логирование в debug-режиме",
					Description:    fmt.Sprintf("Параметр %q = %q включает подробное логирование", key, val),
					Recommendation: "Поменяйте режим на более избирательный (info+). Debug-уровень раскрывает внутренние детали приложения.",
					Path:           key,
				})
			}
		}
	})
	return issues
}

// 2. Plain-text password

// passwordKeyPattern — ключи, которые могут содержать секреты
var passwordKeyPattern = regexp.MustCompile(`(?i)(password|passwd|secret|api[_-]?key|token|credential)`)

// authSecretPattern — отдельно для ключей с "auth", но только если сам ключ
// заканчивается на что-то секретное (auth_token, auth_secret, auth_password),
// а не просто является частью слова (auth.algorithm, auth.type и т.д.)
var authSecretPattern = regexp.MustCompile(`(?i)(auth[_.-](token|secret|password|passwd|key|credential))`)

// nonSecretSuffixes — суффиксы, которые точно не являются секретами
var nonSecretSuffixes = regexp.MustCompile(`(?i)(algorithm|algo|type|method|scheme|mode|level|format|provider|backend|driver)$`)

type PlainPasswordRule struct{}

func (r *PlainPasswordRule) ID() string { return "PLAIN_PASSWORD" }

func (r *PlainPasswordRule) Check(config map[string]interface{}) []Issue {
	var issues []Issue
	walkFlat(config, func(key, val string) {
		// Получаем последний сегмент ключа (после последней точки)
		segment := key
		if idx := strings.LastIndex(key, "."); idx >= 0 {
			segment = key[idx+1:]
		}

		if nonSecretSuffixes.MatchString(segment) {
			return
		}

		matched := passwordKeyPattern.MatchString(segment) || authSecretPattern.MatchString(key)
		if !matched {
			return
		}

		if val == "" || val == "null" || strings.HasPrefix(val, "${") ||
			strings.HasPrefix(val, "env:") || strings.HasPrefix(val, "vault:") ||
			val == "***" || val == "<secret>" {
			return
		}
		issues = append(issues, Issue{
			RuleID:         r.ID(),
			Severity:       SeverityHigh,
			Title:          "Пароль / секрет в открытом виде",
			Description:    fmt.Sprintf("Ключ %q содержит потенциально секретное значение в открытом тексте", key),
			Recommendation: "Используйте переменные окружения, Vault, AWS Secrets Manager или иное хранилище секретов вместо хранения в конфиге.",
			Path:           key,
		})
	})
	return issues
}

// 3. Bind 0.0.0.0
type BindAllRule struct{}

func (r *BindAllRule) ID() string { return "BIND_ALL" }

func (r *BindAllRule) Check(config map[string]interface{}) []Issue {
	var issues []Issue
	walkFlat(config, func(key, val string) {
		if containsAny(val, "0.0.0.0") {
			keyLower := strings.ToLower(key)
			if containsAny(keyLower, "host", "addr", "bind", "listen", "address") {
				issues = append(issues, Issue{
					RuleID:         r.ID(),
					Severity:       SeverityMedium,
					Title:          "Прослушивание на всех интерфейсах (0.0.0.0)",
					Description:    fmt.Sprintf("Параметр %q = %q открывает сервис на всех сетевых интерфейсах", key, val),
					Recommendation: "Ограничьте привязку конкретным IP-адресом (например, 127.0.0.1) или используйте firewall/ingress для ограничения доступа.",
					Path:           key,
				})
			}
		}
	})
	return issues
}

// 4. TLS disabled
type TLSDisabledRule struct{}

func (r *TLSDisabledRule) ID() string { return "TLS_DISABLED" }

func (r *TLSDisabledRule) Check(config map[string]interface{}) []Issue {
	var issues []Issue
	walkFlat(config, func(key, val string) {
		keyLower := strings.ToLower(key)

		isFalsy := val == "false" || val == "0" || val == "no" || val == "disabled"
		isTruthy := val == "true" || val == "1" || val == "yes"

		lastSegment := keyLower
		parentPath := ""
		if idx := strings.LastIndex(keyLower, "."); idx >= 0 {
			lastSegment = keyLower[idx+1:]
			parentPath = keyLower[:idx]
		}

		isTLSEnabledKey := (keyLower == "tls" || keyLower == "ssl") ||
			containsAny(keyLower, "tls_enabled", "tls-enabled", "ssl_enabled", "ssl-enabled",
				"tls_active", "ssl_active", "use_tls", "use_ssl", "enable_tls", "enable_ssl") ||
			(containsAny(lastSegment, "enabled", "active", "enable") &&
				containsAny(parentPath, "tls", "ssl"))
		if isTLSEnabledKey && isFalsy {
			issues = append(issues, Issue{
				RuleID:         r.ID(),
				Severity:       SeverityHigh,
				Title:          "TLS/SSL отключён",
				Description:    fmt.Sprintf("Параметр %q = %q отключает шифрование транспортного уровня", key, val),
				Recommendation: "Включите TLS и настройте проверку сертификата. Никогда не используйте InsecureSkipVerify в production.",
				Path:           key,
			})
		}

		isTLSVerifyKey := containsAny(keyLower, "tls_verify", "tls-verify", "ssl_verify", "ssl-verify",
			"tls_check", "ssl_check", "verify_ssl", "verify_tls", "cert_verify")
		if isTLSVerifyKey && isFalsy {
			issues = append(issues, Issue{
				RuleID:         r.ID(),
				Severity:       SeverityHigh,
				Title:          "Проверка TLS-сертификата отключена",
				Description:    fmt.Sprintf("Параметр %q = %q отключает валидацию сертификата, делая соединение уязвимым к MITM", key, val),
				Recommendation: "Установите корректный CA-сертификат и включите проверку. InsecureSkipVerify допустим только в локальной разработке.",
				Path:           key,
			})
		}

		if containsAny(keyLower, "insecure", "skip_verify", "skip-verify", "noverify") && isTruthy {
			issues = append(issues, Issue{
				RuleID:         r.ID(),
				Severity:       SeverityHigh,
				Title:          "Проверка TLS-сертификата отключена",
				Description:    fmt.Sprintf("Параметр %q = %q отключает валидацию сертификата, делая соединение уязвимым к MITM", key, val),
				Recommendation: "Установите корректный CA-сертификат и включите проверку. InsecureSkipVerify допустим только в локальной разработке.",
				Path:           key,
			})
		}
	})
	return issues
}

// 5. Weak / deprecated algorithms
var weakAlgos = []string{
	"md5", "sha1", "sha-1", "des", "3des", "rc4", "rc2",
	"md4", "md2", "dsa", "rsa-1024", "rsa1024",
}

type WeakAlgorithmRule struct{}

func (r *WeakAlgorithmRule) ID() string { return "WEAK_ALGORITHM" }

func (r *WeakAlgorithmRule) Check(config map[string]interface{}) []Issue {
	var issues []Issue
	walkFlat(config, func(key, val string) {
		keyLower := strings.ToLower(key)
		if !containsAny(keyLower, "algorithm", "algo", "cipher", "hash", "digest", "encrypt", "sign") {
			return
		}
		for _, algo := range weakAlgos {
			if strings.EqualFold(val, algo) || strings.Contains(strings.ToLower(val), algo) {
				issues = append(issues, Issue{
					RuleID:         r.ID(),
					Severity:       SeverityHigh,
					Title:          fmt.Sprintf("Использование небезопасного алгоритма: %s", strings.ToUpper(val)),
					Description:    fmt.Sprintf("Параметр %q использует криптографически слабый алгоритм %q", key, val),
					Recommendation: "Замените на современный алгоритм: SHA-256/SHA-3 для хеширования, AES-256-GCM для шифрования, RSA-2048+ / Ed25519 для подписи.",
					Path:           key,
				})
				break
			}
		}
	})
	return issues
}

// 6. File permissions (если конфиг содержит режим доступа)
type FilePermissionsRule struct{}

func (r *FilePermissionsRule) ID() string { return "FILE_PERMISSIONS" }

var permissionPattern = regexp.MustCompile(`^0?([0-7]{3,4})$`)

func (r *FilePermissionsRule) Check(config map[string]interface{}) []Issue {
	var issues []Issue
	walkFlat(config, func(key, val string) {
		keyLower := strings.ToLower(key)
		if !containsAny(keyLower, "permission", "chmod", "filemode", "mode", "umask") {
			return
		}
		m := permissionPattern.FindStringSubmatch(val)
		if m == nil {
			return
		}
		octal := m[1]
		if len(octal) >= 3 {
			others := octal[len(octal)-1]
			if others >= '6' {
				issues = append(issues, Issue{
					RuleID:         r.ID(),
					Severity:       SeverityMedium,
					Title:          "Слишком широкие права доступа к файлу",
					Description:    fmt.Sprintf("Параметр %q = %q предоставляет права записи/выполнения всем пользователям системы", key, val),
					Recommendation: "Ограничьте доступ: 0600 для файлов с секретами, 0640 для конфигов сервиса, 0750 для директорий.",
					Path:           key,
				})
			}
		}
	})
	return issues
}
