# Compose сам загружает .env. Для локальных команд Go и Goose
# переданная в окружении переменная имеет приоритет над файлом.
ifeq ($(origin DATABASE_URL),undefined)
DATABASE_URL := $(shell sed -n 's/^DATABASE_URL=//p' .env 2>/dev/null)
endif
ifeq ($(origin TEST_DATABASE_URL),undefined)
TEST_DATABASE_URL := $(shell sed -n 's/^TEST_DATABASE_URL=//p' .env 2>/dev/null)
endif
export DATABASE_URL TEST_DATABASE_URL

GO_BIN := $(shell go env GOPATH)/bin
export PATH := $(PATH):$(GO_BIN)
PROTO := proto/ledger/v1/ledger.proto

.PHONY: build test migrate-up migrate-down compose-up compose-down logs proto

build:
	go build -C gateway -o ../bin/gateway .
	go build -C gateway -o ../bin/auth ./cmd/auth
	go build -C ledger -o ../bin/ledger ./cmd/ledger

test:
	go test -C ledger ./...
	go test -C gateway ./...

migrate-up migrate-down:
	@goose -dir ./ledger/migrations postgres "$${DATABASE_URL:?задайте DATABASE_URL}" $(@:migrate-%=%)

compose-up:
	docker compose up -d --build --wait

compose-down:
	docker compose down

logs:
	docker compose logs -f gateway db

proto:
	protoc -I ./proto --go_out=./ledger --go_opt=paths=source_relative --go-grpc_out=./ledger --go-grpc_opt=paths=source_relative $(PROTO)
	protoc -I ./proto --go_out=./gateway --go_opt=paths=source_relative --go-grpc_out=./gateway --go-grpc_opt=paths=source_relative $(PROTO)
	protoc -I ./proto --go_out=./gateway --go_opt=paths=source_relative --go-grpc_out=./gateway --go-grpc_opt=paths=source_relative proto/auth/v1/auth.proto
