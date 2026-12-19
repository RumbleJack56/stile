build:
	go build -o bin/stile ./cmd/stile

install: build
	install -d $(HOME)/.local/bin
	install -m 0755 bin/stile $(HOME)/.local/bin/stile

.PHONY: build install
