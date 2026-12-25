.PHONY: build test test-race vet fmt lint clean

build:
	go build ./...

test:
	go test ./...

test-race:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

lint:
	golangci-lint run ./...

clean:
	rm -f etims-mcp *.db *.db-* /tmp/etims-mcp-bin

run:
	go run ./cmd/etims-mcp --stdio
EOF
git add Makefile && git commit -q -m "Add Makefile for common build/test/lint tasks" && git push origin main 2>&1 | tail -2 && echo done