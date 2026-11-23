.PHONY: test build install run

VERSION ?= 0.1.0
ARCH ?= amd64
LDFLAGS = -s -w -X main.version=$(VERSION)

test:
	go vet ./... && go test ./...

build:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/novim-linux-amd64 ./cmd/novim
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/novim-linux-arm64 ./cmd/novim
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/novim-windows-amd64.exe ./cmd/novim
	CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o dist/novim-windows-arm64.exe ./cmd/novim

install:
	install -m 0755 dist/novim-linux-$(ARCH) /usr/local/bin/novim

run:
	go run ./cmd/novim
