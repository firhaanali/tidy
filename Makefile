VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build test vet check clean

build:
	go build -ldflags "$(LDFLAGS)" -o bin/tidyup ./cmd/tidyup

test:
	go test -race ./...

vet:
	go vet ./...

check: vet test

clean:
	rm -rf bin
