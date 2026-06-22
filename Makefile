.PHONY: build lint lint-fix

build:
	go build -o clue .

lint:
	golangci-lint run ./...

lint-fix:
	golangci-lint run --fix ./...
