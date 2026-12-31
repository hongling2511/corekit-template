# The one build entry. CI runs these same targets.

# Pinned tool versions, installed into ./bin.
GOLANGCI_LINT_VERSION := v2.15.0
GOVULNCHECK_VERSION   := v1.10.0
SWAG_VERSION          := v1.16.6
OAPI_CODEGEN_VERSION  := v2.9.0
SQLC_VERSION          := v1.31.1
# corekit's converter from Swagger 2.0, which swag writes, to OpenAPI 3: a
# module of its own, so its version is not that of corekit in go.mod.
OPENAPI3_VERSION      := v0.0.0-20261225020200-df6c8c0f1aa2

IMAGE ?= app:latest

BIN           := $(CURDIR)/bin
GOLANGCI_LINT := $(BIN)/golangci-lint-$(GOLANGCI_LINT_VERSION)/golangci-lint
GOVULNCHECK   := $(BIN)/govulncheck-$(GOVULNCHECK_VERSION)/govulncheck
SWAG          := $(BIN)/swag-$(SWAG_VERSION)/swag
OAPI_CODEGEN  := $(BIN)/oapi-codegen-$(OAPI_CODEGEN_VERSION)/oapi-codegen
SQLC          := $(BIN)/sqlc-$(SQLC_VERSION)/sqlc
OPENAPI3      := $(BIN)/openapi3-$(OPENAPI3_VERSION)/openapi3

.PHONY: build test lint gen run docker manifests up down

build:
	go build -o $(BIN)/app ./cmd/app

# The store and end-to-end tests start databases and Redis in containers:
# they need a Docker daemon.
test:
	go test -race -timeout 10m ./...

lint: $(GOLANGCI_LINT) $(GOVULNCHECK)
	$(GOLANGCI_LINT) run ./...
	$(GOVULNCHECK) ./...

# The OpenAPI document (api/) and the Go SDK (sdk/) from the annotations on
# the handlers, the database queries (sqlc.yaml), then the store mock and
# docs/errcodes.md.
gen: $(SWAG) $(OPENAPI3) $(OAPI_CODEGEN) $(SQLC)
	SWAG=$(SWAG) OPENAPI3=$(OPENAPI3) OAPI_CODEGEN=$(OAPI_CODEGEN) sh scripts/gen-openapi.sh
	rm -rf internal/store/internal # sqlc leaves the code of a deleted file
	$(SQLC) generate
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

# One image for every role. GOPROXY goes through to the build.
docker:
	docker build $(if $(GOPROXY),--build-arg GOPROXY=$(GOPROXY)) -t $(IMAGE) .

# The plain manifests in deploy/k8s, from the Helm chart; without blank
# lines, which differ between Helm versions.
manifests:
	helm template app deploy/helm/app --set existingSecret=app-secrets --no-hooks | sed '/^$$/d' > deploy/k8s/app.yaml
	helm template app deploy/helm/app --set existingSecret=app-secrets --show-only templates/migrate.yaml | sed '/^$$/d' > deploy/k8s/migrate.yaml

$(GOLANGCI_LINT):
	GOBIN=$(dir $@) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

$(GOVULNCHECK):
	GOBIN=$(dir $@) go install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)

$(SWAG):
	GOBIN=$(dir $@) go install github.com/swaggo/swag/cmd/swag@$(SWAG_VERSION)

$(OAPI_CODEGEN):
	GOBIN=$(dir $@) go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@$(OAPI_CODEGEN_VERSION)

$(SQLC):
	GOBIN=$(dir $@) go install github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION)

$(OPENAPI3):
	GOBIN=$(dir $@) go install github.com/hongling2511/corekit/tools/openapi3@$(OPENAPI3_VERSION)
