.PHONY: run build test vet fmt swagger lint
CONFIG ?= $(firstword $(wildcard configs/dev.local.yaml) configs/dev.yaml)
run:
	go run . -config $(CONFIG)
build:
	go build -o bin/base .
test:
	go test -race ./...
vet:
	go vet ./...
fmt:
	go run golang.org/x/tools/cmd/goimports@v0.38.0 -w -local example.com/base .
swagger:
	go run github.com/swaggo/swag/cmd/swag@v1.16.6 init -o api --parseInternal
lint:
	golangci-lint run
