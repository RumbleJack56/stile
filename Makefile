web:
	cd web && pnpm install --frozen-lockfile && pnpm build
	touch web/dist/.gitkeep

build: web
	go build -o bin/stile ./cmd/stile

install: build
	install -d $(HOME)/.local/bin
	install -m 0755 bin/stile $(HOME)/.local/bin/stile

.PHONY: web build install
