.PHONY: run build test tidy clean

run:
	cd backend && go run ./cmd/gateway

build:
	cd backend && CGO_ENABLED=0 go build -ldflags="-s -w" -o ../bin/gateway ./cmd/gateway

test:
	cd backend && go test -v -race ./...

tidy:
	cd backend && go mod tidy

clean:
	rm -rf bin
