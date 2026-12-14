export GOWORK := off

.PHONY: test lint build

build:
	go build -o .bin/errgen ./cmd/errgen
	go build -o .bin/apidocs ./cmd/apidocs

test:
	go test -race -count=1 -cover ./...

lint:
	test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)
	go vet ./...
	golangci-lint run ./...
	bash -n scripts/*.sh
