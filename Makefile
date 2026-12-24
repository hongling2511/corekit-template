# The one build entry. CI runs these same targets.

# Pinned tool versions, installed into ./bin.
GOLANGCI_LINT_VERSION := v2.15.0
GOVULNCHECK_VERSION   := v1.10.0

BIN           := $(CURDIR)/bin
GOLANGCI_LINT := $(BIN)/golangci-lint-$(GOLANGCI_LINT_VERSION)/golangci-lint
GOVULNCHECK   := $(BIN)/govulncheck-$(GOVULNCHECK_VERSION)/govulncheck

.PHONY: build test lint gen run docker up down

build:
	go build -o $(BIN)/app ./cmd/app

# The store and end-to-end tests start databases and Redis in containers:
# they need a Docker daemon.
test:
	go test -race -timeout 10m ./...

lint: $(GOLANGCI_LINT) $(GOVULNCHECK)
	$(GOLANGCI_LINT) run ./...
	$(GOVULNCHECK) ./...

# The store mock and docs/errcodes.md.
gen:
	go generate ./...

# MySQL and Redis for `make run`, on local ports.
up:
	docker compose up -d --wait

down:
	docker compose down

# The API, the task worker and the scheduler in one process, against `make up`.
run:
	go run ./cmd/app migrate -c configs/dev.yaml
	go run ./cmd/app serve -c configs/dev.yaml

docker:
	@echo "docker: no image to build yet"

$(GOLANGCI_LINT):
	GOBIN=$(dir $@) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

$(GOVULNCHECK):
	GOBIN=$(dir $@) go install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)
