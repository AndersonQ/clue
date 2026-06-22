.PHONY: build lint lint-fix

build:
	go build -o clue .

install:
	go install github.com/leehinman/clue

lint:
	golangci-lint run ./...

lint-fix:
	golangci-lint run --fix ./...
