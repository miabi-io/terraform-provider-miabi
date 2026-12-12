BINARY  := terraform-provider-miabi
VERSION ?= dev
LDFLAGS := -s -w -X main.version=$(VERSION) -X github.com/miabi-io/terraform-provider-miabi/internal/client.Version=$(VERSION)

.PHONY: build install test testacc vet fmt docs tidy clean

build: ## Compile the provider binary
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) .

install: ## Build and install into GOBIN for dev_overrides
	go install -ldflags "$(LDFLAGS)" .

test: ## Run unit tests
	go test ./... -count=1

# Provisions real resources; MIABI_ACC_DOMAIN (a domain added to the workspace) enables the route test.
testacc: ## Run acceptance tests (TF_ACC=1 + MIABI_SERVER/MIABI_TOKEN)
	TF_ACC=1 go test ./... -count=1 -v -timeout 30m

vet: ## go vet
	go vet ./...

fmt: ## Format Go and HCL
	gofmt -s -w .
	@command -v terraform >/dev/null 2>&1 && terraform fmt -recursive ./examples || true

docs: ## Regenerate docs/ from schema (requires tfplugindocs)
	go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs@v0.21.0 generate --provider-name miabi

tidy: ## Tidy go.mod
	go mod tidy

clean:
	rm -f $(BINARY)
