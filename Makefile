BINARY    = configaudit
CMD_DIR   = ./cmd
PROTO_DIR = ./proto
OUT_DIR   = ./bin
TESTDATA  = ./pkg/testdata

.PHONY: all build audit audit-stdin audit-dir audit-json \
        serve-http serve-grpc test test-cover lint proto clean deps

## ─── Сборка ──────────────────────────────────────────────────────────────────

all: build

build:
	@mkdir -p $(OUT_DIR)
	go build -ldflags="-s -w" -o $(OUT_DIR)/$(BINARY) $(CMD_DIR)
	@echo "✅ Собрано: $(OUT_DIR)/$(BINARY)"

## ─── Аудит ───────────────────────────────────────────────────────────────────

## Проверить один файл:  make audit FILE=config.yaml
audit:
	$(OUT_DIR)/$(BINARY) $(FILE)

## Читать из stdin:      make audit-stdin FILE=config.json
audit-stdin:
	$(OUT_DIR)/$(BINARY) --stdin < $(FILE)

## Рекурсивный аудит:   make audit-dir DIR=./configs
audit-dir:
	$(OUT_DIR)/$(BINARY) -r $(DIR)

## Вывод в JSON:         make audit-json FILE=config.yaml
audit-json:
	$(OUT_DIR)/$(BINARY) --output json $(FILE)

## Проверить тестовые конфиги из testdata/
audit-bad:
	$(OUT_DIR)/$(BINARY) $(TESTDATA)/bad.yaml || true

audit-clean:
	$(OUT_DIR)/$(BINARY) $(TESTDATA)/clean.yaml

## ─── Серверы ─────────────────────────────────────────────────────────────────

## Запустить HTTP REST сервер
serve-http:
	$(OUT_DIR)/$(BINARY) serve-http --addr :8080

## Запустить gRPC сервер
serve-grpc:
	$(OUT_DIR)/$(BINARY) serve-grpc --addr :50051

## ─── Тесты ───────────────────────────────────────────────────────────────────

## Запустить все тесты
test:
	go test ./... -v -count=1

## Тесты с покрытием
test-cover:
	go test ./... -count=1 -coverprofile=coverage.out
	go tool cover -html=coverage.out -o coverage.html
	@echo "✅ Отчёт: coverage.html"

## Только конкретный пакет: make test-pkg PKG=./internal/rules
test-pkg:
	go test $(PKG) -v -count=1

## ─── Качество кода ───────────────────────────────────────────────────────────

lint:
	golangci-lint run ./...

## ─── Protobuf ────────────────────────────────────────────────────────────────

## Генерация gRPC кода (требует protoc, protoc-gen-go, protoc-gen-go-grpc)
proto:
	protoc \
		--go_out=. --go_opt=paths=source_relative \
		--go-grpc_out=. --go-grpc_opt=paths=source_relative \
		$(PROTO_DIR)/configaudit.proto
	@echo "✅ Protobuf-код сгенерирован"

## ─── Утилиты ─────────────────────────────────────────────────────────────────

deps:
	go mod tidy
	go mod download

clean:
	rm -rf $(OUT_DIR) coverage.out coverage.html