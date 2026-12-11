.PHONY: build test race lint fmt cross
build:
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o bin/cmdok ./cmd/cmdok
fmt:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then printf '%s\n' "$$out"; exit 1; fi
CROSS_DIR ?= dist/cross
cross:
	@set -e; for os in darwin linux; do for arch in amd64 arm64; do \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -o "$(CROSS_DIR)/cmdok_$${os}_$${arch}" ./cmd/cmdok; \
	done; done
test:
	go test ./...
race:
	go test -race ./...
# The version CI pins, built with the local Go.
GOLANGCI_LINT_VERSION = $(shell sed -n 's/^ *version: \(v2\.[0-9.]*\)$$/\1/p' .github/workflows/ci.yml | head -1)
lint:
	env -u GOOS -u GOARCH GOBIN="$(CURDIR)/bin/golangci-lint-$(GOLANGCI_LINT_VERSION)" go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	"$(CURDIR)/bin/golangci-lint-$(GOLANGCI_LINT_VERSION)/golangci-lint" run ./...
