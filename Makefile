-include .env
export

DB_URL=mysql://$(MYSQL_USER):$(MYSQL_PASSWORD)@tcp($(MYSQL_HOST):$(MYSQL_PORT))/$(MYSQL_DATABASE)?parseTime=true

SWAGGER_VERSION := v0.30.5
SWAGGER_BIN := $(PWD)/bin/swagger
SWAGGER_YAML := $(PWD)/swagger.yaml
MODELS_DIR := models
TMP_DIR := tmp_models

UNAME_S := $(shell uname -s)
UNAME_M := $(shell uname -m)

ifeq ($(UNAME_S),Linux)
	OS := linux
endif
ifeq ($(UNAME_S),Darwin)
	OS := darwin
endif

ifeq ($(UNAME_M),x86_64)
	ARCH := amd64
endif
ifeq ($(UNAME_M),aarch64)
	ARCH := arm64
endif
ifeq ($(UNAME_M),arm64)
	ARCH := arm64
endif

.PHONY: generate-models clean migrate.up migrate.down test test.unit run build docker.up docker.down

generate-models: $(SWAGGER_BIN)
	@echo "🔧 Generating models into temporary dir '$(TMP_DIR)'..."
	rm -rf $(TMP_DIR)
	mkdir -p $(TMP_DIR)
	$(SWAGGER_BIN) generate model \
		-f $(SWAGGER_YAML) \
		--target $(TMP_DIR)
	@echo "📂 Moving generated files to $(MODELS_DIR)..."
	rm -rf $(MODELS_DIR)
	mkdir -p $(MODELS_DIR)
	if [ -d "$(TMP_DIR)/models" ]; then \
		mv $(TMP_DIR)/models/* $(MODELS_DIR)/; \
	else \
		mv $(TMP_DIR)/* $(MODELS_DIR)/; \
	fi
	rm -rf $(TMP_DIR)

$(SWAGGER_BIN):
	@echo "⬇️ Installing go-swagger $(SWAGGER_VERSION)..."
	mkdir -p bin
	curl -sSL https://github.com/go-swagger/go-swagger/releases/download/$(SWAGGER_VERSION)/swagger_$(OS)_$(ARCH) -o $(SWAGGER_BIN)
	chmod +x $(SWAGGER_BIN)

clean:
	@echo "🧹 Cleaning up..."
	rm -rf $(SWAGGER_BIN) $(TMP_DIR)

migrate.up:
	@echo "🚀 Running database migrations with goose (up)..."
	@GOOSE_DRIVER=mysql GOOSE_DBSTRING="$(MYSQL_USER):$(MYSQL_PASSWORD)@tcp($(MYSQL_HOST):$(MYSQL_PORT))/$(MYSQL_DATABASE)?parseTime=true&multiStatements=true" goose -dir migrations -allow-missing -v up

migrate.down:
	@echo "🚀 Running database migrations with goose (down)..."
	@GOOSE_DRIVER=mysql GOOSE_DBSTRING="$(MYSQL_USER):$(MYSQL_PASSWORD)@tcp($(MYSQL_HOST):$(MYSQL_PORT))/$(MYSQL_DATABASE)?parseTime=true&multiStatements=true" goose -dir migrations -v down

run:
	go run ./cmd/app --config=configs/local.yaml

build:
	go build -o bin/app ./cmd/app

test:
	go test ./... -count=1

test.unit:
	go test ./... -short -count=1

docker.up:
	docker compose up --build -d

docker.down:
	docker compose down -v
