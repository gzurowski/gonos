.PHONY: build run test vet

build:
	go build -o gonos .

run:
	go run .

test:
	go test -race ./...

vet:
	go vet ./...
