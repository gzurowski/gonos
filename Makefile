.PHONY: build run test vet clean

build:
	go build -o dist/gonos .

run:
	go run .

test:
	go test -race ./...

vet:
	go vet ./...

clean:
	rm -rf dist
