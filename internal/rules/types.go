package rules

import "fmt"

type Severity string

const (
	SeverityLow    Severity = "LOW"
	SeverityMedium Severity = "MEDIUM"
	SeverityHigh   Severity = "HIGH"
)

// Issue описывает найденную проблему в конфигурации
type Issue struct {
	RuleID         string   `json:"rule_id"`
	Severity       Severity `json:"severity"`
	Title          string   `json:"title"`
	Description    string   `json:"description"`
	Recommendation string   `json:"recommendation"`
	Path           string   `json:"path,omitempty"` // путь к ключу в конфиге
}

func (i Issue) String() string {
	s := fmt.Sprintf("%s: %s\n  Описание:     %s\n  Рекомендация: %s",
		i.Severity, i.Title, i.Description, i.Recommendation)
	if i.Path != "" {
		s += fmt.Sprintf("\n  Путь:         %s", i.Path)
	}
	return s
}

// Rule — интерфейс одного правила проверки
type Rule interface {
	ID() string
	Check(config map[string]interface{}) []Issue
}

// Registry хранит набор правил и запускает их
type Registry struct {
	rules []Rule
}

// NewRegistry создаёт реестр с набором правил по умолчанию
func NewRegistry() *Registry {
	r := &Registry{}
	r.Register(
		&DebugModeRule{},
		&PlainPasswordRule{},
		&BindAllRule{},
		&TLSDisabledRule{},
		&WeakAlgorithmRule{},
		&FilePermissionsRule{},
	)
	return r
}

// Register добавляет правило в реестр
func (r *Registry) Register(rules ...Rule) {
	r.rules = append(r.rules, rules...)
}

// Run запускает все правила по плоскому конфигу
func (r *Registry) Run(config map[string]interface{}) []Issue {
	var issues []Issue
	for _, rule := range r.rules {
		issues = append(issues, rule.Check(config)...)
	}
	return issues
}
