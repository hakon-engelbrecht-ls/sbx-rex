BIN     := sbx-rex
PREFIX  ?= $(HOME)/.local
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build test vet difftest install clean release

build:
	go build -trimpath -ldflags '$(LDFLAGS)' -o $(BIN) .

test:
	go test ./...

vet:
	go vet ./...

difftest: build
	ORACLE_BIN=$(ORACLE_BIN) tools/difftest.sh

install: build
	install -d $(PREFIX)/bin
	install -m 0755 $(BIN) $(PREFIX)/bin/$(BIN)

release:
	mkdir -p dist
	GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags '$(LDFLAGS)' -o dist/$(BIN)-darwin-arm64 .
	GOOS=darwin  GOARCH=amd64 go build -trimpath -ldflags '$(LDFLAGS)' -o dist/$(BIN)-darwin-amd64 .
	GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags '$(LDFLAGS)' -o dist/$(BIN)-linux-amd64 .
	GOOS=linux   GOARCH=arm64 go build -trimpath -ldflags '$(LDFLAGS)' -o dist/$(BIN)-linux-arm64 .

clean:
	rm -rf $(BIN) dist
