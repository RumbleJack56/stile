VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

export CGO_ENABLED = 0
export LC_ALL = C

.PHONY: web-install web build dev test-go test-web test test-int test-claude e2e bench-frames fakeharness gen gen-check lint-go lint-web lint release clean

web-install:
	pnpm -C web install --frozen-lockfile

web: web-install
	pnpm -C web build
	touch web/dist/.gitkeep

build: web
	go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o bin/stile ./cmd/stile

dev:
	@echo "Run 'bin/stile serve --dev' and 'pnpm -C web dev' in parallel"

test-go:
	go test ./...

test-web:
	pnpm -C web test

test: test-go test-web

test-int:
	go test -tags integration ./...

test-claude:
	@if [ "$$STILE_REAL_CLAUDE" != "1" ]; then echo "Set STILE_REAL_CLAUDE=1 to run real Claude probes"; exit 1; fi
	go test -tags integration ./internal/driver/...

e2e: build
	pnpm -C web exec playwright test

bench-frames:
	pnpm -C web bench

fakeharness:
	go build -o bin/fakeclaude ./testdata/fakeharness

gen:
	go generate ./internal/wire
	pnpm -C web gen

gen-check: gen
	git diff --exit-code -- internal/wire web/src/api/types.gen.ts || (echo "Hint: run make gen and commit" && exit 1)

lint-go:
	go vet ./...

lint-web:
	pnpm -C web lint
	pnpm -C web typecheck

lint: lint-go lint-web

release: web
	mkdir -p dist
	@for os in linux darwin; do \
		for arch in amd64 arm64; do \
			echo "Building stile_$(VERSION)_$${os}_$${arch}..."; \
			GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o "dist/stile_$(VERSION)_$${os}_$${arch}" ./cmd/stile || exit 1; \
		done; \
	done
	tar -czf "dist/stile-plugin_$(VERSION).tar.gz" -C plugin .
	(cd dist && sha256sum stile_* stile-plugin_* > SHA256SUMS)
	@for bin in dist/stile_*; do \
		go version -m "$$bin" | grep -q "CGO_ENABLED=0" || (echo "$$bin is missing CGO_ENABLED=0" && exit 1); \
	done

clean:
	rm -rf bin dist web/playwright-report web/test-results
	find web/dist -mindepth 1 ! -name '.gitkeep' -delete 2>/dev/null || true
