# configaudit

Утилита на Go для анализа конфигурационных файлов веб-приложений и выявления потенциально опасных настроек.

## Возможности

- Анализ YAML и JSON конфигов с автодетектом формата
- 6 встроенных правил безопасности с уровнями `LOW` / `MEDIUM` / `HIGH`
- Рекурсивный обход директорий (`-r`)
- Проверка реальных прав доступа к файлам через `os.Stat` (world-readable / world-writable)
- Вывод в текстовом и JSON форматах (`--output`)
- REST HTTP API (`serve-http`)
- gRPC API (`serve-grpc`) + готовый gRPC-клиент
- Расширяемая архитектура: новые правила добавляются без изменения ядра

## Установка

```bash
git clone https://github.com/example/configaudit
cd configaudit
make deps
make build
```

## Использование

### CLI

```bash
# Проверить файл
./bin/configaudit config.yaml

# Прочитать из stdin
cat config.json | ./bin/configaudit --stdin

# Рекурсивный анализ директории
./bin/configaudit -r ./configs/

# Вывод в JSON
./bin/configaudit --output json config.yaml

# Не завершаться с ошибкой при наличии проблем (для CI pipeline)
./bin/configaudit --silent config.yaml
```

При наличии хотя бы одной проблемы утилита завершается с `exit code 1`.
Флаг `--silent` отключает это поведение — удобно когда результат нужен только для логирования.

### HTTP сервер

```bash
./bin/configaudit serve-http --addr :8080

# Проверить конфиг через API
curl -X POST http://localhost:8080/audit \
     -H "Content-Type: text/plain" \
     --data-binary @config.yaml

# Проверка работоспособности
curl http://localhost:8080/health
```

**Ответ `/audit`:**
```json
{
  "total_issues": 2,
  "issues": [
    {
      "rule_id": "DEBUG_MODE",
      "severity": "LOW",
      "title": "Логирование в debug-режиме",
      "description": "Параметр \"log.level\" = \"debug\" включает подробное логирование",
      "recommendation": "Поменяйте режим на более избирательный (info+).",
      "path": "log.level"
    }
  ]
}
```

**Коды ответов:**

| Код | Условие |
|-----|---------|
| `200` | Конфиг успешно проверен (issues могут быть) |
| `400` | Пустое тело запроса |
| `405` | Неверный HTTP метод |
| `422` | Не удалось распарсить конфиг |

### gRPC сервер

```bash
./bin/configaudit serve-grpc --addr :50051
```

**Через готовый gRPC-клиент (`cmd/grpc-client`):**

```bash
# Проверить файл
./bin/grpc-client --file config.yaml

# Читать из stdin
cat config.json | ./bin/grpc-client --stdin

# Другой адрес сервера, вывод в JSON
./bin/grpc-client --file config.yaml --addr localhost:50051 --output json

# Установить таймаут запроса
./bin/grpc-client --file config.yaml --timeout 5s
```

**Флаги grpc-client:**

| Флаг | По умолчанию | Описание |
|------|-------------|----------|
| `--addr` | `localhost:50051` | Адрес gRPC сервера |
| `--file` | — | Путь к файлу конфигурации |
| `--stdin` | `false` | Читать конфиг из stdin |
| `--output` | `text` | Формат вывода: `text` или `json` |
| `--timeout` | `10s` | Таймаут запроса |

**Через grpcurl:**

```bash
grpcurl -plaintext \
  -d '{"content": "log:\n  level: debug\npassword: secret"}' \
  localhost:50051 configaudit.ConfigAudit/Audit
```

## Правила безопасности

| ID | Severity | Описание |
|----|----------|----------|
| `DEBUG_MODE` | LOW | Логирование в debug/trace/verbose режиме |
| `PLAIN_PASSWORD` | HIGH | Пароль, секрет, токен, API-ключ в открытом виде |
| `BIND_ALL` | MEDIUM | Прослушивание на `0.0.0.0` без ограничений |
| `TLS_DISABLED` | HIGH | Отключённый TLS или проверка сертификата (`insecure_skip_verify`) |
| `WEAK_ALGORITHM` | HIGH | MD5, SHA1, DES, 3DES, RC4 и другие небезопасные алгоритмы |
| `FILE_PERMISSIONS` | MEDIUM | Небезопасные права доступа в самом конфиге (`file_mode: "0777"`) |

> **Проверка реальных прав файла.** При анализе через CLI (`configaudit file.yaml` или `-r`) утилита
> дополнительно проверяет права файла через `os.Stat` и выводит предупреждение если файл
> доступен для чтения или записи всем пользователям системы (world-readable / world-writable).
> Это предупреждение выводится отдельно от списка `issues` и не влияет на exit code.

### Что не считается проблемой

`PLAIN_PASSWORD` не срабатывает на безопасные паттерны:

```yaml
database:
  password: "${DB_PASSWORD}"      # переменная окружения
  password: "env:DB_PASSWORD"     # env: префикс
  password: "vault:secret/db"     # HashiCorp Vault
  password: ""                    # пустое значение
  password: "***"                 # плейсхолдер
```

## Добавление нового правила

Реализуйте интерфейс `rules.Rule` и зарегистрируйте правило в `rules.NewRegistry()`:

```go
// internal/rules/my_rule.go
type MyCustomRule struct{}

func (r *MyCustomRule) ID() string { return "MY_RULE" }

func (r *MyCustomRule) Check(config map[string]interface{}) []Issue {
    var issues []Issue
    walkFlat(config, func(key, val string) {
        if /* условие */ {
            issues = append(issues, Issue{
                RuleID:         r.ID(),
                Severity:       SeverityMedium,
                Title:          "Описание проблемы",
                Description:    fmt.Sprintf("Ключ %q содержит ...", key),
                Recommendation: "Что делать",
                Path:           key,
            })
        }
    })
    return issues
}
```

Затем в `internal/rules/types.go` в функции `NewRegistry()`:

```go
r.Register(
    // ... существующие правила ...
    &MyCustomRule{}, // добавить сюда
)
```

Больше ничего менять не нужно — правило автоматически подхватится аудитором, HTTP и gRPC серверами.

## Архитектура

```
configaudit/
├── cmd/
│   ├── main.go                  # CLI (cobra): root, serve-http, serve-grpc
│             
├── internal/
│   ├── audit/
│   │   └── auditor.go           # Ядро: AuditBytes / AuditFile / AuditDir
│   ├── parser/
│   │   ├── parser.go            # Парсинг YAML/JSON, автодетект формата
│   │   └── walk.go              # Рекурсивный обход + проверка прав os.Stat
│   ├── rules/
│   │   ├── types.go             # Интерфейс Rule, Registry, Issue, Severity
│   │   ├── helpers.go           # flattenMap, walkFlat, containsAny
│   │   └── rules.go             # 6 встроенных правил
│   ├── report/
│   │   └── report.go            # Форматирование вывода (text / JSON)
│   └── server/
│       ├── http.go              # REST HTTP сервер + middleware логирования
│       └── grpc.go              # gRPC сервер с graceful shutdown
├── pkg/
│   ├── logger/
│   │   └── logger.go            # slog-обёртка
│   ├── proto/
│   │   ├── configaudit.proto    # Protobuf определение
│   │   ├── configaudit.pb.go
│   │   └── configaudit_grpc.pb.go
│   ├── testdata/
│   |    ├── bad.yaml             # Конфиг с проблемами (~11 issues)
│   |    ├── good.json             # Конфиг без проблем
│   |
|   ├ GRPCclient
|     └── client.go 
|      
└── Makefile
```

### Поток данных

```
CLI / HTTP / gRPC
      │
      ▼
   Auditor
  (AuditBytes / AuditFile / AuditDir)
      │
      ├─► Parser        YAML/JSON → map[string]interface{}
      │
      ├─► Registry.Run  запускает все правила
      │       │
      │       └─► Rule.Check × N  → []Issue
      │
      └─► Report / Response
```

## Сборка и тесты

```bash
make deps          # go mod tidy && go mod download
make build         # собрать ./bin/configaudit
make test          # все тесты с -v
make test-cover    # тесты + coverage.html
make test-pkg PKG=./internal/rules  # конкретный пакет
make lint          # golangci-lint
make proto         # регенерировать protobuf (требует protoc)
make clean         # удалить bin/ и coverage.*
```

**Быстрый аудит тестовых конфигов:**

```bash
make audit-bad    # bad.yaml — ожидается ~11 проблем
make audit-clean  # clean.yaml — ожидается 0 проблем
```

**Запуск серверов через make:**

```bash
make serve-http   # HTTP на :8080
make serve-grpc   # gRPC на :50051
```

## Примеры конфигов

**`pkg/testdata/bad.yaml`** — конфиг с намеренно опасными настройками (≈11 проблем):

```yaml
log:
  level: debug
database:
  password: superpassword123
  tls_verify: false
server:
  host: 0.0.0.0
  tls:
    enabled: false
    insecure_skip_verify: true
storage:
  digest-algorithm: MD5
files:
  config_mode: "0777"
```

**`pkg/testdata/clean.yaml`** — безопасный конфиг (0 проблем):

```yaml
log:
  level: info
database:
  password: "${DB_PASSWORD}"
  tls_verify: true
server:
  host: 127.0.0.1
  tls:
    enabled: true
    insecure_skip_verify: false
storage:
  digest-algorithm: SHA-256
files:
  config_mode: "0600"
```