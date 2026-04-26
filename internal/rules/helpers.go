package rules

import (
	"fmt"
	"strings"
)

// flattenMap рекурсивно разворачивает вложенную карту в плоскую.
func flattenMap(m map[string]interface{}, prefix string) map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range m {
		fullKey := k
		if prefix != "" {
			fullKey = prefix + "." + k
		}
		switch val := v.(type) {
		case map[string]interface{}:
			for fk, fv := range flattenMap(val, fullKey) {
				result[fk] = fv
			}
		default:
			result[fullKey] = val
		}
	}
	return result
}

// strVal пытается привести значение к строке в нижнем регистре
func strVal(v interface{}) string {
	return strings.ToLower(fmt.Sprintf("%v", v))
}

// containsAny проверяет, содержит ли строка хотя бы одну из подстрок
func containsAny(s string, subs ...string) bool {
	s = strings.ToLower(s)
	for _, sub := range subs {
		if strings.Contains(s, strings.ToLower(sub)) {
			return true
		}
	}
	return false
}

// walkFlat обходит плоский конфиг и вызывает fn для каждой пары ключ-значение
func walkFlat(config map[string]interface{}, fn func(key, val string)) {
	flat := flattenMap(config, "")
	for k, v := range flat {
		fn(k, strVal(v))
	}
}
