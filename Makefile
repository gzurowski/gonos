.PHONY: build run test vet image clean

build:
	go build -o dist/gonos .

run:
	go run .

test:
	go test -race ./...

vet:
	go vet ./...

image:
	docker build -t gonos .

clean:
	rm -rf dist
