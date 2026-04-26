package rules_test

import (
	"strings"
	"testing"

	"testovoe/internal/rules"
)

// ────────────────────────────────────────────────────────────────────────────
// Helpers
// ────────────────────────────────────────────────────────────────────────────

func cfg(pairs ...interface{}) map[string]interface{} {
	m := make(map[string]interface{})
	for i := 0; i+1 < len(pairs); i += 2 {
		m[pairs[i].(string)] = pairs[i+1]
	}
	return m
}

func nestedCfg(outer, inner, key string, val interface{}) map[string]interface{} {
	return map[string]interface{}{
		outer: map[string]interface{}{
			inner: map[string]interface{}{
				key: val,
			},
		},
	}
}

func assertIssueCount(t *testing.T, rule rules.Rule, config map[string]interface{}, want int) {
	t.Helper()
	got := rule.Check(config)
	if len(got) != want {
		t.Errorf("[%s] ожидалось %d проблем, получено %d:\n%s", rule.ID(), want, len(got), formatIssues(got))
	}
}

func assertSeverity(t *testing.T, rule rules.Rule, config map[string]interface{}, wantSev rules.Severity) {
	t.Helper()
	got := rule.Check(config)
	if len(got) == 0 {
		t.Errorf("[%s] ожидалась проблема с severity %s, но проблем не найдено", rule.ID(), wantSev)
		return
	}
	if got[0].Severity != wantSev {
		t.Errorf("[%s] ожидалась severity %s, получена %s", rule.ID(), wantSev, got[0].Severity)
	}
}

func assertRuleID(t *testing.T, rule rules.Rule, config map[string]interface{}, wantID string) {
	t.Helper()
	got := rule.Check(config)
	if len(got) == 0 {
		t.Errorf("проблем не найдено, ожидался rule_id %s", wantID)
		return
	}
	if got[0].RuleID != wantID {
		t.Errorf("ожидался rule_id %s, получен %s", wantID, got[0].RuleID)
	}
}

func assertPathContains(t *testing.T, rule rules.Rule, config map[string]interface{}, wantPath string) {
	t.Helper()
	got := rule.Check(config)
	if len(got) == 0 {
		t.Errorf("проблем не найдено, ожидался путь %q", wantPath)
		return
	}
	if got[0].Path != wantPath {
		t.Errorf("ожидался путь %q, получен %q", wantPath, got[0].Path)
	}
}

func formatIssues(issues []rules.Issue) string {
	var sb strings.Builder
	for _, i := range issues {
		sb.WriteString("  - " + string(i.Severity) + ": " + i.Title + " (path: " + i.Path + ")\n")
	}
	return sb.String()
}

// ────────────────────────────────────────────────────────────────────────────
// DebugModeRule
// ────────────────────────────────────────────────────────────────────────────

func TestDebugModeRule_Triggers(t *testing.T) {
	r := &rules.DebugModeRule{}
	cases := []struct{ name, key, val string }{
		{"log.level=debug", "log.level", "debug"},
		{"log.level=trace", "log.level", "trace"},
		{"log.level=verbose", "log.level", "verbose"},
		{"debug=true", "debug", "true"},
		{"log_level=debug", "log_level", "debug"},
		{"logging.level=debug", "logging.level", "debug"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertIssueCount(t, r, cfg(tc.key, tc.val), 1)
		})
	}
}

func TestDebugModeRule_NoTriggers(t *testing.T) {
	r := &rules.DebugModeRule{}
	cases := []struct{ name, key, val string }{
		{"info", "log.level", "info"},
		{"warn", "log.level", "warn"},
		{"error", "log.level", "error"},
		{"fatal", "log.level", "fatal"},
		{"debug=false", "debug", "false"},
		{"unrelated", "server.host", "localhost"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertIssueCount(t, r, cfg(tc.key, tc.val), 0)
		})
	}
}

func TestDebugModeRule_Severity(t *testing.T) {
	assertSeverity(t, &rules.DebugModeRule{}, cfg("log.level", "debug"), rules.SeverityLow)
}

func TestDebugModeRule_RuleID(t *testing.T) {
	assertRuleID(t, &rules.DebugModeRule{}, cfg("log.level", "debug"), "DEBUG_MODE")
}

func TestDebugModeRule_Path(t *testing.T) {
	assertPathContains(t, &rules.DebugModeRule{}, cfg("log.level", "debug"), "log.level")
}

func TestDebugModeRule_NestedConfig(t *testing.T) {
	config := map[string]interface{}{
		"log": map[string]interface{}{"level": "debug"},
	}
	assertIssueCount(t, &rules.DebugModeRule{}, config, 1)
}

// ────────────────────────────────────────────────────────────────────────────
// PlainPasswordRule
// ────────────────────────────────────────────────────────────────────────────

func TestPlainPasswordRule_Triggers(t *testing.T) {
	r := &rules.PlainPasswordRule{}
	cases := []struct{ name, key, val string }{
		{"password", "database.password", "secret123"},
		{"passwd", "db.passwd", "p@ssw0rd"},
		{"api_key", "api_key", "abc123xyz"},
		{"token", "auth.token", "mytoken"},
		{"secret", "app.secret", "mysecret"},
		{"jwt_secret", "auth.jwt_secret", "supersecret"},
		{"credential", "service.credential", "cred123"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertIssueCount(t, r, cfg(tc.key, tc.val), 1)
		})
	}
}

func TestPlainPasswordRule_SafeValues(t *testing.T) {
	r := &rules.PlainPasswordRule{}
	cases := []struct{ name, key, val string }{
		{"env var", "database.password", "${DB_PASSWORD}"},
		{"env: prefix", "database.password", "env:DB_PASSWORD"},
		{"vault prefix", "database.password", "vault:secret/db/password"},
		{"empty", "database.password", ""},
		{"null", "database.password", "null"},
		{"placeholder ***", "database.password", "***"},
		{"placeholder <secret>", "database.password", "<secret>"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertIssueCount(t, r, cfg(tc.key, tc.val), 0)
		})
	}
}

func TestPlainPasswordRule_NonSecretKeys(t *testing.T) {
	r := &rules.PlainPasswordRule{}
	cases := []struct{ name, key, val string }{
		{"auth.algorithm", "auth.algorithm", "RS256"},
		{"auth.type", "auth.type", "oauth2"},
		{"auth.method", "auth.method", "bearer"},
		{"auth.scheme", "auth.scheme", "jwt"},
		{"auth.mode", "auth.mode", "strict"},
		{"auth.provider", "auth.provider", "google"},
		{"auth.backend", "auth.backend", "ldap"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertIssueCount(t, r, cfg(tc.key, tc.val), 0)
		})
	}
}

func TestPlainPasswordRule_Severity(t *testing.T) {
	assertSeverity(t, &rules.PlainPasswordRule{}, cfg("database.password", "secret"), rules.SeverityHigh)
}

func TestPlainPasswordRule_RuleID(t *testing.T) {
	assertRuleID(t, &rules.PlainPasswordRule{}, cfg("database.password", "secret"), "PLAIN_PASSWORD")
}

func TestPlainPasswordRule_RecommendationNotEmpty(t *testing.T) {
	issues := (&rules.PlainPasswordRule{}).Check(cfg("database.password", "secret"))
	if len(issues) == 0 {
		t.Fatal("ожидалась хотя бы одна проблема")
	}
	if issues[0].Recommendation == "" {
		t.Error("рекомендация не должна быть пустой")
	}
}

// ────────────────────────────────────────────────────────────────────────────
// BindAllRule
// ────────────────────────────────────────────────────────────────────────────

func TestBindAllRule_Triggers(t *testing.T) {
	r := &rules.BindAllRule{}
	cases := []struct{ name, key, val string }{
		{"server.host", "server.host", "0.0.0.0"},
		{"bind_address", "bind_address", "0.0.0.0"},
		{"listen_addr with port", "listen_addr", "0.0.0.0:8080"},
		{"bind", "bind", "0.0.0.0"},
		{"address", "address", "0.0.0.0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertIssueCount(t, r, cfg(tc.key, tc.val), 1)
		})
	}
}

func TestBindAllRule_NoTriggers(t *testing.T) {
	r := &rules.BindAllRule{}
	cases := []struct{ name, key, val string }{
		{"localhost", "server.host", "127.0.0.1"},
		{"private 10.x", "server.host", "10.0.0.1"},
		{"private 192.x", "server.host", "192.168.1.1"},
		{"hostname", "server.host", "myapp.internal"},
		{"unrelated key with 0.0.0.0 value", "version", "0.0.0.0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertIssueCount(t, r, cfg(tc.key, tc.val), 0)
		})
	}
}

func TestBindAllRule_Severity(t *testing.T) {
	assertSeverity(t, &rules.BindAllRule{}, cfg("server.host", "0.0.0.0"), rules.SeverityMedium)
}

func TestBindAllRule_RuleID(t *testing.T) {
	assertRuleID(t, &rules.BindAllRule{}, cfg("server.host", "0.0.0.0"), "BIND_ALL")
}

// ────────────────────────────────────────────────────────────────────────────
// TLSDisabledRule
// ────────────────────────────────────────────────────────────────────────────

func TestTLSDisabledRule_TLSOffTriggers(t *testing.T) {
	r := &rules.TLSDisabledRule{}
	cases := []struct{ name, key, val string }{
		{"tls=false", "tls", "false"},
		{"ssl=false", "ssl", "false"},
		{"tls_enabled=false", "tls_enabled", "false"},
		{"ssl_enabled=false", "ssl_enabled", "false"},
		{"tls_enabled=0", "tls_enabled", "0"},
		{"tls_enabled=no", "tls_enabled", "no"},
		{"tls_enabled=disabled", "tls_enabled", "disabled"},
		{"use_tls=false", "use_tls", "false"},
		{"enable_tls=false", "enable_tls", "false"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertIssueCount(t, r, cfg(tc.key, tc.val), 1)
		})
	}
}

func TestTLSDisabledRule_NestedEnabled(t *testing.T) {
	// server.tls.enabled: false — вложенный ключ
	config := nestedCfg("server", "tls", "enabled", false)
	assertIssueCount(t, &rules.TLSDisabledRule{}, config, 1)
}

func TestTLSDisabledRule_VerifyOffTriggers(t *testing.T) {
	r := &rules.TLSDisabledRule{}
	cases := []struct{ name, key, val string }{
		{"tls_verify=false", "tls_verify", "false"},
		{"ssl_verify=false", "ssl_verify", "false"},
		{"tls_check=false", "tls_check", "false"},
		{"verify_ssl=false", "verify_ssl", "false"},
		{"insecure_skip_verify=true", "insecure_skip_verify", "true"},
		{"insecure=true", "insecure", "true"},
		{"noverify=true", "noverify", "true"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertIssueCount(t, r, cfg(tc.key, tc.val), 1)
		})
	}
}

func TestTLSDisabledRule_NoTriggers(t *testing.T) {
	r := &rules.TLSDisabledRule{}
	cases := []struct{ name, key, val string }{
		{"tls_enabled=true", "tls_enabled", "true"},
		{"ssl_enabled=true", "ssl_enabled", "true"},
		{"tls_verify=true", "tls_verify", "true"},
		{"insecure_skip_verify=false", "insecure_skip_verify", "false"},
		{"unrelated", "server.port", "8080"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertIssueCount(t, r, cfg(tc.key, tc.val), 0)
		})
	}
}

func TestTLSDisabledRule_Severity(t *testing.T) {
	assertSeverity(t, &rules.TLSDisabledRule{}, cfg("tls_enabled", "false"), rules.SeverityHigh)
}

func TestTLSDisabledRule_RuleID(t *testing.T) {
	assertRuleID(t, &rules.TLSDisabledRule{}, cfg("tls_enabled", "false"), "TLS_DISABLED")
}

// ────────────────────────────────────────────────────────────────────────────
// WeakAlgorithmRule
// ────────────────────────────────────────────────────────────────────────────

func TestWeakAlgorithmRule_Triggers(t *testing.T) {
	r := &rules.WeakAlgorithmRule{}
	cases := []struct{ name, key, val string }{
		{"MD5", "digest-algorithm", "MD5"},
		{"md5 lowercase", "hash-algorithm", "md5"},
		{"SHA1", "sign-algorithm", "SHA1"},
		{"sha-1", "hash-algorithm", "sha-1"},
		{"DES", "encryption-cipher", "DES"},
		{"3DES", "encryption-cipher", "3DES"},
		{"RC4", "cipher", "RC4"},
		{"RC2", "cipher", "RC2"},
		{"MD4", "digest", "MD4"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertIssueCount(t, r, cfg(tc.key, tc.val), 1)
		})
	}
}

func TestWeakAlgorithmRule_NoTriggers(t *testing.T) {
	r := &rules.WeakAlgorithmRule{}
	cases := []struct{ name, key, val string }{
		{"SHA-256", "digest-algorithm", "SHA-256"},
		{"SHA-512", "hash-algorithm", "SHA-512"},
		{"AES-256-GCM", "encryption-cipher", "AES-256-GCM"},
		{"RSA-2048", "sign-algorithm", "RSA-2048"},
		{"Ed25519", "sign-algorithm", "Ed25519"},
		{"unrelated key with algo value", "server.host", "md5.example.com"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertIssueCount(t, r, cfg(tc.key, tc.val), 0)
		})
	}
}

func TestWeakAlgorithmRule_Severity(t *testing.T) {
	assertSeverity(t, &rules.WeakAlgorithmRule{}, cfg("digest-algorithm", "MD5"), rules.SeverityHigh)
}

func TestWeakAlgorithmRule_RuleID(t *testing.T) {
	assertRuleID(t, &rules.WeakAlgorithmRule{}, cfg("digest-algorithm", "MD5"), "WEAK_ALGORITHM")
}

func TestWeakAlgorithmRule_TitleContainsAlgoName(t *testing.T) {
	issues := (&rules.WeakAlgorithmRule{}).Check(cfg("digest-algorithm", "MD5"))
	if len(issues) == 0 {
		t.Fatal("ожидалась проблема")
	}
	if !strings.Contains(issues[0].Title, "MD5") {
		t.Errorf("заголовок должен содержать название алгоритма, получено: %q", issues[0].Title)
	}
}

// ────────────────────────────────────────────────────────────────────────────
// FilePermissionsRule
// ────────────────────────────────────────────────────────────────────────────

func TestFilePermissionsRule_Triggers(t *testing.T) {
	r := &rules.FilePermissionsRule{}
	cases := []struct{ name, key, val string }{
		{"0777", "file_mode", "0777"},
		{"0666", "config_permission", "0666"},
		{"0776", "chmod", "0776"},
		{"0757", "permission", "0757"},
		{"0006", "umask", "0006"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertIssueCount(t, r, cfg(tc.key, tc.val), 1)
		})
	}
}

func TestFilePermissionsRule_NoTriggers(t *testing.T) {
	r := &rules.FilePermissionsRule{}
	cases := []struct{ name, key, val string }{
		{"0600", "file_mode", "0600"},
		{"0640", "config_permission", "0640"},
		{"0750", "chmod", "0750"},
		{"0700", "permission", "0700"},
		{"unrelated", "server.port", "8080"},
		{"non-octal", "file_mode", "rw-r--r--"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertIssueCount(t, r, cfg(tc.key, tc.val), 0)
		})
	}
}

func TestFilePermissionsRule_Severity(t *testing.T) {
	assertSeverity(t, &rules.FilePermissionsRule{}, cfg("file_mode", "0777"), rules.SeverityMedium)
}

func TestFilePermissionsRule_RuleID(t *testing.T) {
	assertRuleID(t, &rules.FilePermissionsRule{}, cfg("file_mode", "0777"), "FILE_PERMISSIONS")
}

// ────────────────────────────────────────────────────────────────────────────
// Registry
// ────────────────────────────────────────────────────────────────────────────

func TestRegistry_RunsAllRules(t *testing.T) {
	reg := rules.NewRegistry()
	config := map[string]interface{}{
		"log":      map[string]interface{}{"level": "debug"},
		"database": map[string]interface{}{"password": "secret", "tls_verify": "false"},
		"server":   map[string]interface{}{"host": "0.0.0.0"},
		"storage":  map[string]interface{}{"digest-algorithm": "MD5"},
		"files":    map[string]interface{}{"config_mode": "0777"},
	}
	issues := reg.Run(config)
	seen := map[string]bool{}
	for _, i := range issues {
		seen[i.RuleID] = true
	}
	for _, ruleID := range []string{"DEBUG_MODE", "PLAIN_PASSWORD", "BIND_ALL", "TLS_DISABLED", "WEAK_ALGORITHM", "FILE_PERMISSIONS"} {
		if !seen[ruleID] {
			t.Errorf("ожидалось срабатывание правила %s", ruleID)
		}
	}
}

func TestRegistry_EmptyConfig(t *testing.T) {
	issues := rules.NewRegistry().Run(map[string]interface{}{})
	if len(issues) != 0 {
		t.Errorf("на пустом конфиге ожидалось 0 проблем, получено %d", len(issues))
	}
}

func TestRegistry_CleanConfig(t *testing.T) {
	reg := rules.NewRegistry()
	config := map[string]interface{}{
		"log":      map[string]interface{}{"level": "info"},
		"database": map[string]interface{}{"password": "${DB_PASSWORD}", "tls_verify": "true"},
		"server":   map[string]interface{}{"host": "127.0.0.1"},
		"storage":  map[string]interface{}{"digest-algorithm": "SHA-256"},
		"files":    map[string]interface{}{"config_mode": "0600"},
	}
	issues := reg.Run(config)
	if len(issues) != 0 {
		t.Errorf("на чистом конфиге ожидалось 0 проблем, получено %d:\n%s", len(issues), formatIssues(issues))
	}
}

func TestRegistry_CustomRule(t *testing.T) {
	reg := rules.NewRegistry()
	reg.Register(&mockRule{id: "CUSTOM_RULE", severity: rules.SeverityLow})
	issues := reg.Run(cfg("any", "value"))
	found := false
	for _, i := range issues {
		if i.RuleID == "CUSTOM_RULE" {
			found = true
		}
	}
	if !found {
		t.Error("кастомное правило должно было сработать")
	}
}

type mockRule struct {
	id       string
	severity rules.Severity
}

func (r *mockRule) ID() string { return r.id }
func (r *mockRule) Check(_ map[string]interface{}) []rules.Issue {
	return []rules.Issue{{RuleID: r.id, Severity: r.severity, Title: "mock issue"}}
}

// ────────────────────────────────────────────────────────────────────────────
// Issue
// ────────────────────────────────────────────────────────────────────────────

func TestIssue_StringContainsSeverityAndTitle(t *testing.T) {
	issue := rules.Issue{
		Severity:       rules.SeverityHigh,
		Title:          "Test title",
		Description:    "Test desc",
		Recommendation: "Test rec",
		Path:           "some.key",
	}
	s := issue.String()
	if !strings.Contains(s, "HIGH") {
		t.Errorf("String() должен содержать severity HIGH, получено: %q", s)
	}
	if !strings.Contains(s, "Test title") {
		t.Errorf("String() должен содержать title, получено: %q", s)
	}
	if !strings.Contains(s, "some.key") {
		t.Errorf("String() должен содержать path, получено: %q", s)
	}
}

func TestIssue_StringWithoutPath(t *testing.T) {
	issue := rules.Issue{Severity: rules.SeverityLow, Title: "No path issue"}
	if strings.Contains(issue.String(), "Путь") {
		t.Error("String() не должен содержать 'Путь' если path пустой")
	}
}
