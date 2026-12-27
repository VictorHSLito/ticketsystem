BINARY_NAME := ticketsystem-api
BINARY_DIR  := bin
CMD_PATH    := ./cmd/api
DOCKER_IMAGE := ticketsystem-api
DOCKER_TAG   := latest

.DEFAULT_GOAL := help

.PHONY: help
help: ## Lista os targets disponíveis
	@awk 'BEGIN {FS = ":.*##"} /^[a-zA-Z_-]+:.*##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

.PHONY: run
run: ## Roda a API localmente
	go run $(CMD_PATH)

.PHONY: build
build: ## Compila a API em $(BINARY_DIR)/$(BINARY_NAME)
	@mkdir -p $(BINARY_DIR)
	CGO_ENABLED=0 go build -o $(BINARY_DIR)/$(BINARY_NAME) $(CMD_PATH)

# Pacotes que entram na conta de cobertura (wiring como cmd/ e logger ficam de fora).
UNIT_COVER_PKGS := ./internal/service/...,./internal/handler/...,./internal/middlewares/...,./internal/routes/...,./internal/aws/...
ALL_COVER_PKGS  := $(UNIT_COVER_PKGS),./internal/repository/...,./internal/database/...

.PHONY: test
test: ## Roda os testes unitários 
	go test -race -count=1 ./...

.PHONY: test-integration
test-integration: ## Roda unitários + integração 
	go test -race -count=1 -tags integration ./...

.PHONY: cover
cover: ## Cobertura dos testes unitários
	go test -race -count=1 -coverpkg=$(UNIT_COVER_PKGS) -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -1

.PHONY: cover-all
cover-all: ## Cobertura de unitários + integração 
	go test -race -count=1 -tags integration -coverpkg=$(ALL_COVER_PKGS) -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -1

.PHONY: lint
lint: ## Roda o golangci-lint
	golangci-lint run ./...

.PHONY: fmt
fmt: ## Formata o código
	gofmt -s -w .
	go tool goimports -w . 2>/dev/null || true

.PHONY: tidy
tidy: ## Atualiza go.mod/go.sum
	go mod tidy

.PHONY: docker-build
docker-build: ## Builda a imagem Docker da API
	docker build -t $(DOCKER_IMAGE):$(DOCKER_TAG) .

.PHONY: up
up: ## Sobe dependências locais (postgres + localstack)
	docker compose up -d

.PHONY: down
down: ## Derruba dependências locais
	docker compose down

.PHONY: clean
clean: ## Remove artefatos de build
	rm -rf $(BINARY_DIR) coverage.out
