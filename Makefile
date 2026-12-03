VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build test vet lint check clean

build:
	go build -ldflags "$(LDFLAGS)" -o bin/tidyup ./cmd/tidyup

test:
	go test -race ./...

vet:
	go vet ./...

lint:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
	go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...

check: vet lint test

clean:
	rm -rf bin
