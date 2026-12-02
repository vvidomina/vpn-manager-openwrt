# Build and checks for stage 1 (Go skeleton). There is no install-to-router target:
# the package and deployment to AX3000T are out of stage 1 (task 44 §5.2).
#
# GO can be overridden: make GO=/path/to/go build

GO ?= go
GIT ?= git
BIN ?= vpnmand
OUTDIR ?= build
OUT ?= $(OUTDIR)/$(BIN)
PKG ?= ./cmd/vpnmand
# Target platform: arm64 v8.0 (AX3000T, OpenWrt 25.12.6).
GOARM64 ?= v8.0
# Strip the ELF symbol table and DWARF debug information. Go runtime metadata
# used for function names and file/line information in stack traces is kept.
STRIP_FLAGS ?= -s -w

.PHONY: all build test vet fmt fmt-check cross clean

all: fmt-check vet test build

# The build directory is created before the compiler runs: a clean clone has no $(OUTDIR).
build:
	@mkdir -p $(OUTDIR)
	CGO_ENABLED=0 $(GO) build -ldflags "$(STRIP_FLAGS)" -o $(OUT) $(PKG)

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

fmt:
	$(GO) fmt ./...

# Formatting check without changing files: any difference is an error.
# Line-ending independent: gofmt output (LF) is compared with the tracked file
# content after CRLF normalization, so a Windows checkout produces no phantom
# differences while real formatting errors are still reported.
fmt-check:
	@bad=""; tmp="$$(mktemp)"; orig="$$(mktemp)"; \
	for f in $$($(GIT) ls-files '*.go'); do \
		if ! gofmt "$$f" > "$$tmp"; then \
			echo "gofmt failed for: $$f"; rm -f "$$tmp" "$$orig"; exit 1; \
		fi; \
		tr -d '\r' < "$$f" > "$$orig"; \
		if ! cmp -s "$$tmp" "$$orig"; then bad="$$bad $$f"; fi; \
	done; \
	rm -f "$$tmp" "$$orig"; \
	if [ -n "$$bad" ]; then echo "gofmt is required for:"; for f in $$bad; do echo "  $$f"; done; exit 1; fi

# Cross-compilation for the target platform without cgo (outside the OpenWrt build SDK).
cross:
	@mkdir -p $(OUTDIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=$(GOARM64) \
		$(GO) build -trimpath -buildvcs=false -ldflags "$(STRIP_FLAGS)" -o $(OUTDIR)/$(BIN)-linux-arm64 $(PKG)

clean:
	rm -rf $(OUTDIR)
