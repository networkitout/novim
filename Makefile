.PHONY: test build run

test:
	go vet ./... && go test ./...

build:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o dist/novim-linux-amd64 ./cmd/novim
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o dist/novim-linux-arm64 ./cmd/novim

run:
	go run ./cmd/novim
