.PHONY: build run test cover vet image clean

build:
	go build -o dist/gonos ./cmd/gonos

run:
	go run ./cmd/gonos

test:
	go test -race -coverprofile=coverage.out ./...

cover: test
	go tool cover -html=coverage.out

vet:
	go vet ./...

image:
	docker build -t gonos .

clean:
	rm -rf dist coverage.out
