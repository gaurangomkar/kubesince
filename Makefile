BINARY := bin/kubesince
PKG := ./cmd/kubesince
VERSION ?= dev
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE := $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X github.com/gaurangomkar/kubesince/internal/cli.Version=$(VERSION) -X github.com/gaurangomkar/kubesince/internal/cli.Commit=$(COMMIT) -X github.com/gaurangomkar/kubesince/internal/cli.Date=$(DATE)

.PHONY: build test lint e2e snapshot docs-check fmt vet

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) $(PKG)

test:
	CGO_ENABLED=0 go test -race -count=1 ./...

vet:
	go vet ./...

lint:
	golangci-lint run

e2e:
	bash hack/e2e.sh

snapshot:
	goreleaser release --snapshot --clean --skip=publish

docs-check:
	go test ./internal/scenario/ -run 'TestReadmeSample|TestExamplesMatch' -count=1

fmt:
	gofmt -w .
