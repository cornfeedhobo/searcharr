VERSION ?= dev
REVISION ?= unknown
CANDIDATE ?= $(CURDIR)/dist/candidate
export VERSION REVISION CANDIDATE

TARGETOS ?= $(shell go env GOOS)
TARGETARCH ?= $(shell go env GOARCH)
ifeq ($(origin CANDIDATE),undefined)
e2e: candidate
endif

.PHONY: help
help: ## Prints help for targets
	@cat $(MAKEFILE_LIST) | \
		grep -E '^[a-zA-Z0-9_-]+:.*?## .*$$' | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-30s\033[0m %s\n", $$1, $$2}'

.PHONY: build
build: ## Build bin/searcharr
	go generate ./internal/web
	CGO_ENABLED=0 GOOS=$(TARGETOS) GOARCH=$(TARGETARCH) \
		go build \
			-tags timetzdata \
			-trimpath \
			-buildvcs=false \
			-ldflags="-s -w -X main.version=$$VERSION -X main.commit=$$REVISION" \
			-o bin/searcharr \
			./cmd/searcharr

.PHONY: candidate
candidate:
	mkdir -p "$$CANDIDATE"
	docker buildx build --platform linux/amd64,linux/arm64 --build-arg VERSION --build-arg REVISION \
		--output "type=oci,tar=false,dest=$$CANDIDATE/image" \
		--output "type=local,dest=$$CANDIDATE/fs" .
	go run ./internal/release verify

.PHONY: test
test: ## Run race tests and vet both modules, and write coverage.out
	go mod download
	go mod verify
	go generate ./internal/web
	go vet ./...
	GOOS=js GOARCH=wasm go vet ./cmd/browser
	go test -race -coverprofile=coverage.out -count=1 ./...

.PHONY: e2e
RUN ?= .
e2e: ## Run the end-to-end test suite
	go run ./internal/release verify
	go test -tags=e2e -p=1 -timeout=40m -count=1 -run '$(RUN)' $(wildcard ./tests/deployment ./tests/release)
